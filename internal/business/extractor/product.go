package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// ProductExtractor extracts products or services the company sells.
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
				types.PageTypePricing,
			},
			entityType:      graph.NodeTypeProduct,
			skipIfNoTargets: false,
			maxPromptTokens: 800,
			rules: loader.SectionSelector{
				IncludeHeadings:   []string{"product", "solution", "platform", "service", "offering", "what we do"},
				PreferredKeywords: []string{"product", "service", "platform", "solution", "tool", "suite"},
			},
		},
	}
}

func (e *ProductExtractor) Name() string { return e.base.name }

func (e *ProductExtractor) TargetPageTypes() []types.PageType { return e.base.targetTypes }

func (e *ProductExtractor) SkipIfNoTargets() bool { return e.base.skipIfNoTargets }

func (e *ProductExtractor) MaxPromptTokens() int { return e.base.maxPromptTokens }

func (e *ProductExtractor) SelectionRules() loader.SectionSelector { return e.base.rules }

func (e *ProductExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
