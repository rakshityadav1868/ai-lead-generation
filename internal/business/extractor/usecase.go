package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// UseCaseExtractor extracts use cases, workflows, and problems solved from
// features, case studies, and documentation pages.
type UseCaseExtractor struct {
	base baseExtractor
}

func NewUseCaseExtractor(provider llm.Provider, pm *prompts.Manager) *UseCaseExtractor {
	return &UseCaseExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "usecase",
			promptName:    "usecase",
			targetTypes: []types.PageType{
				types.PageTypeFeatures,
				types.PageTypeCaseStudies,
				types.PageTypeDocs,
				types.PageTypeHomepage,
			},
			entityType: graph.NodeTypeUseCase,
		},
	}
}

func (e *UseCaseExtractor) Name() string { return e.base.name }

func (e *UseCaseExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
