package qualification

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

func TestEvaluateCompany_DeterministicScoring(t *testing.T) {
	mockProv := llm.NewMockProvider()

	// Hot Lead with multiple positive and negative signals
	mockProv.Responses["You are the Lead Qualification Engine for an AI lead generation platform"] = `{
		"decision": "HOT_LEAD",
		"confidence": 95,
		"buying_signals": ["Looking for alternative", "Hiring SDR", "Replacing legacy software"],
		"negative_signals": ["Incompatible tech stack"],
		"reasoning": "Fits GTM requirements very closely.",
		"needs_human_review": false
	}`

	engine := New(mockProv)
	input := QualificationInput{
		BusinessDescription: "We sell B2B AI marketing software.",
		ICP:                 types.CustomerUnderstanding{Geographies: "US"},
		Company: CompanySummary{
			Name:    "Stripe",
			Website: "stripe.com",
		},
		Evidence: []Evidence{
			{Snippet: "Replacing legacy alerts", PageType: "post"},
		},
	}

	result, err := engine.EvaluateCompany(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Decision != HotLead {
		t.Errorf("expected decision to be HOT_LEAD, got %q", result.Decision)
	}

	// Score math:
	// HOT_LEAD baseline = 90
	// 3 buying signals * 3 = +9
	// 1 negative signals * 5 = -5
	// Total = 94
	if result.QualificationScore != 94 {
		t.Errorf("expected score 94, got %d", result.QualificationScore)
	}

	if !result.ShouldResearch() {
		t.Errorf("expected ShouldResearch() to be true for HOT_LEAD")
	}
}

func TestEvaluateCompany_ClampedScoring(t *testing.T) {
	mockProv := llm.NewMockProvider()

	// Low Priority with many negative signals (clamping check)
	mockProv.Responses["You are the Lead Qualification Engine for an AI lead generation platform"] = `{
		"decision": "REJECT",
		"confidence": 85,
		"buying_signals": [],
		"negative_signals": ["Out of region", "Too small", "Competitor product", "No budget", "Invalid vertical"],
		"reasoning": "Does not fit ICP.",
		"needs_human_review": false
	}`

	engine := New(mockProv)
	input := QualificationInput{}
	result, err := engine.EvaluateCompany(context.Background(), input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.Decision != Reject {
		t.Errorf("expected decision to be REJECT, got %q", result.Decision)
	}

	// Score math:
	// REJECT baseline = 10
	// Penalty = 5 * 5 = 25 (capped at -20)
	// Total = 10 - 20 = -10 (clamped to 0)
	if result.QualificationScore != 0 {
		t.Errorf("expected score 0, got %d", result.QualificationScore)
	}

	if result.ShouldResearch() {
		t.Errorf("expected ShouldResearch() to be false for REJECT")
	}
}
