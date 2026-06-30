package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// PersonaExtractor extracts buyer personas — roles and people who buy or use
// the product. Infers from features, pricing, and use case descriptions.
type PersonaExtractor struct {
	base baseExtractor
}

func NewPersonaExtractor(provider llm.Provider, pm *prompts.Manager) *PersonaExtractor {
	return &PersonaExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "persona",
			promptName:    "persona",
			targetTypes: []types.PageType{
				types.PageTypeHomepage,
				types.PageTypeFeatures,
				types.PageTypePricing,
				types.PageTypeCaseStudies,
				types.PageTypeEnterprise,
			},
			entityType: graph.NodeTypeBuyerPersona,
		},
	}
}

func (e *PersonaExtractor) Name() string { return e.base.name }

func (e *PersonaExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
