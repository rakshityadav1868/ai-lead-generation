package people

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// §2 - every discovered person carries explainable evidence (URL + matched text
// + parser version + timestamp).
func TestEvidence_AttachedToEveryPerson(t *testing.T) {
	ff := &fakeFetcher{pages: map[string]*gather.FetchedPage{
		"acme.com/team": {URL: "https://acme.com/team", Markdown: teamPageMarkdown()},
	}}
	src := newTeamPageSource(ff, 5)
	got, err := src.Find(context.Background(), CompanyInput{
		CompanyID: "acme", CompanyName: "Acme", Website: "https://acme.com",
	}, DefaultRoles)
	if err != nil {
		t.Fatalf("Find error: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("expected people")
	}
	for _, p := range got {
		if len(p.Evidence) == 0 {
			t.Fatalf("%s has no evidence (invariant violated)", p.Name)
		}
		e := p.Evidence[0]
		if e.URL == "" || e.MatchedText == "" || e.ParserVersion != ParserVersion || e.ExtractedAt.IsZero() {
			t.Errorf("%s evidence incomplete: %+v", p.Name, e)
		}
		if e.Source != SourceTeamPage || e.Type != "Team Page" {
			t.Errorf("%s evidence source/type wrong: %+v", p.Name, e)
		}
	}
}

// finalize guarantees the evidence invariant even for programmatic sources that
// omit evidence.
func TestEvidence_SynthesizedWhenMissing(t *testing.T) {
	src := staticSource{name: SourceWebsite, people: []Person{{Name: "Jane Founder", Title: "CEO"}}}
	d := NewDiscoverer([]Source{src}, DefaultRoles)
	got, _ := d.Discover(context.Background(), CompanyInput{CompanyID: "acme"})
	if len(got) != 1 || len(got[0].Evidence) == 0 {
		t.Fatalf("expected synthesized evidence, got %+v", got)
	}
	if got[0].ConfidenceBreakdown == nil || len(got[0].ConfidenceBreakdown.Reasons) == 0 {
		t.Errorf("expected confidence breakdown with reasons, got %+v", got[0].ConfidenceBreakdown)
	}
}

// §3 - verified contacts are extracted on-page; an email is inferred (lower
// confidence) when none is published; channels are normalized + deduplicated.
func TestContacts_VerifiedAndInferred(t *testing.T) {
	now := time.Now().UTC()

	verifiedPage := &gather.FetchedPage{
		URL: "https://acme.com/team",
		Markdown: strings.Join([]string{
			"Jane Founder - CEO",
			"Email: jane@acme.com",
			"https://www.linkedin.com/in/janefounder/",
			"https://github.com/janef",
			"https://x.com/janef",
		}, "\n"),
	}
	cs := discoverContacts("Jane Founder", verifiedPage, "https://acme.com", SourceTeamPage, now)

	byType := map[ContactType]ContactMethod{}
	for _, c := range cs {
		byType[c.Type] = c
	}
	if e, ok := byType[ContactEmail]; !ok || e.Status != ContactVerified || e.Value != "jane@acme.com" {
		t.Errorf("expected verified email jane@acme.com, got %+v", byType[ContactEmail])
	}
	if li, ok := byType[ContactLinkedIn]; !ok || li.Value != "https://linkedin.com/in/janefounder" {
		t.Errorf("expected normalized linkedin, got %+v", byType[ContactLinkedIn])
	}
	if tw, ok := byType[ContactTwitter]; !ok || tw.Value != "https://x.com/janef" {
		t.Errorf("expected normalized twitter→x.com, got %+v", byType[ContactTwitter])
	}
	if _, ok := byType[ContactCompanyProfile]; !ok {
		t.Errorf("expected company_profile from page URL, got %+v", cs)
	}

	// No published email → inferred first.last@domain at lower confidence.
	inferPage := &gather.FetchedPage{
		URL:      "https://acme.com/team",
		Markdown: "Bob Smith - CTO\nhttps://www.linkedin.com/in/bobsmith",
	}
	cs2 := discoverContacts("Bob Smith", inferPage, "https://acme.com", SourceTeamPage, now)
	var email *ContactMethod
	for i := range cs2 {
		if cs2[i].Type == ContactEmail {
			email = &cs2[i]
		}
	}
	if email == nil || email.Status != ContactInferred || email.Value != "bob.smith@acme.com" {
		t.Fatalf("expected inferred bob.smith@acme.com, got %+v", email)
	}
	if email.Confidence >= contactConfidence(ContactEmail, ContactVerified) {
		t.Errorf("inferred email confidence (%d) must be below verified", email.Confidence)
	}
}

func TestContacts_DedupAcrossSources(t *testing.T) {
	a := []ContactMethod{{Type: ContactEmail, Value: "jane@acme.com", Status: ContactInferred, Confidence: 40, Sources: []string{"website"}}}
	b := []ContactMethod{{Type: ContactEmail, Value: "jane@acme.com", Status: ContactVerified, Confidence: 90, Sources: []string{"team_page"}}}
	merged := mergeContacts(a, b)
	if len(merged) != 1 {
		t.Fatalf("expected 1 deduped contact, got %d", len(merged))
	}
	if merged[0].Status != ContactVerified || merged[0].Confidence != 90 {
		t.Errorf("expected verified to win, got %+v", merged[0])
	}
	if len(merged[0].Sources) != 2 {
		t.Errorf("expected sources unioned, got %v", merged[0].Sources)
	}
}

// §4 - confidence is deterministic and explainable.
func TestConfidence_DeterministicExplanation(t *testing.T) {
	now := time.Now().UTC()
	p := Person{
		Name:    "Jane Founder",
		Title:   "Co-Founder & CEO",
		Sources: []string{SourceWebsite, SourceTeamPage},
		Contacts: []ContactMethod{
			{Type: ContactEmail, Value: "jane@acme.com", Status: ContactVerified, Confidence: 90},
		},
		Evidence: []PersonEvidence{{Source: SourceTeamPage, ExtractedAt: now}},
	}
	a := scoreConfidence(p, DefaultRoles)
	b := scoreConfidence(p, DefaultRoles)
	if a.Score != b.Score {
		t.Errorf("score not deterministic: %d vs %d", a.Score, b.Score)
	}
	if len(a.Reasons) != len(b.Reasons) {
		t.Fatalf("reasons not deterministic: %v vs %v", a.Reasons, b.Reasons)
	}
	for i := range a.Reasons {
		if a.Reasons[i] != b.Reasons[i] {
			t.Errorf("reason %d differs: %q vs %q", i, a.Reasons[i], b.Reasons[i])
		}
	}
	joined := strings.Join(a.Reasons, "\n")
	if !strings.Contains(joined, "Team Page confirms") {
		t.Errorf("expected a Team Page confirmation reason, got:\n%s", joined)
	}
	if !strings.Contains(joined, "independent sources agree") {
		t.Errorf("expected an agreement reason, got:\n%s", joined)
	}
	if !strings.Contains(joined, "Confirmed on company website") {
		t.Errorf("expected a website-confirmation reason, got:\n%s", joined)
	}
	if a.Score < 70 {
		t.Errorf("expected a strong score for a two-source founder, got %d", a.Score)
	}
}

// §6 - incremental merge preserves confirmed people, inserts deltas, never
// duplicates, and keeps original CreatedAt.
func TestIncrementalMerge_DeltaAndNoDuplicates(t *testing.T) {
	created := time.Now().Add(-48 * time.Hour).UTC()
	now := time.Now().UTC()

	prior := []Person{
		{Name: "Jane Founder", Title: "CEO", CreatedAt: created, UpdatedAt: created, Confidence: 90},
		{Name: "Bob Smith", Title: "CTO", CreatedAt: created, UpdatedAt: created, Confidence: 80},
	}
	fresh := []Person{
		{Name: "Jane Founder", Title: "CEO", Confidence: 92},         // re-found
		{Name: "Carol New", Title: "VP Engineering", Confidence: 70}, // delta
	}

	merged, stats := mergeCompanyPeople("acme", prior, fresh, now)

	if stats.Refreshed != 1 || stats.Inserted != 1 || stats.Carried != 1 {
		t.Fatalf("unexpected merge stats: %+v", stats)
	}
	if len(merged) != 3 {
		t.Fatalf("expected 3 merged people, got %d", len(merged))
	}
	seen := map[string]bool{}
	for _, p := range merged {
		if seen[strings.ToLower(p.Name)] {
			t.Errorf("duplicate person %q", p.Name)
		}
		seen[strings.ToLower(p.Name)] = true
	}
	for _, p := range merged {
		if p.Name == "Jane Founder" {
			if !p.CreatedAt.Equal(created) {
				t.Errorf("Jane CreatedAt should be preserved, got %v", p.CreatedAt)
			}
			if !p.UpdatedAt.Equal(now) {
				t.Errorf("Jane UpdatedAt should advance to now, got %v", p.UpdatedAt)
			}
			if p.Confidence != 92 {
				t.Errorf("Jane should take fresh confidence 92, got %d", p.Confidence)
			}
		}
	}
}

// §6 - cache versioning invalidates a store written under a different version.
func TestCacheVersion_Invalidation(t *testing.T) {
	dir := t.TempDir()
	// Write a legacy/unversioned memory file directly.
	legacy := `{"entries": {"acme": {"company_id": "acme"}}}`
	if err := os.WriteFile(filepath.Join(dir, "memory.json"), []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	m := LoadMemory(dir)
	if len(m.Entries) != 0 {
		t.Errorf("expected legacy (version mismatch) cache to be invalidated, got %d entries", len(m.Entries))
	}
}

// §1 - people become a first-class graph: Person/Role/Evidence/Signal nodes with
// HAS_CONTACT / WORKS_AT / HAS_ROLE / HAS_EVIDENCE / HAS_SIGNAL edges. Re-applying
// is idempotent (no duplicate nodes/rels), keeping the graph valid.
func TestGraphOverlay_PeopleGraph(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://acme.com")
	companyID := "https://linkedin.com/company/acme"
	candidateID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, companyID)
	g.AddNode(&graph.Node{
		ID: candidateID, Type: graph.NodeTypeCandidateCompany,
		Value: "Acme", CanonicalName: "Acme", Confidence: 80,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})

	now := time.Now().UTC()
	person := Person{
		ID: "person_test1", CompanyID: companyID, Name: "Jane Founder", Title: "CEO",
		LinkedIn: "https://linkedin.com/in/janefounder", Confidence: 90,
		Sources:   []string{SourceTeamPage},
		Evidence:  []PersonEvidence{{Source: SourceTeamPage, Type: "Team Page", URL: "https://acme.com/team", MatchedText: "Jane Founder - CEO", Confidence: 60, ParserVersion: ParserVersion, ExtractedAt: now}},
		Signals:   []Signal{{Kind: SignalBuying, Label: "payments"}},
		CreatedAt: now, UpdatedAt: now,
	}
	result := &PeopleResult{Companies: []CompanyPeople{{CompanyID: companyID, CompanyName: "Acme", People: []Person{person}}}}

	stats := ApplyToGraphStats(g, result, "test-model")
	if stats.Persons == 0 || stats.Roles == 0 || stats.Evidence == 0 || stats.Signals == 0 {
		t.Fatalf("expected person/role/evidence/signal nodes, got %+v", stats)
	}

	if n := g.GetNode("person_test1"); n == nil || n.Type != graph.NodeTypePerson {
		t.Fatalf("expected Person node, got %+v", n)
	}
	relTypes := map[graph.RelationType]bool{}
	for _, r := range g.Relationships {
		relTypes[r.Type] = true
	}
	for _, want := range []graph.RelationType{
		graph.RelTypeHasContact, graph.RelTypeWorksAt, graph.RelTypeHasRole,
		graph.RelTypeHasEvidence, graph.RelTypeHasSignal,
	} {
		if !relTypes[want] {
			t.Errorf("missing relationship %s", want)
		}
	}

	// No structural validation errors (invalid types / dangling endpoints).
	for _, e := range g.Validate() {
		if e.Severity == "error" && (strings.Contains(e.Message, "invalid") || strings.Contains(e.Message, "missing")) {
			t.Errorf("structural validation error: %+v", e)
		}
	}

	// Idempotent re-apply: node + relationship counts unchanged.
	nodesBefore, relsBefore := g.NodeCount(), g.RelationshipCount()
	ApplyToGraphStats(g, result, "test-model")
	if g.NodeCount() != nodesBefore || g.RelationshipCount() != relsBefore {
		t.Errorf("re-apply duplicated graph: nodes %d→%d rels %d→%d",
			nodesBefore, g.NodeCount(), relsBefore, g.RelationshipCount())
	}
}
