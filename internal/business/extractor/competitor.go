package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// CompetitorExtractor extracts competitors — carefully distinguished from
// integrations. Reads comparison pages, "vs" content, positioning language.
type CompetitorExtractor struct {
	base baseExtractor
}

func NewCompetitorExtractor(provider llm.Provider, pm *prompts.Manager) *CompetitorExtractor {
	return &CompetitorExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "competitor",
			promptName:    "competitor",
			targetTypes: []types.PageType{
				types.PageTypeHomepage,
				types.PageTypeFeatures,
				types.PageTypeBlog,
				types.PageTypeBlogPost,
			},
			entityType: graph.NodeTypeCompetitor,
		},
	}
}

func (e *CompetitorExtractor) Name() string { return e.base.name }

func (e *CompetitorExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
