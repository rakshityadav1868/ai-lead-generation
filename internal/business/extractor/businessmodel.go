package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// BusinessModelExtractor infers business model type and revenue model from
// pricing, features, and about pages.
type BusinessModelExtractor struct {
	base baseExtractor
}

func NewBusinessModelExtractor(provider llm.Provider, pm *prompts.Manager) *BusinessModelExtractor {
	return &BusinessModelExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "business_model",
			promptName:    "business_model",
			targetTypes: []types.PageType{
				types.PageTypePricing,
				types.PageTypeFeatures,
				types.PageTypeAbout,
				types.PageTypeHomepage,
			},
			entityType: graph.NodeTypeBusinessModel,
		},
	}
}

func (e *BusinessModelExtractor) Name() string { return e.base.name }

func (e *BusinessModelExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
