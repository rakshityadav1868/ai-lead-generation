package adaptive

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func TestCoverageAnalyzer(t *testing.T) {
	plan := &types.PlannerStrategy{
		DiscoveryDimensions: types.DiscoveryDimensions{
			Industries:   []string{"AI", "FinTech", "Healthcare"},
			Technologies: []string{"React", "TensorFlow", "Postgres"},
			PainPoints:   []string{"scaling issues", "slow queries"},
			Competitors:  []string{"Mem0", "LangChain"},
		},
		CustomerUnderstanding: types.CustomerUnderstanding{
			Geographies: "US, Europe, India",
		},
	}

	companies := []merge.CandidateCompany{
		{
			Name:         "Zep",
			Industry:     "Artificial Intelligence (AI)",
			Specialities: []string{"TensorFlow", "React", "Vector Database"},
			Location:     "San Francisco, US",
			Signals:      []string{"[Pain Point] slow queries", "[Competitor Mention] Mem0"},
		},
		{
			Name:         "PayStart",
			Industry:     "Financial Technology (FinTech)",
			Specialities: []string{"Go", "Postgres"},
			Location:     "Berlin, Europe",
			Signals:      []string{"scaling issues"},
		},
	}

	analyzer := NewCoverageAnalyzer()
	summary := analyzer.Analyze(companies, plan)

	// Check industries
	if summary.ActiveIndustries != 2 {
		t.Errorf("Expected 2 active industries, got %d", summary.ActiveIndustries)
	}
	if summary.TotalIndustries != 3 {
		t.Errorf("Expected 3 total industries, got %d", summary.TotalIndustries)
	}
	if len(summary.MissingIndustries) != 1 || summary.MissingIndustries[0] != "Healthcare" {
		t.Errorf("Expected Healthcare to be missing, got %v", summary.MissingIndustries)
	}

	// Check technologies
	if summary.ActiveTechnologies != 3 {
		t.Errorf("Expected 3 active technologies, got %d", summary.ActiveTechnologies)
	}
	if len(summary.MissingTechnologies) != 0 {
		t.Errorf("Expected no missing technologies, got %v", summary.MissingTechnologies)
	}

	// Check regions
	if summary.ActiveRegions != 2 {
		t.Errorf("Expected 2 active regions, got %d", summary.ActiveRegions)
	}
	if len(summary.MissingRegions) != 1 || summary.MissingRegions[0] != "India" {
		t.Errorf("Expected India to be missing, got %v", summary.MissingRegions)
	}

	// Check signals (Competitors + PainPoints + Alternatives + Integrations)
	if summary.ActiveSignals != 3 { // scaling issues (PayStart), slow queries (Zep), Mem0 (Zep). LangChain is missing.
		t.Errorf("Expected 3 active signals, got %d", summary.ActiveSignals)
	}
}

func TestDiscoveryMemory(t *testing.T) {
	tmpDir := t.TempDir()
	memPath := filepath.Join(tmpDir, "memory.json")

	mem := NewDiscoveryMemory()
	mem.SearchedQueries = append(mem.SearchedQueries, "replacing Mem0")
	mem.FailedQueries = append(mem.FailedQueries, "hiring PR manager")
	mem.QueryMetrics["replacing Mem0"] = QueryEffectiveness{
		Query:              "replacing Mem0",
		CompaniesFound:     10,
		QualifiedCompanies: 5,
		PostsFound:         15,
	}

	err := mem.SaveToFile(memPath)
	if err != nil {
		t.Fatalf("Failed to save memory: %v", err)
	}

	loaded, err := LoadMemoryFromFile(memPath)
	if err != nil {
		t.Fatalf("Failed to load memory: %v", err)
	}

	if len(loaded.SearchedQueries) != 1 || loaded.SearchedQueries[0] != "replacing Mem0" {
		t.Errorf("Loaded searched queries mismatch: %v", loaded.SearchedQueries)
	}
	if len(loaded.FailedQueries) != 1 || loaded.FailedQueries[0] != "hiring PR manager" {
		t.Errorf("Loaded failed queries mismatch: %v", loaded.FailedQueries)
	}
	metric, ok := loaded.QueryMetrics["replacing Mem0"]
	if !ok || metric.CompaniesFound != 10 {
		t.Errorf("Loaded metrics mismatch: %+v", metric)
	}
}

func TestAdaptivePlanner(t *testing.T) {
	mockProv := llm.NewMockProvider()
	mockProv.Responses["You are a Senior B2B Go-to-Market (GTM) SDR Lead"] = `{
		"company_query_groups": [
			{
				"category": "Healthcare AI",
				"queries": [
					{
						"query": "Healthcare AI Startup",
						"priority": "High",
						"expected_company_count": 10,
						"category": "Healthcare AI",
						"reason": "Targeting missing industry",
						"confidence": 90
					}
				]
			}
		],
		"post_query_groups": [],
		"reasoning": "Healthcare was missing, so generating healthcare queries."
	}`

	planner := NewAdaptivePlanner(mockProv)

	marketGraph := graph.NewKnowledgeGraph("https://example.com")
	businessGraph := graph.NewKnowledgeGraph("https://example.com")
	prevPlan := &types.PlannerStrategy{}
	coverage := &CoverageSummary{
		MissingIndustries: []string{"Healthcare"},
	}
	mem := NewDiscoveryMemory()

	plan, err := planner.Plan(context.Background(), marketGraph, businessGraph, prevPlan, coverage, mem)
	if err != nil {
		t.Fatalf("Planning failed: %v", err)
	}

	if len(plan.CompanyQueries) != 1 || plan.CompanyQueries[0].Query != "Healthcare AI Startup" {
		t.Errorf("Expected 1 company query 'Healthcare AI Startup', got %v", plan.CompanyQueries)
	}
}
