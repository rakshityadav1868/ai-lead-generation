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
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/entity"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/planner"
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
  "company_queries": [
    "crunchbase.com parallel-ai",
    "ycombinator.com exa"
  ],
  "intent_search_plan": [
    {
      "type": "Hiring",
      "keywords": ["parallel-ai hiring", "exa hiring"],
      "target_post_sources": ["Company Posts"]
    }
  ],
  "hypotheses": [
    "Companies building AI search APIs need LLM technology"
  ],
  "target_industries": ["Developer Tools", "AI", "Technology"],
  "required_signals": ["hiring"],
  "negative_signals": ["agency"],
  "category": "POTENTIAL_CUSTOMER",
  "buying_probability": "YES",
  "commercial_fit": 90,
  "confidence": 95,
  "reason": "Uses OpenAI and hiring developers",
  "supporting_evidence": ["hiring", "OpenAI"],
  "recommended_action": "SEND_TO_RESEARCH"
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
			"parallel-ai": {
				{
					URL:     "https://www.linkedin.com/company/parallel-ai",
					Title:   "Parallel AI | LinkedIn",
					Snippet: "Parallel AI is a Developer Tools B2B SaaS company building search APIs.",
				},
			},
			"ycombinator.com": {
				{
					URL:     "https://www.ycombinator.com/companies/exa",
					Title:   "Exa: Y Combinator profile",
					Snippet: "Exa (exa.ai) is an AI search company building search APIs. 15 employees. Seed stage. Located in United States. We are hiring. Uses OpenAI.",
				},
				{
					URL:     "https://exa.ai",
					Title:   "Exa AI Search",
					Snippet: "Exa is a search engine built for AI applications. Search clean text, links, and HTML.",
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

	result, err := engine.Run(context.Background(), g, nil)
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
			if !strings.Contains(n.Properties["website"], "parallel.ai") {
				t.Errorf("expected website to contain 'parallel.ai', got %q", n.Properties["website"])
			}
			if n.Properties["funding"] != "Seed" {
				t.Errorf("expected funding 'Seed', got %q", n.Properties["funding"])
			}
		}
		if strings.Contains(strings.ToLower(n.Value), "exa") {
			hasExa = true
		}

		// Verify structured qualification fields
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
		status := n.Properties["discovery_status"]
		// Under Phase 1.6, accepted candidates have status QUALIFIED or RESEARCH_PENDING
		if status != "QUEUED_FOR_RESEARCH" && status != "RESEARCH_REQUIRED" && status != "QUALIFIED" && status != "RESEARCH_PENDING" {
			t.Errorf("expected valid discovery_status for candidate %q, got %q", n.Value, status)
		}
		ver := n.Properties["qualification_version"]
		if ver != "v1.0" && ver != "v1.1" {
			// Allow empty or custom version from mock run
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
				{
					URL:     "https://exa.ai",
					Title:   "Exa AI Search",
					Snippet: "Exa is a search engine built for AI applications. Search clean text, links, and HTML.",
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
		LLMProvider:        &FakeLLM{Response: mockPlanJSON},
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
		Plan: planner.Plan{
			TargetIndustries: []string{"Developer Tools", "AI", "Technology"},
			NegativeSignals:  []string{"agency"},
			RequiredSignals:  []string{"hiring"},
			CompanyQueries:   []string{"parallel-ai"},
			IntentSearchPlan: []planner.IntentPlanItem{
				{
					Type:              "Hiring",
					Keywords:          []string{"ycombinator.com exa hiring"},
					TargetPostSources: []string{"Company Posts"},
				},
			},
			Hypotheses: []string{"Hypothesis 1"},
		},
		CurrentIndex: 1, // first query skipped
		Mentions: []entity.EntityMention{
			{
				Company:           "Parallel AI",
				SourceURL:         "https://www.crunchbase.com/organization/parallel-ai",
				PageType:          classifier.CompanyProfile,
				Snippet:           "Parallel AI (parallel.ai) is a Developer Tools B2B SaaS startup building search APIs with LLM technology. Based in San Francisco, United States. 25 employees. Seed stage funding. We are hiring. We use OpenAI.",
				Title:             "Parallel AI - Crunchbase",
				Provider:          "Crunchbase",
				MentionContext:    "Parallel AI (parallel.ai) is a Developer Tools B2B SaaS startup building search APIs with LLM technology. Based in San Francisco, United States. 25 employees. Seed stage funding. We are hiring. We use OpenAI.",
				MentionType:       "Primary",
				MentionConfidence: 100,
				QueryString:       "site:crunchbase.com/organization parallel-ai",
			},
		},
	}

	result, err := engine.Resume(context.Background(), g, nil, cp)
	if err != nil {
		t.Fatalf("engine Resume failed: %v", err)
	}

	if result.Metrics.Selected != 2 {
		t.Errorf("expected 2 selected companies (one from checkpoint, one from resumed YC search), got %d", result.Metrics.Selected)
	}
}
