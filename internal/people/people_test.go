package people

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// fakeFetcher serves canned pages by normalized URL and records what it fetched
// so tests can assert HTTP-only sources never hit a browser.
type fakeFetcher struct {
	pages map[string]*gather.FetchedPage
	hits  []string
}

func (f *fakeFetcher) Fetch(_ context.Context, pageURL string) (*gather.FetchedPage, error) {
	f.hits = append(f.hits, pageURL)
	if p, ok := f.pages[normURL(pageURL)]; ok {
		return p, nil
	}
	return nil, context.Canceled // any error → source skips the page
}

func teamPageMarkdown() string {
	return strings.Join([]string{
		"# Our Team",
		"Jane Founder - Co-Founder & CEO",
		"Building payment infrastructure. We use Go and Kubernetes on AWS.",
		"John Smith, CTO",
		"We're hiring engineers as we expand into new markets.",
		"Marketing intern blurb that should not match.",
	}, "\n")
}

func TestHTTPSource_ExtractsDecisionMakers(t *testing.T) {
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
	if len(got) != 2 {
		t.Fatalf("expected 2 decision makers, got %d: %+v", len(got), got)
	}
	byName := map[string]Person{}
	for _, p := range got {
		byName[p.Name] = p
	}
	if p, ok := byName["Jane Founder"]; !ok || !strings.Contains(strings.ToLower(p.Title), "ceo") {
		t.Errorf("expected Jane Founder as CEO, got %+v", byName)
	}
	if _, ok := byName["John Smith"]; !ok {
		t.Errorf("expected John Smith (CTO) discovered, got %+v", byName)
	}
	for _, p := range got {
		if p.Sources[0] != SourceTeamPage {
			t.Errorf("expected team_page source, got %v", p.Sources)
		}
	}
}

func TestDiscoverer_DedupAndConfidence(t *testing.T) {
	// Two sources surface the same person; confidence should exceed either alone
	// and the sources should be merged.
	same := Person{Name: "Jane Founder", Title: "CEO"}
	teamSrc := staticSource{name: SourceTeamPage, people: []Person{same}}
	webSrc := staticSource{name: SourceWebsite, people: []Person{same}}
	soloSrc := staticSource{name: SourceWebsite, people: []Person{{Name: "Bob Solo", Title: "Engineer"}}}

	d := NewDiscoverer([]Source{teamSrc, webSrc, soloSrc}, DefaultRoles)
	got, tried := d.Discover(context.Background(), CompanyInput{CompanyID: "acme"})

	if len(tried) != 3 {
		t.Errorf("expected 3 sources tried, got %v", tried)
	}
	var jane, bob *Person
	for i := range got {
		switch got[i].Name {
		case "Jane Founder":
			jane = &got[i]
		case "Bob Solo":
			bob = &got[i]
		}
	}
	if jane == nil || bob == nil {
		t.Fatalf("expected both Jane and Bob, got %+v", got)
	}
	if len(jane.Sources) != 2 {
		t.Errorf("expected Jane merged from 2 sources, got %v", jane.Sources)
	}
	// Jane (2 agreeing sources + role match) must outrank Bob (1 source, generic).
	if jane.Confidence <= bob.Confidence {
		t.Errorf("expected Jane (%d) to outrank Bob (%d)", jane.Confidence, bob.Confidence)
	}
	// Output is sorted by confidence desc.
	if got[0].Name != "Jane Founder" {
		t.Errorf("expected Jane first (highest confidence), got %q", got[0].Name)
	}
}

func TestEnrich_Deterministic_NoAI(t *testing.T) {
	pages := []*gather.FetchedPage{{
		URL:      "https://acme.com/team",
		Markdown: teamPageMarkdown(),
	}}
	p := Person{Name: "Jane Founder", Title: "CEO", Website: "https://acme.com/team"}

	Enrich(context.Background(), nil, &p, "Acme", pages)

	if p.Enrichment == nil {
		t.Fatal("expected enrichment attached")
	}
	e := p.Enrichment
	if len(e.PaymentMentions) == 0 {
		t.Errorf("expected payment mentions from 'payment infrastructure', got %v", e.PaymentMentions)
	}
	if len(e.TechnologyMentions) == 0 {
		t.Errorf("expected tech mentions from 'Go/Kubernetes/AWS', got %v", e.TechnologyMentions)
	}
	if len(e.HiringSignals) == 0 {
		t.Errorf("expected hiring signals from \"we're hiring\", got %v", e.HiringSignals)
	}
	if len(e.ExpansionMentions) == 0 {
		t.Errorf("expected expansion mentions from 'expand into new markets', got %v", e.ExpansionMentions)
	}
	if e.CurrentCompany != "Acme" {
		t.Errorf("expected current company Acme, got %q", e.CurrentCompany)
	}
}

func TestStubSources_ReturnEmpty(t *testing.T) {
	oldMock := os.Getenv("MOCK_LINKEDIN")
	os.Setenv("MOCK_LINKEDIN", "false")
	defer os.Setenv("MOCK_LINKEDIN", oldMock)

	sources := []Source{
		newLinkedInEmployeesSource(nil),
		newLinkedInSearchSource(nil),
		newGitHubSource(nil, nil),
		newBlogAuthorSource(nil, nil),
		newPressReleasesSource(nil, nil),
		newConferenceSource(nil, nil),
	}
	for _, s := range sources {
		got, err := s.Find(context.Background(), CompanyInput{CompanyID: "x", Website: "https://x.com"}, DefaultRoles)
		if err != nil || got != nil {
			t.Errorf("stub %s: expected (nil,nil), got (%v,%v)", s.Name(), got, err)
		}
	}
}

func TestCompileRoles_FromStrategyAndDefault(t *testing.T) {
	if got := CompileRoles(nil); len(got) != len(DefaultRoles) {
		t.Errorf("nil strategy should yield default roles, got %d", len(got))
	}
}

// staticSource is a Source returning a fixed people list for tests.
type staticSource struct {
	name   string
	people []Person
}

func (s staticSource) Name() string { return s.name }
func (s staticSource) Find(_ context.Context, c CompanyInput, _ []string) ([]Person, error) {
	out := make([]Person, len(s.people))
	for i, p := range s.people {
		p.CompanyID = c.CompanyID
		p.Sources = []string{s.name}
		out[i] = p
	}
	return out, nil
}
