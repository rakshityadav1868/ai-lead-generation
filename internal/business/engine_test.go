package business

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	crawlertypes "github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

func TestEngine_FullPipelineIntegration(t *testing.T) {
	mock := llm.NewMockProvider()

	// Configure mock responses for split extractors using prompt-specific substrings.
	mock.Responses["Extract company identity and business model"] = `{
		"entities": [
			{"type": "company", "value": "Stripe", "confidence": 95, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Stripe is...", "confidence": 95}]},
			{"type": "business_model", "value": "SaaS", "properties": {"model_type": "saas"}, "confidence": 80}
		],
		"relationships": [
			{"source_value": "Stripe", "source_type": "company", "target_value": "SaaS", "target_type": "business_model", "rel_type": "USES", "confidence": 75}
		]
	}`
	mock.Responses["Extract products or services"] = `{
		"entities": [
			{"type": "product", "value": "Stripe Payments", "confidence": 90, "evidence": [{"page_url": "https://stripe.com/payments", "page_type": "features", "snippet": "Stripe Payments is...", "confidence": 90}]}
		],
		"relationships": []
	}`
	mock.Responses["Extract feature capabilities"] = `{
		"entities": [
			{"type": "feature", "value": "Smart Routing", "confidence": 85}
		],
		"relationships": []
	}`
	mock.Responses["Extract business use cases"] = `{
		"entities": [
			{"type": "use_case", "value": "Global Expansion", "confidence": 80}
		],
		"relationships": []
	}`
	mock.Responses["Extract target customer segments"] = `{
		"entities": [
			{"type": "customer", "value": "Ecommerce", "confidence": 85},
			{"type": "buyer_persona", "value": "CTO", "confidence": 75}
		],
		"relationships": [
			{"source_value": "Ecommerce", "source_type": "customer", "target_value": "CTO", "target_type": "buyer_persona", "rel_type": "HAS_BUYER", "confidence": 65}
		]
	}`
	mock.Responses["Extract pricing model and tier"] = `{
		"entities": [
			{"type": "pricing", "value": "Usage-Based", "properties": {"model": "usage_based"}, "confidence": 90}
		],
		"relationships": []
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

	profile, err := engine.Analyze(context.Background(), session)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Verify company identity.
	if profile.Name != "Stripe" {
		t.Errorf("expected company name Stripe, got %q", profile.Name)
	}

	// Verify the product surfaced into the profile.
	foundProduct := false
	for _, p := range profile.Products {
		if p.Name == "Stripe Payments" {
			foundProduct = true
			break
		}
	}
	if !foundProduct {
		t.Error("expected product Stripe Payments in profile")
	}

	// Verify features surfaced into the profile.
	if len(profile.Features) == 0 {
		t.Error("expected at least one feature in profile")
	}

	// The profile must never leak internal graph structures - it is the only
	// output the engine returns.
	if profile.WebsiteURL != "https://stripe.com" {
		t.Errorf("expected website URL to be set, got %q", profile.WebsiteURL)
	}
}

func TestEngine_ExtractorRecoveryMode(t *testing.T) {
	mock := llm.NewMockProvider()

	// Only provide business core response; others will fail/return bad JSON.
	mock.Responses["Extract company identity and business model"] = `{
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
				URL:             "https://stripe.com",
				PageType:        crawlertypes.PageTypeHomepage,
				StatusCode:      200,
				Markdown:        "Stripe page",
				ImportanceScore: crawlertypes.ImportanceScore{Score: 90},
			},
		},
	}

	profile, err := engine.Analyze(context.Background(), session)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Engine should still produce a profile (Recovery Mode) even though every
	// extractor except identity returned invalid JSON.
	if profile == nil {
		t.Fatal("expected profile to be built even with extractor failures")
	}
	if profile.Name != "Stripe" {
		t.Errorf("expected Stripe identity to be preserved, got %q", profile.Name)
	}
}
