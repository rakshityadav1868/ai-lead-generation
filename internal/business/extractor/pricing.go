package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// PricingExtractor extracts pricing model, tiers, and price points from the pricing page.
type PricingExtractor struct {
	base baseExtractor
}

func NewPricingExtractor(provider llm.Provider, pm *prompts.Manager) *PricingExtractor {
	return &PricingExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "pricing",
			promptName:    "pricing",
			targetTypes: []types.PageType{
				types.PageTypePricing,
			},
			entityType:      graph.NodeTypePricing,
			skipIfNoTargets: true,
			maxPromptTokens: 500,
			rules: loader.SectionSelector{
				IncludeHeadings:   []string{"pricing", "plan", "tier", "cost", "price", "subscription"},
				PreferredKeywords: []string{"free trial", "contact sales"},
			},
		},
	}
}

func (e *PricingExtractor) Name() string { return e.base.name }

func (e *PricingExtractor) TargetPageTypes() []types.PageType { return e.base.targetTypes }

func (e *PricingExtractor) SkipIfNoTargets() bool { return e.base.skipIfNoTargets }

func (e *PricingExtractor) MaxPromptTokens() int { return e.base.maxPromptTokens }

func (e *PricingExtractor) SelectionRules() loader.SectionSelector { return e.base.rules }

func (e *PricingExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
