package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// TechnologyExtractor extracts technologies the product uses or supports
// from documentation, API docs, and integration pages.
type TechnologyExtractor struct {
	base baseExtractor
}

func NewTechnologyExtractor(provider llm.Provider, pm *prompts.Manager) *TechnologyExtractor {
	return &TechnologyExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "technology",
			promptName:    "technology",
			targetTypes: []types.PageType{
				types.PageTypeDocs,
				types.PageTypeAPIDocs,
				types.PageTypeIntegrations,
				types.PageTypeHomepage,
			},
			entityType: graph.NodeTypeTechnology,
		},
	}
}

func (e *TechnologyExtractor) Name() string { return e.base.name }

func (e *TechnologyExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
