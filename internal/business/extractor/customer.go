package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// CustomerExtractor extracts target customer segments, industries, and named
// customers from customer pages, case studies, and content with logos.
type CustomerExtractor struct {
	base baseExtractor
}

func NewCustomerExtractor(provider llm.Provider, pm *prompts.Manager) *CustomerExtractor {
	return &CustomerExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "customer",
			promptName:    "customer",
			targetTypes: []types.PageType{
				types.PageTypeCustomers,
				types.PageTypeCaseStudies,
				types.PageTypeHomepage,
				types.PageTypeAbout,
			},
			entityType: graph.NodeTypeCustomer,
		},
	}
}

func (e *CustomerExtractor) Name() string { return e.base.name }

func (e *CustomerExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
