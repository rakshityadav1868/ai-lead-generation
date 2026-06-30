package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// FeatureExtractor extracts product features from features pages, pricing
// tiers, and documentation.
type FeatureExtractor struct {
	base baseExtractor
}

func NewFeatureExtractor(provider llm.Provider, pm *prompts.Manager) *FeatureExtractor {
	return &FeatureExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "feature",
			promptName:    "feature",
			targetTypes: []types.PageType{
				types.PageTypeFeatures,
				types.PageTypePricing,
				types.PageTypeDocs,
				types.PageTypeEnterprise,
			},
			entityType: graph.NodeTypeFeature,
		},
	}
}

func (e *FeatureExtractor) Name() string { return e.base.name }

func (e *FeatureExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
