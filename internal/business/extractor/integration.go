package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// IntegrationExtractor extracts integration partners — products this company
// works WITH, NOT competes against. Reads integrations, docs, and API pages.
type IntegrationExtractor struct {
	base baseExtractor
}

func NewIntegrationExtractor(provider llm.Provider, pm *prompts.Manager) *IntegrationExtractor {
	return &IntegrationExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "integration",
			promptName:    "integration",
			targetTypes: []types.PageType{
				types.PageTypeIntegrations,
				types.PageTypeDocs,
				types.PageTypeAPIDocs,
				types.PageTypeHomepage,
			},
			entityType: graph.NodeTypeIntegration,
		},
	}
}

func (e *IntegrationExtractor) Name() string { return e.base.name }

func (e *IntegrationExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
