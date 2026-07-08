package market_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/search"
)

// stubProvider returns pre-configured JSON responses based on the system prompt content.
type stubProvider struct {
	planResponse      string
	evidenceResponse  string
	inferenceResponse string
}

func (s *stubProvider) Complete(_ context.Context, req llm.CompletionRequest) (*llm.CompletionResponse, error) {
	prompt := strings.ToLower(req.SystemPrompt)
	if strings.Contains(prompt, "structured research plan") || strings.Contains(prompt, "gtm research") || strings.Contains(prompt, "research plan") {
		return &llm.CompletionResponse{Content: s.planResponse}, nil
	}
	if strings.Contains(prompt, "information extraction bot") || strings.Contains(prompt, "verbatim text excerpt") {
		return &llm.CompletionResponse{Content: s.evidenceResponse}, nil
	}
	if strings.Contains(prompt, "synthesis engine") || strings.Contains(prompt, "market understanding") {
		return &llm.CompletionResponse{Content: s.inferenceResponse}, nil
	}
	return nil, fmt.Errorf("stub provider: unexpected system prompt: %s", req.SystemPrompt)
}

func (s *stubProvider) IsRetryable(err error) bool {
	return false
}

type mockSearchClient struct {
	results []search.Result
	err     error
}

func (m *mockSearchClient) Search(query string) ([]search.Result, error) {
	if m.err != nil {
		return nil, m.err
	}
	return m.results, nil
}

func newTestGraph(rootURL string) *graph.KnowledgeGraph {
	g := &graph.KnowledgeGraph{
		Nodes: make(map[string]*graph.Node),
		Metadata: graph.GraphMetadata{
			RootURL:      rootURL,
			GraphVersion: "1.0.0",
		},
	}
	g.Relationships = []*graph.Relationship{}

	companyID := graph.GenerateNodeID(graph.NodeTypeCompany, "Parallel AI")
	g.Nodes[companyID] = &graph.Node{
		ID:         companyID,
		Type:       graph.NodeTypeCompany,
		Value:      "Parallel AI",
		Confidence: 95,
		Evidence:   []graph.Evidence{{PageURL: rootURL, PageType: "homepage", Snippet: "Parallel AI", Confidence: 95}},
		Properties: map[string]string{"description": "AI legal research platform"},
	}

	return g
}

func TestEngine_Run_NoExternalEvidence(t *testing.T) {
	planJSON := `{
  "research_tasks": [
    {
      "name": "ICP Discovery",
      "goal": "Find who buys this product",
      "queries": ["legal AI startup funding 2024"]
    }
  ]
}`

	stub := &stubProvider{
		planResponse: planJSON,
	}

	cfg := market.DefaultConfig(stub, "parallel.ai")
	cfg.MaxQueries = 1
	cfg.MaxPages = 0 // No pages fetched
	cfg.MinConfidence = 40

	engine := market.NewEngine(cfg)
	ctx := context.Background()

	g := newTestGraph("https://parallel.ai")
	result, err := engine.Run(ctx, g)
	if err != nil {
		t.Fatalf("engine.Run failed: %v", err)
	}

	if result.Metrics.PagesFetched != 0 {
		t.Errorf("expected 0 pages fetched, got %d", result.Metrics.PagesFetched)
	}
	if result.Metrics.NodesAdded != 0 {
		t.Errorf("expected 0 nodes added when no evidence is fetched, got %d", result.Metrics.NodesAdded)
	}
}

func TestEngine_Run_WithFetchedPagesAndValidatedEvidence(t *testing.T) {
	// Set up local test server to act as a fetched page
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte(`<html><body><h1>Parallel AI funding</h1><p>We raised 50 million series B funding last week</p></body></html>`))
	}))
	defer ts.Close()

	// Direct query to local mock server
	planJSON := `{
  "research_tasks": [
    {
      "name": "Funding Trigger",
      "goal": "Verify if Parallel AI raised capital recently",
      "queries": ["parallel ai funding query"]
    }
  ]
}`

	evidenceJSON := fmt.Sprintf(`{
  "extracted_facts": [
    {
      "fact": "Raised 50 million series B funding",
      "snippet": "raised 50 million series B funding last week",
      "category": "funding",
      "source_url": "%s",
      "reasoning": "verifies recent capital raise",
      "confidence": 95
    }
  ]
}`, ts.URL)

	inferenceJSON := fmt.Sprintf(`{
  "primary_industries": [],
  "secondary_industries": [],
  "icp": {
    "employee_size_ranges": [],
    "revenue_ranges": [],
    "technical_maturity": [],
    "regions": [],
    "departments": []
  },
  "tech_signals": [],
  "buying_triggers": [
    {
      "value": "Recently Raised Capital",
      "confidence": 90,
      "reasoning": "Parallel AI raised Series B funding as confirmed by TechCrunch.",
      "supporting_evidence_ids": ["fact_1"],
      "source_urls": ["%s"],
      "generated_from": "funding",
      "capability": "Funding Analysis"
    }
  ],
  "pain_triggers": [],
  "negative_targets": [],
  "search_strategies": [],
  "competitors": []
}`, ts.URL)

	stub := &stubProvider{
		planResponse:      planJSON,
		evidenceResponse:  evidenceJSON,
		inferenceResponse: inferenceJSON,
	}

	cfg := market.DefaultConfig(stub, "parallel.ai")
	cfg.MaxQueries = 1
	cfg.MaxPages = 1
	cfg.MinConfidence = 40

	engine := market.NewEngine(cfg)
	mockSearch := &mockSearchClient{
		results: []search.Result{
			{
				Title:   "Parallel AI Funding News",
				URL:     ts.URL,
				Snippet: "Parallel AI raised 50 million series B funding last week",
			},
		},
	}
	engine.SetSearchClient(mockSearch)

	ctx := context.Background()

	g := newTestGraph("https://parallel.ai")
	result, err := engine.Run(ctx, g)
	if err != nil {
		t.Fatalf("engine.Run failed: %v", err)
	}

	if result.Metrics.PagesFetched != 1 {
		t.Errorf("expected 1 page fetched, got %d", result.Metrics.PagesFetched)
	}
	if result.Metrics.NodesAdded == 0 {
		t.Error("expected nodes to be added from inference")
	}

	triggers := result.Graph.GetNodesByType(graph.NodeTypeBuyingTrigger)
	if len(triggers) == 0 {
		t.Fatal("expected buying trigger node")
	}

	trig := triggers[0]
	if trig.Value != "Recently Raised Capital" {
		t.Errorf("expected Recently Raised Capital, got %s", trig.Value)
	}
	if trig.Properties["inference_type"] != "buying_trigger" {
		t.Errorf("expected inference_type buying_trigger, got %s", trig.Properties["inference_type"])
	}
	if trig.Properties["supporting_evidence_ids"] != "fact_1" {
		t.Errorf("expected supporting_evidence_ids fact_1, got %s", trig.Properties["supporting_evidence_ids"])
	}
	if trig.Properties["source_urls"] != ts.URL {
		t.Errorf("expected source_urls to match test server, got %s", trig.Properties["source_urls"])
	}
	if trig.Properties["generated_from"] != "funding" {
		t.Errorf("expected generated_from funding, got %s", trig.Properties["generated_from"])
	}

	// Check first-class Evidence node
	evidenceNodes := result.Graph.GetNodesByType(graph.NodeTypeEvidence)
	if len(evidenceNodes) == 0 {
		t.Fatal("expected first-class evidence nodes in the graph")
	}
	evNode := evidenceNodes[0]
	if evNode.Value != "Raised 50 million series B funding" {
		t.Errorf("expected evidence value to be summary fact claim, got %q", evNode.Value)
	}
	if evNode.Properties["snippet"] != "raised 50 million series B funding last week" {
		t.Errorf("expected verbatim snippet in evidence properties, got %q", evNode.Properties["snippet"])
	}

	// Verify trig has the evidence ID linked
	if len(trig.EvidenceIDs) == 0 {
		t.Fatal("expected trig to have EvidenceIDs linked")
	}
	if trig.EvidenceIDs[0] != evNode.ID {
		t.Errorf("expected trig evidence ID to match evNode ID, got %s != %s", trig.EvidenceIDs[0], evNode.ID)
	}

	// Verify the direct SUPPORTS relationship exists from Evidence to Buying Trigger
	directRelFound := false
	for _, rel := range result.Graph.Relationships {
		if rel.SourceID == evNode.ID && rel.TargetID == trig.ID && rel.Type == graph.RelTypeSupports {
			directRelFound = true
			break
		}
	}
	if !directRelFound {
		t.Error("expected direct SUPPORTS relationship from Evidence node to Buying Trigger node")
	}
}

func TestEngine_Run_NilGraph(t *testing.T) {
	stub := &stubProvider{}
	cfg := market.DefaultConfig(stub, "example.com")
	engine := market.NewEngine(cfg)

	_, err := engine.Run(context.Background(), nil)
	if err == nil {
		t.Error("expected error for nil graph")
	}
}
