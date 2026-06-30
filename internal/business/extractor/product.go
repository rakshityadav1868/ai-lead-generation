package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// ProductExtractor extracts products and services from homepage, features,
// and documentation pages.
type ProductExtractor struct {
	base baseExtractor
}

func NewProductExtractor(provider llm.Provider, pm *prompts.Manager) *ProductExtractor {
	return &ProductExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "product",
			promptName:    "product",
			targetTypes: []types.PageType{
				types.PageTypeHomepage,
				types.PageTypeFeatures,
				types.PageTypeDocs,
				types.PageTypeEnterprise,
			},
			entityType: graph.NodeTypeProduct,
		},
	}
}

func (e *ProductExtractor) Name() string { return e.base.name }

func (e *ProductExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
