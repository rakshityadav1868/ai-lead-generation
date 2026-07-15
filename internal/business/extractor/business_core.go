package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// BusinessCoreExtractor extracts company identity and business model.
type BusinessCoreExtractor struct {
	base baseExtractor
}

func NewBusinessCoreExtractor(provider llm.Provider, pm *prompts.Manager) *BusinessCoreExtractor {
	return &BusinessCoreExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "business_core",
			promptName:    "business_core",
			targetTypes: []types.PageType{
				types.PageTypeHomepage,
				types.PageTypeAbout,
				types.PageTypeDocs,
			},
			entityType:      graph.NodeTypeCompany,
			skipIfNoTargets: false,
			maxPromptTokens: 1000,
			rules: loader.SectionSelector{
				IncludeHeadings:   []string{"about", "mission", "vision", "overview", "company", "who we are", "what we do"},
				PreferredKeywords: []string{"business", "saas", "model", "infrastructure", "platform", "identity"},
			},
		},
	}
}

func (e *BusinessCoreExtractor) Name() string { return e.base.name }

func (e *BusinessCoreExtractor) TargetPageTypes() []types.PageType { return e.base.targetTypes }

func (e *BusinessCoreExtractor) SkipIfNoTargets() bool { return e.base.skipIfNoTargets }

func (e *BusinessCoreExtractor) MaxPromptTokens() int { return e.base.maxPromptTokens }

func (e *BusinessCoreExtractor) SelectionRules() loader.SectionSelector { return e.base.rules }

func (e *BusinessCoreExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
