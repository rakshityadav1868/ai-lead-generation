package builder

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/reasoning"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func TestBuilder_Build(t *testing.T) {
	b := NewBuilder()

	resolved := &reasoning.ReasoningResult{
		Entities: []extractor.Entity{
			{
				Type:       graph.NodeTypeCompany,
				Value:      "Stripe",
				Confidence: 95,
				Evidence:   []graph.Evidence{{PageURL: "https://stripe.com"}},
			},
			{
				Type:       graph.NodeTypeProduct,
				Value:      "Billing",
				Confidence: 90,
				Evidence:   []graph.Evidence{{PageURL: "https://stripe.com/billing"}},
			},
		},
		Relationships: []extractor.RawRelationship{
			{
				SourceValue: "Stripe",
				SourceType:  graph.NodeTypeCompany,
				TargetValue: "Billing",
				TargetType:  graph.NodeTypeProduct,
				RelType:     graph.RelTypeOffers,
				Confidence:  90,
				Evidence:    []graph.Evidence{{PageURL: "https://stripe.com"}},
			},
		},
	}

	meta := graph.GraphMetadata{
		RootURL:    "https://stripe.com",
		WebsiteURL: "https://stripe.com",
	}

	g, err := b.Build(resolved, meta)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if g.NodeCount() != 2 {
		t.Errorf("expected 2 nodes, got %d", g.NodeCount())
	}
	if g.RelationshipCount() != 1 {
		t.Errorf("expected 1 relationship, got %d", g.RelationshipCount())
	}

	// Validate the built graph.
	val := NewValidator()
	errs := val.Validate(g)

	// Since company is connected to product, there should be zero validation errors.
	for _, e := range errs {
		if e.Severity == "error" {
			t.Errorf("unexpected validation error: %s", e.Message)
		}
	}
}
