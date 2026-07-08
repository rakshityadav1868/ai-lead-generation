package extractor

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func TestExtractor_BusinessCore(t *testing.T) {
	mock := llm.NewMockProvider()
	mock.Responses["Extract company identity and business model"] = `{
		"entities": [
			{
				"type": "company",
				"value": "Stripe",
				"properties": {
					"description": "Financial infrastructure for the internet."
				},
				"confidence": 99,
				"evidence": [
					{
						"page_url": "https://stripe.com",
						"page_type": "homepage",
						"snippet": "Stripe is a financial infrastructure platform",
						"confidence": 99
					}
				]
			}
		],
		"relationships": []
	}`

	pm := prompts.NewManager()
	ext := NewBusinessCoreExtractor(mock, pm)

	pages := []loader.RankedPage{
		{
			Result: types.CrawlResult{
				URL:      "https://stripe.com",
				PageType: types.PageTypeHomepage,
				Markdown: "Stripe is a financial infrastructure platform",
			},
			EstimatedTokens: 10,
		},
	}

	res, err := ext.Extract(context.Background(), pages)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(res.Entities) != 1 {
		t.Fatalf("expected 1 entity, got %d", len(res.Entities))
	}
	ent := res.Entities[0]
	if ent.Value != "Stripe" {
		t.Errorf("expected Stripe, got %s", ent.Value)
	}
	if ent.Type != graph.NodeTypeCompany {
		t.Errorf("expected company, got %s", ent.Type)
	}
}

func TestExtractor_Validator(t *testing.T) {
	rawRes := &ExtractionResult{
		Entities: []Entity{
			{
				Type:       graph.NodeTypeCompany,
				Value:      "Stripe",
				Confidence: 95,
			},
			{
				Type:       graph.NodeTypeCompany,
				Value:      "Stripe", // Duplicate.
				Confidence: 80,
			},
			{
				Type:       graph.NodeType("invalid"), // Invalid type.
				Value:      "BadNode",
				Confidence: 50,
			},
			{
				Type:       graph.NodeTypeProduct,
				Value:      "", // Empty value.
				Confidence: 50,
			},
		},
		Relationships: []RawRelationship{
			{
				SourceValue: "Stripe",
				SourceType:  graph.NodeTypeCompany,
				TargetValue: "Stripe Billing",
				TargetType:  graph.NodeTypeProduct,
				RelType:     graph.RelTypeOffers,
				Confidence:  90,
			},
			{
				SourceValue: "Stripe",
				SourceType:  graph.NodeTypeCompany,
				TargetValue: "Stripe Billing",
				TargetType:  graph.NodeTypeProduct,
				RelType:     graph.RelationType("INVALID_REL"), // Invalid relationship type.
				Confidence:  90,
			},
		},
	}

	cleaned, errs := ValidateResult(rawRes)
	if len(errs) != 4 {
		t.Errorf("expected 4 validation errors, got %d", len(errs))
	}

	if len(cleaned.Entities) != 1 {
		t.Errorf("expected 1 valid entity left, got %d", len(cleaned.Entities))
	}
	if len(cleaned.Relationships) != 1 {
		t.Errorf("expected 1 valid relationship left, got %d", len(cleaned.Relationships))
	}
}
