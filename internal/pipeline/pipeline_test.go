package pipeline

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/contacts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
)

// --- fakes satisfying the pipeline's stage interfaces ---

type fakeEnricher struct {
	calls  map[string]int // company name -> times enriched
	events *[]string      // shared ordered event log
}

func (f *fakeEnricher) Enrich(_ context.Context, c *merge.CandidateCompany, _ *graph.KnowledgeGraph) error {
	f.calls[c.Name]++
	*f.events = append(*f.events, "enrich:"+c.Name)
	c.Description = "enriched" // prove the mutation is visible downstream
	return nil
}

type fakeQualifier struct {
	// decide maps company name -> the sequence of decisions to return on
	// successive calls (to exercise NEEDS_ENRICHMENT retries).
	decide map[string][]qualification.QualificationDecision
	events *[]string
}

func (f *fakeQualifier) EvaluateCompany(_ context.Context, in qualification.QualificationInput) (*qualification.QualificationResult, error) {
	*f.events = append(*f.events, "qualify:"+in.Company.Name)
	seq := f.decide[in.Company.Name]
	d := qualification.Reject
	if len(seq) > 0 {
		d = seq[0]
		f.decide[in.Company.Name] = seq[1:]
	}
	return &qualification.QualificationResult{Decision: d, Confidence: 90, QualificationScore: 75}, nil
}

// ScoreLead blends the (already-computed) company result with the people the
// pipeline discovered. It records the call so tests can assert people scoring
// only runs for qualified companies.
func (f *fakeQualifier) ScoreLead(_ context.Context, company *qualification.QualificationResult, in qualification.LeadInput) *qualification.LeadResult {
	*f.events = append(*f.events, "score:"+in.Company.Name)
	res := &qualification.LeadResult{
		Company:      company,
		CompanyScore: company.QualificationScore,
		PeopleScore:  len(in.People) * 10,
	}
	res.OverallScore = (res.CompanyScore + res.PeopleScore) / 2
	if len(in.People) > 0 {
		bc := in.People[0]
		res.BestContact = &bc
		res.OutreachContext = "reach " + bc.Name
	}
	return res
}

// fakePeople is a deterministic people discoverer returning one person per
// company, recording each call.
type fakePeople struct {
	events *[]string
}

func (f *fakePeople) Run(_ context.Context, inputs []people.CompanyInput) (*people.PeopleResult, error) {
	res := &people.PeopleResult{}
	for _, in := range inputs {
		*f.events = append(*f.events, "people:"+in.CompanyName)
		res.Companies = append(res.Companies, people.CompanyPeople{
			CompanyID:   in.CompanyID,
			CompanyName: in.CompanyName,
			Status:      "ok",
			People: []people.Person{{
				ID:         "person_" + in.CompanyID,
				CompanyID:  in.CompanyID,
				Name:       "Ada " + in.CompanyName,
				Title:      "CTO",
				Confidence: 80,
			}},
		})
	}
	return res, nil
}

type fakeContacts struct {
	seen   []string // CompanyIDs the engine was asked about
	events *[]string
}

func (f *fakeContacts) Run(_ context.Context, inputs []contacts.CompanyInput) (*contacts.Result, error) {
	res := &contacts.Result{}
	for _, in := range inputs {
		f.seen = append(f.seen, in.CompanyID)
		*f.events = append(*f.events, "contacts:"+in.CompanyName)
		res.Companies = append(res.Companies, contacts.CompanyContacts{
			CompanyID: in.CompanyID,
			Contacts: []contacts.Contact{{
				ID:        "contact_" + in.CompanyID,
				CompanyID: in.CompanyID,
				Name:      "Jane Founder",
				Role:      "Founder",
			}},
		})
	}
	return res, nil
}

func batchOf(names ...string) discovery.DiscoveryBatch {
	b := discovery.DiscoveryBatch{BatchID: "b1"}
	for _, n := range names {
		b.Candidates = append(b.Candidates, discovery.DiscoveryCandidate{
			Company:      merge.CandidateCompany{Name: n, LinkedInURL: "https://linkedin.com/company/" + n},
			PlannerQuery: "q:" + n,
		})
	}
	return b
}

func feed(batches ...discovery.DiscoveryBatch) <-chan discovery.DiscoveryBatch {
	ch := make(chan discovery.DiscoveryBatch, len(batches))
	for _, b := range batches {
		ch <- b
	}
	close(ch)
	return ch
}

// TestPipeline_QualifyFirst_ContactsOnlyForQualified is the central contract:
// every company is enriched then qualified; contacts run only for qualified
// companies; only qualified companies are emitted and persisted.
func TestPipeline_QualifyFirst_ContactsOnlyForQualified(t *testing.T) {
	var events []string
	enr := &fakeEnricher{calls: map[string]int{}, events: &events}
	qual := &fakeQualifier{events: &events, decide: map[string][]qualification.QualificationDecision{
		"good": {qualification.Qualified},
		"bad":  {qualification.Reject},
	}}
	con := &fakeContacts{events: &events}
	peo := &fakePeople{events: &events}

	p := New(Config{Enrichment: enr, People: peo, Qualification: qual, Contacts: con})

	var emitted []QualifiedLead
	emit := func(l QualifiedLead) { emitted = append(emitted, l) }

	if _, err := p.Consume(context.Background(), feed(batchOf("good", "bad")), emit); err != nil {
		t.Fatalf("Consume error: %v", err)
	}

	// Only the qualified company is emitted.
	if len(emitted) != 1 {
		t.Fatalf("expected 1 emitted lead, got %d", len(emitted))
	}
	if emitted[0].Company.Name != "good" {
		t.Fatalf("expected 'good' emitted, got %q", emitted[0].Company.Name)
	}
	// Enriched profile is carried through to the emitted lead.
	if emitted[0].Company.Description != "enriched" {
		t.Errorf("expected enriched description on emitted lead, got %q", emitted[0].Company.Description)
	}
	// Contacts attached for the qualified lead.
	if len(emitted[0].Contacts) != 1 || emitted[0].Contacts[0].Role != "Founder" {
		t.Errorf("expected 1 Founder contact, got %+v", emitted[0].Contacts)
	}
	if emitted[0].PlannerQuery != "q:good" {
		t.Errorf("expected provenance query 'q:good', got %q", emitted[0].PlannerQuery)
	}
	// People discovered + scored, and their outputs carried onto the lead.
	if len(emitted[0].People) != 1 || emitted[0].People[0].Title != "CTO" {
		t.Errorf("expected 1 CTO person, got %+v", emitted[0].People)
	}
	if emitted[0].PeopleScore != 10 {
		t.Errorf("expected people score 10 (1 person), got %d", emitted[0].PeopleScore)
	}
	if emitted[0].BestContact == nil || emitted[0].BestContact.Name != "Ada good" {
		t.Errorf("expected best contact 'Ada good', got %+v", emitted[0].BestContact)
	}
	if emitted[0].OverallScore == 0 {
		t.Error("expected non-zero overall score")
	}

	// Both companies enriched + qualified; contacts asked ONLY about 'good'.
	if enr.calls["good"] != 1 || enr.calls["bad"] != 1 {
		t.Errorf("expected both companies enriched once, got %+v", enr.calls)
	}
	if len(con.seen) != 1 || con.seen[0] != "https://linkedin.com/company/good" {
		t.Errorf("expected contacts only for 'good', got %+v", con.seen)
	}

	// Only the qualified company is persisted to the graph.
	goodID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "https://linkedin.com/company/good")
	badID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "https://linkedin.com/company/bad")
	if p.Graph().GetNode(goodID) == nil {
		t.Error("expected 'good' persisted to graph")
	}
	if p.Graph().GetNode(badID) != nil {
		t.Error("did not expect rejected 'bad' persisted to graph")
	}

	// People discovery + scoring ran only for the qualified company.
	for _, e := range events {
		if e == "people:bad" || e == "score:bad" {
			t.Errorf("people stage must not run for rejected company, saw %q", e)
		}
	}

	// Ordering: for 'good', enrich → qualify → people → score → contacts.
	assertOrder(t, events, "enrich:good", "qualify:good", "people:good", "score:good", "contacts:good")
}

// TestPipeline_NilPeople_Degrades verifies the pipeline still qualifies and
// emits leads when no people discoverer is configured.
func TestPipeline_NilPeople_Degrades(t *testing.T) {
	var events []string
	enr := &fakeEnricher{calls: map[string]int{}, events: &events}
	qual := &fakeQualifier{events: &events, decide: map[string][]qualification.QualificationDecision{
		"good": {qualification.Qualified},
	}}

	p := New(Config{Enrichment: enr, Qualification: qual}) // no People, no Contacts

	var emitted []QualifiedLead
	if _, err := p.Consume(context.Background(), feed(batchOf("good")), func(l QualifiedLead) {
		emitted = append(emitted, l)
	}); err != nil {
		t.Fatalf("Consume error: %v", err)
	}
	if len(emitted) != 1 {
		t.Fatalf("expected 1 emitted lead, got %d", len(emitted))
	}
	if len(emitted[0].People) != 0 {
		t.Errorf("expected no people with nil discoverer, got %+v", emitted[0].People)
	}
	if emitted[0].CompanyScore != 75 {
		t.Errorf("expected company score 75 carried through, got %d", emitted[0].CompanyScore)
	}
}

// TestPipeline_NeedsEnrichmentRetry verifies a NEEDS_ENRICHMENT verdict triggers
// exactly one more enrichment pass, then re-qualification.
func TestPipeline_NeedsEnrichmentRetry(t *testing.T) {
	var events []string
	enr := &fakeEnricher{calls: map[string]int{}, events: &events}
	qual := &fakeQualifier{events: &events, decide: map[string][]qualification.QualificationDecision{
		"thin": {qualification.NeedsEnrichment, qualification.Qualified},
	}}
	con := &fakeContacts{events: &events}
	peo := &fakePeople{events: &events}

	p := New(Config{Enrichment: enr, People: peo, Qualification: qual, Contacts: con})

	var emitted []QualifiedLead
	if _, err := p.Consume(context.Background(), feed(batchOf("thin")), func(l QualifiedLead) {
		emitted = append(emitted, l)
	}); err != nil {
		t.Fatalf("Consume error: %v", err)
	}

	if enr.calls["thin"] != 2 {
		t.Errorf("expected 'thin' enriched twice (initial + retry), got %d", enr.calls["thin"])
	}
	if len(emitted) != 1 {
		t.Fatalf("expected 'thin' to qualify on retry and be emitted, got %d leads", len(emitted))
	}
}

// assertOrder checks that the given markers appear in events in the given
// relative order (other events may be interleaved).
func assertOrder(t *testing.T, events []string, markers ...string) {
	t.Helper()
	idx := 0
	for _, e := range events {
		if idx < len(markers) && e == markers[idx] {
			idx++
		}
	}
	if idx != len(markers) {
		t.Errorf("expected order %v within %v", markers, events)
	}
}
