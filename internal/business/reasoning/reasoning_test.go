package reasoning

import (
	"context"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func TestReasoning_Normalizer(t *testing.T) {
	entities := []extractor.Entity{
		{Type: graph.NodeTypeCompany, Value: "stripe  inc"},
		{Type: graph.NodeTypeProduct, Value: "payment orchestration ai platform"},
		{Type: graph.NodeTypeCompetitor, Value: "OpenAI GPT-5"},
		{Type: graph.NodeTypeCompetitor, Value: "Gemini Deep Research"},
		{Type: graph.NodeTypeCompetitor, Value: "Exa"},
		{Type: graph.NodeTypeCompetitor, Value: "Tavily"},
	}

	norm := NormalizeEntities(entities)
	
	// We expect 3 entities remaining: stripe Inc, payment orchestration AI platform, Exa, Tavily
	// The model/deep research competitor noise must be filtered out.
	var finalVals []string
	for _, e := range norm {
		finalVals = append(finalVals, e.Value)
	}

	expectedCount := 4
	if len(norm) != expectedCount {
		t.Errorf("expected %d normalized entities, got %d: %v", expectedCount, len(norm), finalVals)
	}

	// Verify values
	if norm[0].Value != "stripe Inc" {
		t.Errorf("expected 'stripe Inc', got %q", norm[0].Value)
	}
	
	// Verify Exa and Tavily are present
	hasExa := false
	hasTavily := false
	hasGPT := false
	for _, val := range finalVals {
		if val == "Exa" {
			hasExa = true
		}
		if val == "Tavily" {
			hasTavily = true
		}
		if strings.Contains(strings.ToLower(val), "gpt") {
			hasGPT = true
		}
	}
	if !hasExa || !hasTavily {
		t.Errorf("expected Exa and Tavily to be kept: %v", finalVals)
	}
	if hasGPT {
		t.Errorf("expected OpenAI GPT-5 to be filtered out: %v", finalVals)
	}
}

func TestReasoning_Inferrer(t *testing.T) {
	mock := llm.NewMockProvider()
	pm := prompts.NewManager()

	entities := []extractor.Entity{
		{Type: graph.NodeTypeCompany, Value: "Stripe"},
		{Type: graph.NodeTypeProduct, Value: "Billing"},
		{Type: graph.NodeTypeIndustry, Value: "FinTech"},
	}

	inferred, err := InferRelationships(context.Background(), mock, pm, entities, nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Should infer: Stripe offers Billing, and Billing targets FinTech.
	if len(inferred.Relationships) != 2 {
		t.Fatalf("expected 2 inferred relationships, got %d", len(inferred.Relationships))
	}
}

func TestReasoning_Calibrator(t *testing.T) {
	entities := []extractor.Entity{
		{Type: graph.NodeTypeCompany, Value: "Stripe", Confidence: 90, Evidence: nil}, // penalty: 0 evidence
		{Type: graph.NodeTypeProduct, Value: "Billing", Confidence: 80, Evidence: []graph.Evidence{
			{PageURL: "1"}, {PageURL: "2"}, // boost: multi-page support
		}},
	}

	res := CalibrateConfidence(entities, nil)
	if res.Entities[0].Confidence != 45 {
		t.Errorf("expected penalty confidence 45, got %d", res.Entities[0].Confidence)
	}
	if res.Entities[1].Confidence != 90 {
		t.Errorf("expected boosted confidence 90, got %d", res.Entities[1].Confidence)
	}
}

func TestReasoning_Resolver(t *testing.T) {
	entities := []extractor.Entity{
		{
			Type:       graph.NodeTypeProduct,
			Value:      "Stripe Billing",
			Confidence: 80,
			Evidence:   []graph.Evidence{{PageURL: "1", Snippet: "a"}},
		},
		{
			Type:       graph.NodeTypeProduct,
			Value:      "stripe billing", // Duplicate with casing diff.
			Confidence: 95,
			Evidence:   []graph.Evidence{{PageURL: "2", Snippet: "b"}},
		},
	}

	rels := []extractor.RawRelationship{
		{
			SourceValue: "Stripe",
			SourceType:  graph.NodeTypeCompany,
			TargetValue: "stripe billing",
			TargetType:  graph.NodeTypeProduct,
			RelType:     graph.RelTypeOffers,
			Confidence:  90,
		},
	}

	resolved := ResolveEntities(entities, rels)
	if len(resolved.Entities) != 1 {
		t.Fatalf("expected 1 entity, got %d", len(resolved.Entities))
	}
	if resolved.Entities[0].Confidence != 95 {
		t.Errorf("expected merged confidence 95, got %d", resolved.Entities[0].Confidence)
	}
	if len(resolved.Entities[0].Evidence) != 2 {
		t.Errorf("expected 2 evidence records, got %d", len(resolved.Entities[0].Evidence))
	}
	// Relationship target casing should be resolved to the original casing of the matched entity: Stripe Billing.
	if resolved.Relationships[0].TargetValue != "Stripe Billing" {
		t.Errorf("expected casing resolution to 'Stripe Billing', got %q", resolved.Relationships[0].TargetValue)
	}
}

func TestReasoning_Reasoner(t *testing.T) {
	mock := llm.NewMockProvider()
	// Config mock response for cross-page reasoning.
	mock.Responses["cross-page"] = `{
		"inferred_relationships": [
			{
				"source_value": "Stripe",
				"source_type": "company",
				"target_value": "Billing",
				"target_type": "product",
				"rel_type": "OFFERS",
				"confidence": 95,
				"evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "confidence": 95}]
			}
		],
		"reclassifications": [
			{
				"entity_value": "Stripe Billing",
				"old_type": "integration",
				"new_type": "product",
				"confidence": 90,
				"reasoning": "Actually offered as a product by Stripe"
			}
		],
		"insights": [
			{
				"type": "product_strategy",
				"value": "Usage-based Developer First product",
				"confidence": 85,
				"supporting_entities": ["Stripe", "Billing"]
			}
		],
		"contradictions": []
	}`

	pm := prompts.NewManager()

	entities := []extractor.Entity{
		{Type: graph.NodeTypeCompany, Value: "Stripe"},
		{Type: graph.NodeTypeIntegration, Value: "Stripe Billing"}, // misclassified
	}

	pages := []loader.RankedPage{
		{
			Result: types.CrawlResult{
				URL:      "https://stripe.com",
				PageType: types.PageTypeHomepage,
				Markdown: "Stripe Billing handles your subscriptions.",
			},
		},
	}

	res, err := CrossPageReason(context.Background(), mock, pm, entities, nil, pages)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Stripe Billing should be reclassified to product.
	productFound := false
	for _, e := range res.Entities {
		if e.Value == "Stripe Billing" && e.Type == graph.NodeTypeProduct {
			productFound = true
		}
	}
	if !productFound {
		t.Error("expected Stripe Billing to be reclassified to product")
	}

	if len(res.Relationships) != 1 {
		t.Fatalf("expected 1 inferred relationship, got %d", len(res.Relationships))
	}
	if res.Insights[0].Type != "product_strategy" {
		t.Errorf("expected insight, got %v", res.Insights[0])
	}
}
