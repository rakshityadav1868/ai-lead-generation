package contacts

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/qualify"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// fakeFetcher serves canned pages keyed by normalized URL.
type fakeFetcher struct {
	pages map[string]*gather.FetchedPage
}

func (f *fakeFetcher) Fetch(_ context.Context, pageURL string) (*gather.FetchedPage, error) {
	if p, ok := f.pages[normalizeURL(pageURL)]; ok {
		return p, nil
	}
	return nil, fmt.Errorf("404: %s", pageURL)
}

// fakeProvider returns a fixed completion.
type fakeProvider struct {
	response string
	calls    int
}

func (f *fakeProvider) Complete(_ context.Context, _ llm.CompletionRequest) (*llm.CompletionResponse, error) {
	f.calls++
	return &llm.CompletionResponse{Content: f.response, Usage: llm.TokenUsage{Model: "fake"}}, nil
}

func (f *fakeProvider) IsRetryable(err error) bool {
	return false
}

const teamPageMarkdown = `## Our Team
Jane Doe is our CEO and co-founder. She leads the company.
John Smith, VP Marketing, runs all growth programs.
Alice Brown works as a Support Agent.`

func fakeSite() *fakeFetcher {
	home := &gather.FetchedPage{
		URL:      "https://acme.io/",
		Title:    "Acme",
		Markdown: "Welcome to Acme.",
		Links:    []string{"https://acme.io/team", "https://acme.io/pricing"},
	}
	team := &gather.FetchedPage{
		URL:      "https://acme.io/team",
		Title:    "Team",
		Markdown: teamPageMarkdown,
	}
	return &fakeFetcher{pages: map[string]*gather.FetchedPage{
		normalizeURL(home.URL): home,
		normalizeURL(team.URL): team,
	}}
}

func extractionJSON(contacts ...extractedContact) string {
	data, _ := json.Marshal(extractionResponse{Contacts: contacts})
	return string(data)
}

func TestVerifyContactsRejectsUnsupportedExcerpts(t *testing.T) {
	pages := []*gather.FetchedPage{{URL: "https://acme.io/team", Markdown: teamPageMarkdown}}
	raw := []extractedContact{
		{Name: "Jane Doe", Role: "CEO", SourceURL: "https://acme.io/team",
			Excerpt: "Jane Doe is our CEO and co-founder."},
		{Name: "Bob Fabricated", Role: "CTO", SourceURL: "https://acme.io/team",
			Excerpt: "Bob Fabricated is our CTO."}, // not on the page
		{Name: "John Smith", Role: "VP Marketing", SourceURL: "https://acme.io/team",
			Excerpt: "She leads the company."}, // real excerpt, doesn't name him
	}

	verified, rejected := verifyContacts("acme", raw, pages, CompileTargets(nil), time.Now())

	if len(verified) != 1 || verified[0].Name != "Jane Doe" {
		t.Fatalf("expected only Jane Doe to survive, got %+v", verified)
	}
	if len(rejected) != 2 {
		t.Fatalf("expected 2 rejections, got %+v", rejected)
	}
	for _, r := range rejected {
		if r.Reason == "" {
			t.Error("rejection must carry a reason")
		}
	}
}

func TestVerifyContactsToleratesWhitespaceAndCase(t *testing.T) {
	pages := []*gather.FetchedPage{{URL: "https://acme.io/team", Markdown: teamPageMarkdown}}
	raw := []extractedContact{{
		Name: "jane doe", Role: "CEO", SourceURL: "https://acme.io/team",
		Excerpt: "JANE   DOE is our\nCEO and co-founder.",
	}}
	verified, _ := verifyContacts("acme", raw, pages, CompileTargets(nil), time.Now())
	if len(verified) != 1 {
		t.Fatal("normalized excerpt should verify")
	}
}

func TestMapInfluenceUsesICPThenDefaults(t *testing.T) {
	plan := &ltypes.PlannerStrategy{}
	plan.CustomerUnderstanding.DecisionMakers = "VP of Data, Chief Data Officer"
	plan.CustomerUnderstanding.Champions = "Analytics Engineers"
	targets := CompileTargets(plan)

	if got := MapInfluence("VP of Data Platforms", targets); got != InfluenceDecisionMaker {
		t.Errorf("ICP decision maker: got %s", got)
	}
	if got := MapInfluence("Senior Analytics Engineer", targets); got != InfluenceChampion {
		t.Errorf("ICP champion: got %s", got)
	}
	// Not in the ICP, but on the PRD default list.
	if got := MapInfluence("Co-Founder & CEO", targets); got != InfluenceDecisionMaker {
		t.Errorf("default decision maker: got %s", got)
	}
	if got := MapInfluence("Office Manager", targets); got != InfluenceInfluencer {
		t.Errorf("unmatched role: got %s", got)
	}
}

func TestGatherPagesFollowsPeopleLinks(t *testing.T) {
	pages := gatherPages(context.Background(), fakeSite(), "https://acme.io", 5)
	if len(pages) != 2 {
		t.Fatalf("expected homepage + team page, got %d", len(pages))
	}
	if pages[1].URL != "https://acme.io/team" {
		t.Errorf("expected team page second, got %s", pages[1].URL)
	}
}

func TestEngineEndToEnd(t *testing.T) {
	provider := &fakeProvider{response: extractionJSON(
		extractedContact{Name: "Jane Doe", Role: "CEO", SourceURL: "https://acme.io/team",
			Excerpt: "Jane Doe is our CEO and co-founder."},
		extractedContact{Name: "Ghost Person", Role: "CTO", SourceURL: "https://acme.io/team",
			Excerpt: "Ghost Person leads engineering."},
	)}

	cfg := DefaultConfig(provider)
	cfg.StateDir = t.TempDir()
	engine, err := NewEngine(cfg, nil, fakeSite())
	if err != nil {
		t.Fatal(err)
	}

	inputs := []CompanyInput{{CompanyID: "acme", CompanyName: "Acme", Website: "https://acme.io"}}
	result, err := engine.Run(context.Background(), inputs)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Companies) != 1 {
		t.Fatalf("expected 1 company, got %d", len(result.Companies))
	}
	cc := result.Companies[0]
	if cc.Status != "ok" || len(cc.Contacts) != 1 {
		t.Fatalf("expected 1 verified contact, got status=%s contacts=%d", cc.Status, len(cc.Contacts))
	}
	if cc.Contacts[0].Influence != InfluenceDecisionMaker {
		t.Errorf("CEO should map to decision_maker, got %s", cc.Contacts[0].Influence)
	}
	if len(cc.Rejected) != 1 {
		t.Errorf("hallucinated contact should be rejected with provenance")
	}
	if result.Metrics.LLMCalls != 1 {
		t.Errorf("expected exactly 1 LLM call, got %d", result.Metrics.LLMCalls)
	}

	// Second run must be served from memory: no new LLM calls.
	engine2, err := NewEngine(cfg, nil, fakeSite())
	if err != nil {
		t.Fatal(err)
	}
	result2, err := engine2.Run(context.Background(), inputs)
	if err != nil {
		t.Fatal(err)
	}
	if result2.Metrics.MemoryHits != 1 || result2.Metrics.LLMCalls != 0 {
		t.Errorf("expected memory hit with 0 LLM calls, got hits=%d calls=%d",
			result2.Metrics.MemoryHits, result2.Metrics.LLMCalls)
	}
	if !result2.Companies[0].FromMemory {
		t.Error("memory-served result should be flagged FromMemory")
	}
}

func TestEngineLLMBudget(t *testing.T) {
	provider := &fakeProvider{response: extractionJSON()}
	cfg := DefaultConfig(provider)
	cfg.StateDir = t.TempDir()
	cfg.MaxLLMCalls = 1
	cfg.Workers = 1

	engine, err := NewEngine(cfg, nil, fakeSite())
	if err != nil {
		t.Fatal(err)
	}
	inputs := []CompanyInput{
		{CompanyID: "acme", CompanyName: "Acme", Website: "https://acme.io"},
		{CompanyID: "acme2", CompanyName: "Acme2", Website: "https://acme.io"},
	}
	result, err := engine.Run(context.Background(), inputs)
	if err != nil {
		t.Fatal(err)
	}
	if provider.calls != 1 {
		t.Errorf("budget must cap provider calls at 1, got %d", provider.calls)
	}
	budgetExhausted := 0
	for _, cc := range result.Companies {
		if cc.Status == "llm_budget_exhausted" {
			budgetExhausted++
		}
	}
	if budgetExhausted != 1 {
		t.Errorf("expected 1 company marked llm_budget_exhausted, got %d", budgetExhausted)
	}
}

func TestResolveInputsFiltersAndJoins(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://vendor.io")
	nodeID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "acme")
	g.AddNode(&graph.Node{
		ID:   nodeID,
		Type: graph.NodeTypeCandidateCompany,
		Properties: map[string]string{
			"name":         "Acme Inc",
			"website":      "https://acme.io",
			"linkedin_url": "https://linkedin.com/company/acme",
		},
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})

	opps := []qualify.Opportunity{
		{CompanyID: "acme", CompanyName: "Acme", NextAction: qualify.ActionContactDiscovery},
		{CompanyID: "weak", CompanyName: "Weak", NextAction: qualify.ActionHumanReview},
	}
	inputs := ResolveInputs(opps, g)
	if len(inputs) != 1 {
		t.Fatalf("only contact_discovery opportunities should pass, got %d", len(inputs))
	}
	if inputs[0].Website != "https://acme.io" || inputs[0].CompanyName != "Acme Inc" {
		t.Errorf("graph join failed: %+v", inputs[0])
	}
}

func TestApplyToGraphAddsContactOverlay(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://vendor.io")
	candidateID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "acme")
	g.AddNode(&graph.Node{ID: candidateID, Type: graph.NodeTypeCandidateCompany,
		Value: "Acme", CreatedAt: time.Now(), UpdatedAt: time.Now()})

	result := &Result{Companies: []CompanyContacts{{
		CompanyID: "acme", CompanyName: "Acme", Status: "ok",
		Contacts: []Contact{{
			ID:        graph.GenerateNodeID(graph.NodeTypeContact, "acme_jane doe"),
			CompanyID: "acme", Name: "Jane Doe", Role: "CEO",
			Influence: InfluenceDecisionMaker, Confidence: 90,
			Evidence: []ContactEvidence{{URL: "https://acme.io/team", Excerpt: "Jane Doe is our CEO", RetrievedAt: time.Now()}},
		}},
	}}}

	nodes, rels := ApplyToGraph(g, result, "fake-model")
	if nodes != 2 || rels != 2 { // contact + evidence, CONTACT_FOR + SUPPORTED_BY
		t.Fatalf("expected 2 nodes + 2 rels, got %d/%d", nodes, rels)
	}
	var contactFor bool
	for _, rel := range g.Relationships {
		if rel.Type == graph.RelTypeContactFor && rel.TargetID == candidateID {
			contactFor = true
		}
	}
	if !contactFor {
		t.Error("CONTACT_FOR relationship missing")
	}
}

func TestSplitRoleList(t *testing.T) {
	got := splitRoleList("CEO, CMO; VP Marketing and Heads of Growth / CRO")
	want := []string{"ceo", "cmo", "vp marketing", "heads of growth", "cro"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("splitRoleList = %v, want %v", got, want)
	}
}
