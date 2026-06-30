package discovery_test

import (
	"context"
	"io/ioutil"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providers"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// FakeLLM implements llm.Provider.
type FakeLLM struct {
	Response string
}

func (f *FakeLLM) Complete(ctx context.Context, req llm.CompletionRequest) (*llm.CompletionResponse, error) {
	return &llm.CompletionResponse{
		Content: f.Response,
	}, nil
}

// FakeSearcher implements search.Searcher.
type FakeSearcher struct {
	Results map[string][]search.Result
}

func (f *FakeSearcher) Search(ctx context.Context, query string) ([]search.Result, error) {
	for k, res := range f.Results {
		if strings.Contains(query, k) || strings.Contains(k, query) {
			return res, nil
		}
	}
	return nil, nil
}

const mockPlanJSON = `{
  "profile": {
    "primary_industries": ["Developer Tools", "AI", "Technology"],
    "secondary_industries": ["Cloud Services"],
    "regions": ["United States", "North America"],
    "employee_size_ranges": ["11-50", "51-200"],
    "revenue_ranges": [],
    "keywords": ["LLM", "API", "Semantic Search"],
    "technologies": ["Go", "React"],
    "business_models": ["SaaS"],
    "negative_industries": ["agencies", "consulting"],
    "negative_company_types": ["agency"],
    "buying_trigger_hints": ["funding", "hiring"]
  },
  "strategy": [
    {
      "provider": "Crunchbase",
      "queries": [
        "site:crunchbase.com/organization parallel-ai"
      ]
    },
    {
      "provider": "YC",
      "queries": [
        "site:ycombinator.com/companies exa"
      ]
    }
  ]
}`

func TestEngine_Run(t *testing.T) {
	// Create mock market graph
	g := graph.NewKnowledgeGraph("https://test.ai")
	cNode := &graph.Node{
		ID:    graph.GenerateNodeID(graph.NodeTypeCompany, "Test Vendor"),
		Type:  graph.NodeTypeCompany,
		Value: "Test Vendor",
	}
	g.AddNode(cNode)

	g.AddNode(&graph.Node{
		ID:    graph.GenerateNodeID(graph.NodeTypeCapability, "Search API"),
		Type:  graph.NodeTypeCapability,
		Value: "Search API",
	})
	g.AddNode(&graph.Node{
		ID:    graph.GenerateNodeID(graph.NodeTypeTechnology, "OpenAI"),
		Type:  graph.NodeTypeTechnology,
		Value: "OpenAI",
	})
	g.AddNode(&graph.Node{
		ID:    graph.GenerateNodeID(graph.NodeTypeBuyingTrigger, "hiring"),
		Type:  graph.NodeTypeBuyingTrigger,
		Value: "hiring",
	})

	fakeLLM := &FakeLLM{Response: mockPlanJSON}
	fakeSearch := &FakeSearcher{
		Results: map[string][]search.Result{
			"crunchbase.com": {
				{
					URL:     "https://www.crunchbase.com/organization/parallel-ai",
					Title:   "Parallel AI - Crunchbase",
					Snippet: "Parallel AI (parallel.ai) is a Developer Tools B2B SaaS startup building search APIs with LLM technology. Based in San Francisco, United States. 25 employees. Seed stage funding. We are hiring. We use OpenAI.",
				},
			},
			"ycombinator.com": {
				{
					URL:     "https://www.ycombinator.com/companies/exa",
					Title:   "Exa: Y Combinator profile",
					Snippet: "Exa (exa.ai) is an AI search company building search APIs. 15 employees. Seed stage. Located in United States. We are hiring. Uses OpenAI.",
				},
			},
		},
	}

	tempCacheFile, err := ioutil.TempFile("", "cache_*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tempCacheFile.Name())

	tempCpFile, err := ioutil.TempFile("", "checkpoint_*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tempCpFile.Name())

	cfg := discovery.Config{
		LLMProvider:        fakeLLM,
		MaxCompanies:       10,
		MinScore:           20,
		TargetDomain:       "test.ai",
		CacheFilePath:      tempCacheFile.Name(),
		CacheTTL:           10 * time.Minute,
		CheckpointFilePath: tempCpFile.Name(),
		ModelName:          "mock-model",
	}

	logger := slog.New(slog.NewTextHandler(ioutil.Discard, nil))
	engine := discovery.NewEngine(cfg, fakeSearch, logger)

	result, err := engine.Run(context.Background(), g)
	if err != nil {
		t.Fatalf("engine Run failed: %v", err)
	}

	if result.Metrics.Selected != 2 {
		t.Errorf("expected 2 selected companies, got %d", result.Metrics.Selected)
	}

	// Verify discovery nodes in graph
	candNodes := result.Graph.GetNodesByType(graph.NodeTypeCandidateCompany)
	if len(candNodes) != 2 {
		t.Errorf("expected 2 candidate company nodes, got %d", len(candNodes))
	}

	var hasParallel, hasExa bool
	for _, n := range candNodes {
		if strings.Contains(strings.ToLower(n.Value), "parallel") {
			hasParallel = true
			if n.Properties["website"] != "https://parallel.ai" {
				t.Errorf("expected website 'https://parallel.ai', got %q", n.Properties["website"])
			}
			if n.Properties["funding"] != "Seed" {
				t.Errorf("expected funding 'Seed', got %q", n.Properties["funding"])
			}
		}
		if strings.Contains(strings.ToLower(n.Value), "exa") {
			hasExa = true
		}

		// Verify new structured qualification fields
		if n.Properties["opportunity_score"] == "" {
			t.Errorf("missing opportunity_score property for candidate %q", n.Value)
		}
		if n.Properties["score_breakdown"] == "" {
			t.Errorf("missing score_breakdown property for candidate %q", n.Value)
		}
		if n.Properties["candidate_confidence"] == "" {
			t.Errorf("missing candidate_confidence property for candidate %q", n.Value)
		}
		if n.Properties["research_priority"] == "" {
			t.Errorf("missing research_priority property for candidate %q", n.Value)
		}
		if n.Properties["priority"] == "" {
			t.Errorf("missing priority property for candidate %q", n.Value)
		}
		if n.Properties["discovery_status"] != "QUEUED_FOR_RESEARCH" {
			t.Errorf("expected discovery_status 'QUEUED_FOR_RESEARCH', got %q", n.Properties["discovery_status"])
		}
		if n.Properties["qualification_version"] != "v1.0" {
			t.Errorf("expected qualification_version 'v1.0', got %q", n.Properties["qualification_version"])
		}
		if n.Properties["classification"] == "" {
			t.Errorf("missing classification property for candidate %q", n.Value)
		}
		if n.Properties["primary_industry"] == "" {
			t.Errorf("missing primary_industry property for candidate %q", n.Value)
		}
		if n.Properties["research_difficulty"] != "EASY" && n.Properties["research_difficulty"] != "MEDIUM" && n.Properties["research_difficulty"] != "HARD" {
			t.Errorf("expected valid research_difficulty for candidate %q, got %q", n.Value, n.Properties["research_difficulty"])
		}
		if n.Properties["confidence_details"] == "" {
			t.Errorf("missing confidence_details property for candidate %q", n.Value)
		}
		if n.Trace.Model == "" {
			t.Errorf("expected Trace.Model to be populated for candidate %q", n.Value)
		}
		if n.Trace.SourceExtractor != "qualification_engine" {
			t.Errorf("expected Trace.SourceExtractor to be 'qualification_engine', got %q", n.Trace.SourceExtractor)
		}
	}

	if !hasParallel || !hasExa {
		t.Errorf("missing parallel or exa nodes in output graph")
	}

	// Verify relationship existence
	if len(result.Graph.Relationships) == 0 {
		t.Error("expected relationships in output graph, got 0")
	}
}

func TestEngine_Resume(t *testing.T) {
	// Create mock market graph
	g := graph.NewKnowledgeGraph("https://test.ai")
	cNode := &graph.Node{
		ID:    graph.GenerateNodeID(graph.NodeTypeCompany, "Test Vendor"),
		Type:  graph.NodeTypeCompany,
		Value: "Test Vendor",
	}
	g.AddNode(cNode)

	g.AddNode(&graph.Node{
		ID:    graph.GenerateNodeID(graph.NodeTypeCapability, "Search API"),
		Type:  graph.NodeTypeCapability,
		Value: "Search API",
	})
	g.AddNode(&graph.Node{
		ID:    graph.GenerateNodeID(graph.NodeTypeTechnology, "OpenAI"),
		Type:  graph.NodeTypeTechnology,
		Value: "OpenAI",
	})
	g.AddNode(&graph.Node{
		ID:    graph.GenerateNodeID(graph.NodeTypeBuyingTrigger, "hiring"),
		Type:  graph.NodeTypeBuyingTrigger,
		Value: "hiring",
	})

	fakeSearch := &FakeSearcher{
		Results: map[string][]search.Result{
			"ycombinator.com": {
				{
					URL:     "https://www.ycombinator.com/companies/exa",
					Title:   "Exa: Y Combinator profile",
					Snippet: "Exa (exa.ai) is an AI search company building search APIs. 15 employees. Seed stage. Located in United States. We are hiring. Uses OpenAI.",
				},
			},
		},
	}

	tempCacheFile, err := ioutil.TempFile("", "cache_*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tempCacheFile.Name())

	tempCpFile, err := ioutil.TempFile("", "checkpoint_*.json")
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(tempCpFile.Name())

	cfg := discovery.Config{
		LLMProvider:        &FakeLLM{},
		MaxCompanies:       10,
		MinScore:           20,
		TargetDomain:       "test.ai",
		CacheFilePath:      tempCacheFile.Name(),
		CacheTTL:           10 * time.Minute,
		CheckpointFilePath: tempCpFile.Name(),
	}

	logger := slog.New(slog.NewTextHandler(ioutil.Discard, nil))
	engine := discovery.NewEngine(cfg, fakeSearch, logger)

	// Create checkpoint with Crunchbase query already processed, YC query remaining
	cp := &discovery.Checkpoint{
		Profile: planner.ResearchProfile{
			PrimaryIndustries:    []string{"Developer Tools", "AI", "Technology"},
			Regions:              []string{"United States"},
			EmployeeSizeRanges:   []string{"11-50"},
			Keywords:             []string{"LLM"},
			NegativeIndustries:   []string{"agency"},
			NegativeCompanyTypes: []string{"agency"},
		},
		Queries: []planner.ProviderQuery{
			{
				Provider: "Crunchbase",
				Queries:  []string{"site:crunchbase.com/organization parallel-ai"},
			},
			{
				Provider: "YC",
				Queries:  []string{"site:ycombinator.com/companies exa"},
			},
		},
		CurrentIndex: 1, // Crunchbase skipped, YC processed next
		RawCompanies: []providers.CandidateCompany{
			{
				Name:        "Parallel AI",
				Website:     "https://parallel.ai",
				Description: "Parallel AI (parallel.ai) is a Developer Tools B2B SaaS startup building search APIs with LLM technology. Based in San Francisco, United States. 25 employees. Seed stage funding. We are hiring. We use OpenAI.",
				Employees:   "11-50",
				Funding:     "Seed",
				Location:    "United States",
				Industry:    "Technology",
				Confidence:  0.92,
				Provider:    "Crunchbase",
				ProviderURL: "https://www.crunchbase.com/organization/parallel-ai",
			},
		},
	}

	result, err := engine.Resume(context.Background(), g, cp)
	if err != nil {
		t.Fatalf("engine Resume failed: %v", err)
	}

	if result.Metrics.Selected != 2 {
		t.Errorf("expected 2 selected companies (one from checkpoint, one from resumed YC search), got %d", result.Metrics.Selected)
	}
}
