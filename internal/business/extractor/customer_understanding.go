package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// CustomerUnderstandingExtractor extracts target customers and buyer personas.
type CustomerUnderstandingExtractor struct {
	base baseExtractor
}

func NewCustomerUnderstandingExtractor(provider llm.Provider, pm *prompts.Manager) *CustomerUnderstandingExtractor {
	return &CustomerUnderstandingExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "customer_understanding",
			promptName:    "customer_understanding",
			targetTypes: []types.PageType{
				types.PageTypeCustomers,
				types.PageTypeCaseStudies,
				types.PageTypeHomepage,
				types.PageTypeAbout,
			},
			entityType:      graph.NodeTypeCustomer,
			skipIfNoTargets: false,
			maxPromptTokens: 800,
			rules: loader.SectionSelector{
				IncludeHeadings:   []string{"customer", "client", "persona", "who uses", "target", "audience", "role", "team"},
				PreferredKeywords: []string{"industry", "case study", "solutions"},
			},
		},
	}
}

func (e *CustomerUnderstandingExtractor) Name() string { return e.base.name }

func (e *CustomerUnderstandingExtractor) TargetPageTypes() []types.PageType {
	return e.base.targetTypes
}

func (e *CustomerUnderstandingExtractor) SkipIfNoTargets() bool { return e.base.skipIfNoTargets }

func (e *CustomerUnderstandingExtractor) MaxPromptTokens() int { return e.base.maxPromptTokens }

func (e *CustomerUnderstandingExtractor) SelectionRules() loader.SectionSelector { return e.base.rules }

func (e *CustomerUnderstandingExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
