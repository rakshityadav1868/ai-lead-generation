package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// FeatureExtractor extracts feature capabilities of the company's products.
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
				types.PageTypeHomepage,
				types.PageTypeDocs,
			},
			entityType:      graph.NodeTypeFeature,
			skipIfNoTargets: false,
			maxPromptTokens: 800,
			rules: loader.SectionSelector{
				IncludeHeadings:   []string{"feature", "capability", "how it works", "what you get", "functionality", "built-in"},
				PreferredKeywords: []string{"feature", "capability", "integration", "workflow", "automation", "dashboard"},
			},
		},
	}
}

func (e *FeatureExtractor) Name() string { return e.base.name }

func (e *FeatureExtractor) TargetPageTypes() []types.PageType { return e.base.targetTypes }

func (e *FeatureExtractor) SkipIfNoTargets() bool { return e.base.skipIfNoTargets }

func (e *FeatureExtractor) MaxPromptTokens() int { return e.base.maxPromptTokens }

func (e *FeatureExtractor) SelectionRules() loader.SectionSelector { return e.base.rules }

func (e *FeatureExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
