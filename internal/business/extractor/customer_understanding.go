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
			// Include solutions/use-case pages (classified as features/case_studies)
			// — product sites like alguna.com put ICP language on /solutions/* and /use-cases/*.
			targetTypes: []types.PageType{
				types.PageTypeCustomers,
				types.PageTypeCaseStudies,
				types.PageTypeHomepage,
				types.PageTypeAbout,
				types.PageTypeFeatures,   // /solutions/*, /product/*
				types.PageTypeEnterprise, // enterprise ICP pages
				types.PageTypePricing,    // often "built for SaaS / AI companies"
			},
			entityType:      graph.NodeTypeCustomer,
			skipIfNoTargets: false,
			// 800 was too tight — models returned thin/empty customer lists.
			maxPromptTokens: 1400,
			rules: loader.SectionSelector{
				IncludeHeadings: []string{
					"customer", "client", "persona", "who uses", "who it's for",
					"target", "audience", "role", "team", "industry", "solution",
					"use case", "built for", "for teams", "for companies",
				},
				PreferredKeywords: []string{
					"industry", "case study", "solutions", "saas", "fintech",
					"ai companies", "revenue", "billing", "enterprise", "startup",
				},
			},
		},
	}
}

func (e *CustomerUnderstandingExtractor) Name() string { return e.base.name }

func (e *CustomerUnderstandingExtractor) TargetPageTypes() []types.PageType { return e.base.targetTypes }

func (e *CustomerUnderstandingExtractor) SkipIfNoTargets() bool { return e.base.skipIfNoTargets }

func (e *CustomerUnderstandingExtractor) MaxPromptTokens() int { return e.base.maxPromptTokens }

func (e *CustomerUnderstandingExtractor) SelectionRules() loader.SectionSelector { return e.base.rules }

func (e *CustomerUnderstandingExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
