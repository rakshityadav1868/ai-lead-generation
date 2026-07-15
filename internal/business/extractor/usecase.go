package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// UseCaseExtractor extracts business use cases from the company website.
type UseCaseExtractor struct {
	base baseExtractor
}

func NewUseCaseExtractor(provider llm.Provider, pm *prompts.Manager) *UseCaseExtractor {
	return &UseCaseExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "use_case",
			promptName:    "use_case",
			targetTypes: []types.PageType{
				types.PageTypeHomepage,
				types.PageTypeCaseStudies,
				types.PageTypeFeatures,
				types.PageTypeAbout,
			},
			entityType:      graph.NodeTypeUseCase,
			skipIfNoTargets: false,
			maxPromptTokens: 800,
			rules: loader.SectionSelector{
				IncludeHeadings:   []string{"use case", "scenario", "how", "why", "benefit", "solution", "example", "case study"},
				PreferredKeywords: []string{"use case", "workflow", "scenario", "benefit", "outcome", "result", "example"},
			},
		},
	}
}

func (e *UseCaseExtractor) Name() string { return e.base.name }

func (e *UseCaseExtractor) TargetPageTypes() []types.PageType { return e.base.targetTypes }

func (e *UseCaseExtractor) SkipIfNoTargets() bool { return e.base.skipIfNoTargets }

func (e *UseCaseExtractor) MaxPromptTokens() int { return e.base.maxPromptTokens }

func (e *UseCaseExtractor) SelectionRules() loader.SectionSelector { return e.base.rules }

func (e *UseCaseExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
