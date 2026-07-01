package buyer_test

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/buyer"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/deduplicator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type FakeLLM struct {
	Response string
}

func (f *FakeLLM) Complete(ctx context.Context, req llm.CompletionRequest) (*llm.CompletionResponse, error) {
	return &llm.CompletionResponse{
		Content: f.Response,
	}, nil
}

func TestRunEligibilityReasoning_AutomaticRejections(t *testing.T) {
	ctx := context.Background()

	// 1. Test Match Target Domain
	c := deduplicator.DeduplicatedCompany{
		Name:    "Clerk",
		Website: "https://clerk.com",
	}
	elig, err := buyer.RunEligibilityReasoning(ctx, nil, nil, nil, c, "Company", nil, "clerk.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if elig.RecommendedAction != "REJECT" || elig.Category != "DIRECT_COMPETITOR" {
		t.Errorf("expected rejection as direct competitor for matching domain, got action=%q, category=%q", elig.RecommendedAction, elig.Category)
	}

	// 2. Test Competitor Node Match
	c2 := deduplicator.DeduplicatedCompany{
		Name:    "Auth0",
		Website: "https://auth0.com",
	}
	vendorGraph := graph.NewKnowledgeGraph("https://clerk.com")
	vendorGraph.AddNode(&graph.Node{
		ID:    graph.GenerateNodeID(graph.NodeTypeCompetitor, "Auth0"),
		Type:  graph.NodeTypeCompetitor,
		Value: "Auth0",
	})
	elig2, err := buyer.RunEligibilityReasoning(ctx, nil, vendorGraph, nil, c2, "Company", nil, "clerk.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if elig2.RecommendedAction != "REJECT" || elig2.Reason != "Candidate matches a known competitor name in business/market graph" {
		t.Errorf("expected rejection for known competitor match, got action=%q, reason=%q", elig2.RecommendedAction, elig2.Reason)
	}

	// 3. Test Deterministic Competitor Classification
	c3 := deduplicator.DeduplicatedCompany{
		Name:    "Stytch",
		Website: "https://stytch.com",
	}
	elig3, err := buyer.RunEligibilityReasoning(ctx, nil, nil, nil, c3, "Competitor", nil, "clerk.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if elig3.RecommendedAction != "REJECT" || elig3.Reason != "Deterministic qualification classified the candidate as a competitor/comparison site" {
		t.Errorf("expected rejection for Competitor candidateType, got action=%q, reason=%q", elig3.RecommendedAction, elig3.Reason)
	}

	// 4. Test Negative Target List from Research Profile
	c4 := deduplicator.DeduplicatedCompany{
		Name:    "Consulting Agency X",
		Website: "https://agencyx.com",
	}
	negativeTargets := []string{"agency"}
	elig4, err := buyer.RunEligibilityReasoning(ctx, nil, nil, nil, c4, "Company", negativeTargets, "clerk.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if elig4.RecommendedAction != "REJECT" || elig4.Reason != "Matches negative target from research profile: agency" {
		t.Errorf("expected rejection for negative target match, got action=%q, reason=%q", elig4.RecommendedAction, elig4.Reason)
	}
}

func TestRunEligibilityReasoning_LLMReasoning(t *testing.T) {
	ctx := context.Background()

	c := deduplicator.DeduplicatedCompany{
		Name:        "Linear",
		Website:     "https://linear.app",
		Description: "Issue tracker for high performance teams.",
		Snippets:    []string{"Linear is an issue tracking tool."},
	}

	fakeLLMResponse := `{
		"category": "POTENTIAL_CUSTOMER",
		"buying_probability": "YES",
		"commercial_fit": 95,
		"confidence": 90,
		"reason": "They build software requiring user auth but do not sell auth.",
		"supporting_evidence": ["SaaS product"],
		"contradicting_evidence": [],
		"missing_evidence": [],
		"recommended_research": [],
		"recommended_action": "SEND_TO_RESEARCH"
	}`

	fakeLLM := &FakeLLM{Response: fakeLLMResponse}
	elig, err := buyer.RunEligibilityReasoning(ctx, fakeLLM, nil, nil, c, "Company", nil, "clerk.com")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if elig.RecommendedAction != "SEND_TO_RESEARCH" {
		t.Errorf("expected LLM response to accept Linear with SEND_TO_RESEARCH, got recommended_action=%q", elig.RecommendedAction)
	}
	if elig.CommercialFit != 95 {
		t.Errorf("expected commercial fit 95, got %d", elig.CommercialFit)
	}
	if elig.Category != "POTENTIAL_CUSTOMER" {
		t.Errorf("expected category POTENTIAL_CUSTOMER, got %q", elig.Category)
	}
}
