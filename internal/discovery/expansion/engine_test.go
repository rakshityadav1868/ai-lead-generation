package expansion

import (
	"context"
	"errors"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

func TestSemanticNormalizeKey(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"Hiring First SDR", "hire first sales_development_representative"},
		{"Hiring Sales Development Representative", "hire sales_development_representative"},
		{"replacing Google Alerts", "replace google alert"},
		{"Switching from VisualPing", "switch from visualping"},
		{"AI Startups", "artificial_intelligence startup"},
		{"b2b platforms", "business_to_business platform"},
	}

	for _, tc := range tests {
		got := semanticNormalizeKey(tc.input)
		if got != tc.expected {
			t.Errorf("semanticNormalizeKey(%q) = %q; expected %q", tc.input, got, tc.expected)
		}
	}
}

func TestEngine_Expand_Success(t *testing.T) {
	mockProv := llm.NewMockProvider()
	mockProv.DefaultResponse = `{
		"company_queries": [
			{
				"query": "OpenAI alternative",
				"parent_query": "AI Startup",
				"expansion_type": "Alternative",
				"reason": "Identify direct competitors in AI space",
				"planner_category": "Technology Startups",
				"priority": "High",
				"confidence": 90
			}
		],
		"post_queries": [
			{
				"query": "Replacing Google Alerts",
				"parent_query": "Replacing Google Alerts",
				"expansion_type": "original",
				"reason": "Original query",
				"planner_category": "Alternative Products",
				"priority": "High",
				"confidence": 95
			},
			{
				"query": "Migrating from Google Alerts",
				"parent_query": "Replacing Google Alerts",
				"expansion_type": "Migration",
				"reason": "Look for migration intents",
				"planner_category": "Alternative Products",
				"priority": "High",
				"confidence": 85
			}
		]
	}`

	engine := NewEngine(mockProv, 50, 50, 70, 0.35)

	plan := &types.PlannerStrategy{
		CompanyQueries: []types.QueryStrategy{
			{Query: "AI Startup", Category: "Technology Startups", Priority: "High", Confidence: 90},
		},
		PostQueries: []types.QueryStrategy{
			{Query: "Replacing Google Alerts", Category: "Alternative Products", Priority: "High", Confidence: 95},
		},
	}

	expanded, metrics, err := engine.Expand(context.Background(), plan)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// OpenAI alternative + AI Startup (injected) = 2
	if len(expanded.CompanyQueries) != 2 {
		t.Errorf("expected 2 company queries, got %d", len(expanded.CompanyQueries))
	}

	// Replacing Google Alerts + Migrating from Google Alerts = 2
	if len(expanded.PostQueries) != 2 {
		t.Errorf("expected 2 post queries, got %d", len(expanded.PostQueries))
	}

	// Lineage verification
	for _, q := range expanded.CompanyQueries {
		if q.Query == "OpenAI alternative" {
			if q.ParentQuery != "AI Startup" || q.ExpansionType != "Alternative" || q.PlannerCategory != "Technology Startups" {
				t.Errorf("incorrect lineage for OpenAI alternative: %+v", q)
			}
		}
	}

	if metrics.PlannerQueries != 2 {
		t.Errorf("expected 2 planner queries, got %d", metrics.PlannerQueries)
	}
	if metrics.ExpandedQueries != 4 {
		t.Errorf("expected 4 expanded queries, got %d", metrics.ExpandedQueries)
	}
	if metrics.RemovedDuplicates != 0 {
		t.Errorf("expected 0 removed duplicates, got %d", metrics.RemovedDuplicates)
	}
	if metrics.ExpansionRatio != 2.0 {
		t.Errorf("expected expansion ratio 2.0, got %f", metrics.ExpansionRatio)
	}
}

func TestEngine_Expand_Fallback(t *testing.T) {
	// A provider that always errors
	errorProv := &errorLLMProvider{}
	engine := NewEngine(errorProv, 50, 50, 70, 0.35)

	plan := &types.PlannerStrategy{
		CompanyQueries: []types.QueryStrategy{
			{Query: "AI Startup", Category: "Technology Startups", Priority: "High", Confidence: 90},
		},
	}

	expanded, metrics, err := engine.Expand(context.Background(), plan)
	if err != nil {
		t.Fatalf("unexpected error during fallback: %v", err)
	}

	if len(expanded.CompanyQueries) != 1 || expanded.CompanyQueries[0].Query != "AI Startup" {
		t.Errorf("fallback should return original queries untouched")
	}

	if metrics.PlannerQueries != 1 || metrics.ExpandedQueries != 1 {
		t.Errorf("incorrect metrics: %+v", metrics)
	}
}

func TestEngine_Expand_DiversityCheckRetry(t *testing.T) {
	mockProv := &countingLLMProvider{
		responses: []string{
			// First response: 5 hiring queries (not diverse, dominates category since original categories count is > 1)
			`{
				"company_queries": [],
				"post_queries": [
					{"query": "Hiring SDR 1", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90},
					{"query": "Hiring SDR 2", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90},
					{"query": "Hiring SDR 3", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90},
					{"query": "Hiring SDR 4", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90},
					{"query": "Hiring SDR 5", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90},
					{"query": "Hiring SDR 6", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90},
					{"query": "Hiring SDR 7", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90},
					{"query": "Hiring SDR 8", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90},
					{"query": "Hiring SDR 9", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90},
					{"query": "Hiring SDR 10", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90},
					{"query": "Hiring SDR 11", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90},
					{"query": "Hiring SDR 12", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "High", "confidence": 90}
				]
			}`,
			// Second response: Diverse queries
			`{
				"company_queries": [
					{"query": "Sales Development Agency", "parent_query": "Hiring SDR", "expansion_type": "Competitor", "reason": "Reason", "planner_category": "Competitors", "priority": "High", "confidence": 90}
				],
				"post_queries": [
					{"query": "Replacing Outreach", "parent_query": "Outreach", "expansion_type": "Alternative", "reason": "Reason", "planner_category": "Tools", "priority": "High", "confidence": 85},
					{"query": "Hiring AE", "parent_query": "Hiring SDR", "expansion_type": "Hiring", "reason": "Reason", "planner_category": "Hiring", "priority": "Medium", "confidence": 90}
				]
			}`,
		},
	}

	engine := NewEngine(mockProv, 50, 50, 70, 0.35)

	plan := &types.PlannerStrategy{
		CompanyQueries: []types.QueryStrategy{
			{Query: "Sales Development", Category: "Competitors", Priority: "High", Confidence: 90},
		},
		PostQueries: []types.QueryStrategy{
			{Query: "Hiring SDR", Category: "Hiring", Priority: "High", Confidence: 90},
			{Query: "Outreach", Category: "Tools", Priority: "Medium", Confidence: 85},
		},
	}

	expanded, _, err := engine.Expand(context.Background(), plan)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if mockProv.calls != 2 {
		t.Errorf("expected 2 LLM calls due to diversity retry, got %d", mockProv.calls)
	}

	// Verify that the second (diverse) response was used
	hasOutreach := false
	for _, q := range expanded.PostQueries {
		if q.Query == "Replacing Outreach" {
			hasOutreach = true
		}
	}
	if !hasOutreach {
		t.Errorf("expected queries from the second diverse LLM response")
	}
}

type errorLLMProvider struct{}

func (e *errorLLMProvider) Complete(ctx context.Context, req llm.CompletionRequest) (*llm.CompletionResponse, error) {
	return nil, errors.New("LLM error")
}

func (e *errorLLMProvider) IsRetryable(err error) bool {
	return false
}

type countingLLMProvider struct {
	responses []string
	calls     int
}

func (c *countingLLMProvider) Complete(ctx context.Context, req llm.CompletionRequest) (*llm.CompletionResponse, error) {
	if c.calls >= len(c.responses) {
		return nil, errors.New("no more responses configured")
	}
	resp := &llm.CompletionResponse{
		Content: c.responses[c.calls],
	}
	c.calls++
	return resp, nil
}

func (c *countingLLMProvider) IsRetryable(err error) bool {
	return false
}
