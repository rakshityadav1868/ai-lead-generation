package business

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	crawlertypes "github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func TestEngine_FullPipelineIntegration(t *testing.T) {
	mock := llm.NewMockProvider()

	// Configure mock responses for all 11 extractors.
	mock.Responses["identity"] = `{
		"entities": [{"type": "company", "value": "Stripe", "confidence": 95, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Stripe is...", "confidence": 95}]}],
		"relationships": []
	}`
	mock.Responses["product"] = `{
		"entities": [{"type": "product", "value": "Stripe Payments", "confidence": 90, "evidence": [{"page_url": "https://stripe.com/payments", "page_type": "features", "snippet": "Stripe Payments is...", "confidence": 90}]}],
		"relationships": [{"source_value": "Stripe", "source_type": "company", "target_value": "Stripe Payments", "target_type": "product", "rel_type": "OFFERS", "confidence": 90}]
	}`
	mock.Responses["feature"] = `{
		"entities": [{"type": "feature", "value": "Smart Routing", "confidence": 85}],
		"relationships": [{"source_value": "Stripe Payments", "source_type": "product", "target_value": "Smart Routing", "target_type": "feature", "rel_type": "CONTAINS", "confidence": 85}]
	}`
	mock.Responses["pricing"] = `{
		"entities": [{"type": "pricing", "value": "Usage-Based", "properties": {"model": "usage_based"}, "confidence": 90}],
		"relationships": []
	}`
	mock.Responses["business_model"] = `{
		"entities": [{"type": "business_model", "value": "SaaS", "properties": {"model_type": "saas"}, "confidence": 80}],
		"relationships": []
	}`
	mock.Responses["customer"] = `{
		"entities": [{"type": "customer", "value": "Ecommerce", "confidence": 85}],
		"relationships": []
	}`
	mock.Responses["persona"] = `{
		"entities": [{"type": "buyer_persona", "value": "CTO", "confidence": 75}],
		"relationships": []
	}`
	mock.Responses["usecase"] = `{
		"entities": [{"type": "use_case", "value": "Global Expansion", "confidence": 80}],
		"relationships": []
	}`
	mock.Responses["integration"] = `{
		"entities": [{"type": "integration", "value": "Shopify", "confidence": 90}],
		"relationships": []
	}`
	mock.Responses["competitor"] = `{
		"entities": [{"type": "competitor", "value": "Adyen", "confidence": 85}],
		"relationships": []
	}`
	mock.Responses["technology"] = `{
		"entities": [{"type": "technology", "value": "Go", "confidence": 80}],
		"relationships": []
	}`

	// Configure mock response for cross-page reasoner.
	mock.Responses["reasoner"] = `{
		"inferred_relationships": [
			{
				"source_value": "Stripe Payments",
				"source_type": "product",
				"target_value": "Shopify",
				"target_type": "integration",
				"rel_type": "INTEGRATES_WITH",
				"confidence": 90
			}
		],
		"reclassifications": [],
		"insights": [],
		"contradictions": []
	}`

	cfg := DefaultConfig(mock)
	engine := NewEngine(cfg)

	session := &crawlertypes.CrawlSession{
		StartURL: "https://stripe.com",
		Profile:  "business_understanding",
		Results: []crawlertypes.CrawlResult{
			{
				URL:        "https://stripe.com",
				PageType:   crawlertypes.PageTypeHomepage,
				StatusCode: 200,
				Markdown:   "Stripe provides payment infrastructure.",
				QualityMetrics: crawlertypes.ContentQualityMetrics{
					WordCount:    100,
					HeadingCount: 1,
				},
				ImportanceScore: crawlertypes.ImportanceScore{Score: 90},
			},
			{
				URL:        "https://stripe.com/payments",
				PageType:   crawlertypes.PageTypeFeatures,
				StatusCode: 200,
				Markdown:   "Stripe Payments processes global payments.",
				QualityMetrics: crawlertypes.ContentQualityMetrics{
					WordCount:    100,
					HeadingCount: 1,
				},
				ImportanceScore: crawlertypes.ImportanceScore{Score: 90},
			},
		},
	}

	result, err := engine.Analyze(context.Background(), session)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	g := result.Graph

	// Verify Company node.
	compID := graph.GenerateNodeID(graph.NodeTypeCompany, "Stripe")
	company := g.GetNode(compID)
	if company == nil {
		t.Fatal("expected company Stripe to exist in graph")
	}
	if company.Value != "Stripe" {
		t.Errorf("expected value Stripe, got %s", company.Value)
	}

	// Verify Product node.
	prodID := graph.GenerateNodeID(graph.NodeTypeProduct, "Stripe Payments")
	product := g.GetNode(prodID)
	if product == nil {
		t.Fatal("expected product Stripe Payments to exist in graph")
	}

	// Verify relationship.
	offersRelID := graph.GenerateRelationshipID(compID, prodID, graph.RelTypeOffers)
	hasOffers := false
	for _, r := range g.Relationships {
		if r.ID == offersRelID {
			hasOffers = true
			break
		}
	}
	if !hasOffers {
		t.Error("expected Stripe OFFERS Stripe Payments relationship to exist in graph")
	}

	// Verify metrics.
	if result.Metrics.PagesLoaded != 2 {
		t.Errorf("expected 2 pages loaded, got %d", result.Metrics.PagesLoaded)
	}
	if result.Metrics.EntitiesExtracted == 0 {
		t.Error("expected extracted entities count to be greater than 0")
	}
}

func TestEngine_ExtractorRecoveryMode(t *testing.T) {
	mock := llm.NewMockProvider()

	// Only provide identity extractor response; pricing extractor will fail/return bad JSON.
	mock.Responses["identity"] = `{
		"entities": [{"type": "company", "value": "Stripe", "confidence": 95}],
		"relationships": []
	}`
	mock.DefaultResponse = "INVALID JSON OUTPUT"

	cfg := DefaultConfig(mock)
	engine := NewEngine(cfg)

	session := &crawlertypes.CrawlSession{
		StartURL: "https://stripe.com",
		Profile:  "business_understanding",
		Results: []crawlertypes.CrawlResult{
			{
				URL:        "https://stripe.com",
				PageType:   crawlertypes.PageTypeHomepage,
				StatusCode: 200,
				Markdown:   "Stripe page",
				ImportanceScore: crawlertypes.ImportanceScore{Score: 90},
			},
		},
	}

	result, err := engine.Analyze(context.Background(), session)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Engine should generate the graph successfully (Recovery Mode).
	if result.Graph == nil {
		t.Fatal("expected graph to be built even with extractor failures")
	}

	compID := graph.GenerateNodeID(graph.NodeTypeCompany, "Stripe")
	if result.Graph.GetNode(compID) == nil {
		t.Error("expected Stripe node to be preserved")
	}

	// Pricing extractor error should be recorded in failures metrics.
	pricingFail, failed := result.Metrics.ExtractorFailures["pricing"]
	if !failed {
		t.Error("expected pricing extractor failure to be registered in metrics")
	}
	if pricingFail == "" {
		t.Error("expected failure error message to be recorded")
	}
}
