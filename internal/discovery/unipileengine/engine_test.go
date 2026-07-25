package unipileengine

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/unipile"
)

// --- stubs ---

type stubScorer struct {
	// scoreByName lets a test decide the score per candidate name.
	scoreByName map[string]int
	deflt       int
}

func (s stubScorer) Score(_ context.Context, c Candidate, _ ProductProfile) (ScoreResult, error) {
	score := s.deflt
	if v, ok := s.scoreByName[c.Profile.Name]; ok {
		score = v
	}
	return ScoreResult{Score: score, Reasons: []string{"stub"}, LeadReason: "because"}, nil
}

type stubSink struct {
	mu    sync.Mutex
	leads []QualifiedLead
}

func (s *stubSink) Save(_ context.Context, l QualifiedLead) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.leads = append(s.leads, l)
	return nil
}

type memCursor struct {
	val    int
	loaded int
	saved  int
}

func (m *memCursor) Load(context.Context) int { m.loaded++; return m.val }
func (m *memCursor) Save(_ context.Context, v int) error {
	m.saved++
	m.val = v
	return nil
}

// mockServer serves the endpoints the engine calls. profilesByQuery lets a test
// control who a people search returns; enrichByID overrides the enriched profile.
func mockServer(t *testing.T, peopleJSON string, enrichJSON func(id string) string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		p := r.URL.Path
		switch {
		case p == "/api/v1/linkedin/search/parameters":
			_, _ = w.Write([]byte(`{"items":[{"id":"LOC1","title":"United States"}]}`))
		case p == "/api/v1/linkedin/search":
			body, _ := io.ReadAll(r.Body)
			var b map[string]any
			_ = json.Unmarshal(body, &b)
			if b["category"] == "posts" {
				_, _ = w.Write([]byte(`{"items":[],"cursor":null}`))
				return
			}
			_, _ = w.Write([]byte(peopleJSON))
		case strings.HasSuffix(p, "/comments"), strings.HasSuffix(p, "/reactions"):
			_, _ = w.Write([]byte(`{"items":[],"cursor":null}`))
		case strings.HasSuffix(p, "/posts"):
			_, _ = w.Write([]byte(`{"items":[],"cursor":null}`))
		case strings.HasPrefix(p, "/api/v1/users/"):
			id := strings.TrimPrefix(p, "/api/v1/users/")
			_, _ = w.Write([]byte(enrichJSON(id)))
		default:
			t.Errorf("unexpected path %q", p)
			_, _ = w.Write([]byte(`{}`))
		}
	}))
}

func testEngine(t *testing.T, srv *httptest.Server, opts ...Option) *Engine {
	t.Helper()
	c := unipile.New(srv.URL, "k")
	return New(c, "acc_li", opts...)
}

func TestEngine_Run_QualifiesAndGates(t *testing.T) {
	people := `{"items":[
		{"provider_id":"ACo1","name":"Vera VP","headline":"VP Sales","location":"New York, USA"},
		{"provider_id":"ACo2","name":"Lena Low","headline":"Sales Development Rep","location":"New York, USA"}
	],"cursor":null}`
	enrich := func(id string) string {
		// Enriched profiles keep the same location (in-region).
		if id == "ACo1" {
			return `{"provider_id":"ACo1","name":"Vera VP","headline":"VP Sales","location":"New York, USA"}`
		}
		return `{"provider_id":"` + id + `","name":"Lena Low","headline":"Sales Development Rep","location":"New York, USA"}`
	}
	srv := mockServer(t, people, enrich)
	defer srv.Close()

	sink := &stubSink{}
	scorer := stubScorer{scoreByName: map[string]int{"Vera VP": 90, "Lena Low": 30}}
	e := testEngine(t, srv,
		WithScorer(scorer), WithSink(sink),
	)

	res, err := e.Run(context.Background(), Plan{
		Titles:    []string{"VP Sales"},
		Locations: []string{"United States"},
		Product:   ProductProfile{Name: "Acme"},
		FullRun:   false,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Collected != 2 {
		t.Errorf("collected = %d, want 2", res.Collected)
	}
	if res.Enriched != 2 {
		t.Errorf("enriched = %d, want 2", res.Enriched)
	}
	if res.Qualified != 1 {
		t.Errorf("qualified = %d, want 1 (Vera passes, Lena gated)", res.Qualified)
	}
	if res.Rejected != 1 {
		t.Errorf("rejected = %d, want 1", res.Rejected)
	}
	if len(sink.leads) != 1 || sink.leads[0].Profile.Name != "Vera VP" {
		t.Fatalf("saved leads = %+v", sink.leads)
	}
	if sink.leads[0].FitScore != 90 || sink.leads[0].PrimarySignal != SignalProfileSearch {
		t.Errorf("lead = %+v", sink.leads[0])
	}
}

// End-to-end proof of the geo fix through the real pipeline. Before the fix,
// the naive substring matcher dropped US metros that omit the country name
// ("Greater Boston") as out-of-region, and KEPT foreign places whose spelling
// contains "us" ("Toulouse"), wasting a profile view enriching+scoring them.
// After the fix: the Boston buyer qualifies, and the Toulouse candidate is
// dropped on the pre-enrichment location check without costing a view.
func TestEngine_Run_GeoFix_MetroKeptForeignDropped(t *testing.T) {
	people := `{"items":[
		{"provider_id":"US1","name":"Bella Boston","headline":"VP Sales","location":"Greater Boston"},
		{"provider_id":"FR1","name":"Fabien Foreign","headline":"VP Sales","location":"Toulouse, France"}
	],"cursor":null}`
	enrich := func(id string) string {
		if id == "FR1" {
			t.Errorf("Toulouse candidate must NOT be enriched (id=%s) — it should drop on location first", id)
		}
		return `{"provider_id":"US1","name":"Bella Boston","headline":"VP Sales","location":"Greater Boston"}`
	}
	srv := mockServer(t, people, enrich)
	defer srv.Close()

	sink := &stubSink{}
	e := testEngine(t, srv,
		WithScorer(stubScorer{deflt: 90}), // both would score high if they reached the scorer
		WithSink(sink),
	)

	res, err := e.Run(context.Background(), Plan{
		Titles:    []string{"VP Sales"},
		Locations: []string{"United States"},
		Product:   ProductProfile{Name: "Acme"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Collected != 2 {
		t.Fatalf("collected = %d, want 2", res.Collected)
	}
	if res.DroppedLoc != 1 {
		t.Errorf("droppedLoc = %d, want 1 (Toulouse)", res.DroppedLoc)
	}
	if res.Enriched != 1 {
		t.Errorf("enriched = %d, want 1 — the foreign lead must not cost a profile view", res.Enriched)
	}
	if res.Qualified != 1 || len(sink.leads) != 1 || sink.leads[0].Profile.Name != "Bella Boston" {
		t.Fatalf("want only Bella Boston qualified, got qualified=%d leads=%+v", res.Qualified, sink.leads)
	}
}

func TestEngine_Run_LocationPreCheckSkipsEnrichment(t *testing.T) {
	// Candidate already carries an out-of-region location → dropped before any
	// profile view is spent.
	people := `{"items":[
		{"provider_id":"ACoX","name":"Otto Out","headline":"VP Sales","location":"Berlin, Germany"}
	],"cursor":null}`
	enrich := func(id string) string {
		t.Errorf("enrichment must NOT be called for out-of-region candidate (id=%s)", id)
		return `{}`
	}
	srv := mockServer(t, people, enrich)
	defer srv.Close()

	sink := &stubSink{}
	e := testEngine(t, srv, WithScorer(stubScorer{deflt: 99}), WithSink(sink))
	res, err := e.Run(context.Background(), Plan{
		Titles:    []string{"VP Sales"},
		Locations: []string{"United States"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Enriched != 0 {
		t.Errorf("enriched = %d, want 0", res.Enriched)
	}
	if res.DroppedLoc != 1 {
		t.Errorf("droppedLoc = %d, want 1", res.DroppedLoc)
	}
	if len(sink.leads) != 0 {
		t.Errorf("no leads should be saved, got %+v", sink.leads)
	}
}

func TestEngine_Run_EnrichmentCap(t *testing.T) {
	people := `{"items":[
		{"provider_id":"ACo1","name":"A","headline":"VP Sales","location":"USA"},
		{"provider_id":"ACo2","name":"B","headline":"VP Sales","location":"USA"},
		{"provider_id":"ACo3","name":"C","headline":"VP Sales","location":"USA"}
	],"cursor":null}`
	enrich := func(id string) string {
		return `{"provider_id":"` + id + `","name":"X","headline":"VP Sales","location":"USA"}`
	}
	srv := mockServer(t, people, enrich)
	defer srv.Close()

	lim := DefaultLimits()
	lim.EnrichmentsPerRun = 2 // cap below the 3 candidates
	sink := &stubSink{}
	e := testEngine(t, srv, WithLimits(lim), WithScorer(stubScorer{deflt: 99}), WithSink(sink))

	res, err := e.Run(context.Background(), Plan{Titles: []string{"VP Sales"}, Locations: []string{"USA"}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Enriched != 2 {
		t.Errorf("enriched = %d, want 2 (cap)", res.Enriched)
	}
}

func TestEngine_Run_DropsAnonymizedAfterEnrich(t *testing.T) {
	people := `{"items":[{"provider_id":"ACo1","name":"Real Name","headline":"VP Sales","location":"USA"}],"cursor":null}`
	enrich := func(id string) string {
		// Enriched resolves to the anonymized placeholder.
		return `{"provider_id":"","name":"LinkedIn Member","location":"USA"}`
	}
	srv := mockServer(t, people, enrich)
	defer srv.Close()

	sink := &stubSink{}
	e := testEngine(t, srv, WithScorer(stubScorer{deflt: 99}), WithSink(sink))
	res, err := e.Run(context.Background(), Plan{Titles: []string{"VP Sales"}, Locations: []string{"USA"}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	// Merge keeps the base provider_id, but the enriched name is the placeholder,
	// so IsAnonymized triggers on the name.
	if res.DroppedAnon != 1 {
		t.Errorf("droppedAnon = %d, want 1", res.DroppedAnon)
	}
	if len(sink.leads) != 0 {
		t.Errorf("no leads, got %+v", sink.leads)
	}
}

func TestEngine_Run_RotationCursorAdvances(t *testing.T) {
	people := `{"items":[],"cursor":null}`
	srv := mockServer(t, people, func(string) string { return `{}` })
	defer srv.Close()

	cur := &memCursor{val: 3}
	e := testEngine(t, srv, WithCursorStore(cur))
	_, err := e.Run(context.Background(), Plan{Titles: []string{"VP Sales"}})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if cur.loaded == 0 {
		t.Error("cursor not loaded")
	}
	// The cursor advances by the run's window size, not a single step, so the
	// next run starts on fresh queries instead of re-issuing ~92% of the same
	// ones. This is a setup pass (default window 6), so 3 + 6 = 9.
	if cur.val != 9 {
		t.Errorf("cursor = %d, want 9 (advanced by window)", cur.val)
	}
}

// The whole point of the title filter is that an off-function candidate costs
// NO enrichment. Enrichments are live profile views drawn from a small daily
// account budget, so a candidate dropped here frees one for a real buyer.
func TestEngine_Run_DropsOffFunctionTitleBeforeEnriching(t *testing.T) {
	people := `{"items":[
		{"provider_id":"ACo1","name":"Vera VP","headline":"VP Sales","location":"New York, USA"},
		{"provider_id":"ACo2","name":"Ivan Intern","headline":"Marketing Intern","location":"New York, USA"}
	],"cursor":null}`
	enrich := func(id string) string {
		return `{"provider_id":"` + id + `","name":"Vera VP","headline":"VP Sales","location":"New York, USA"}`
	}
	srv := mockServer(t, people, enrich)
	defer srv.Close()

	sink := &stubSink{}
	e := testEngine(t, srv,
		WithScorer(stubScorer{scoreByName: map[string]int{"Vera VP": 90}}),
		WithSink(sink),
	)

	res, err := e.Run(context.Background(), Plan{
		Titles:    []string{"VP Sales"},
		Locations: []string{"United States"},
		Product:   ProductProfile{Name: "Acme"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Collected != 2 {
		t.Errorf("collected = %d, want 2", res.Collected)
	}
	if res.DroppedTitle != 1 {
		t.Errorf("dropped on title = %d, want 1 (the intern)", res.DroppedTitle)
	}
	if res.Enriched != 1 {
		t.Errorf("enriched = %d, want 1 — the intern must not cost a profile view", res.Enriched)
	}
	if res.Qualified != 1 {
		t.Errorf("qualified = %d, want 1", res.Qualified)
	}
}

// A candidate whose title is unknown must survive the filter: enrichment fills
// the title in, and scoring decides. Dropping them here would discard people the
// search simply returned without a headline.
func TestEngine_Run_KeepsUntitledCandidates(t *testing.T) {
	people := `{"items":[
		{"provider_id":"ACo1","name":"Nora NoTitle","headline":"","location":"New York, USA"}
	],"cursor":null}`
	enrich := func(id string) string {
		return `{"provider_id":"ACo1","name":"Nora NoTitle","headline":"VP Sales","location":"New York, USA"}`
	}
	srv := mockServer(t, people, enrich)
	defer srv.Close()

	e := testEngine(t, srv,
		WithScorer(stubScorer{scoreByName: map[string]int{"Nora NoTitle": 88}}),
		WithSink(&stubSink{}),
	)

	res, err := e.Run(context.Background(), Plan{
		Titles:    []string{"VP Sales"},
		Locations: []string{"United States"},
		Product:   ProductProfile{Name: "Acme"},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.DroppedTitle != 0 {
		t.Errorf("dropped on title = %d, want 0 — an unknown title is not a mismatch", res.DroppedTitle)
	}
	if res.Qualified != 1 {
		t.Errorf("qualified = %d, want 1", res.Qualified)
	}
}
