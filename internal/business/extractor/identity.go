package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// IdentityExtractor extracts company identity: name, description, tagline,
// founding year, location. Reads homepage, about page, schema.org data.
type IdentityExtractor struct {
	base baseExtractor
}

// NewIdentityExtractor creates an IdentityExtractor.
func NewIdentityExtractor(provider llm.Provider, pm *prompts.Manager) *IdentityExtractor {
	return &IdentityExtractor{
		base: baseExtractor{
			provider:      provider,
			promptManager: pm,
			name:          "identity",
			promptName:    "identity",
			targetTypes: []types.PageType{
				types.PageTypeHomepage,
				types.PageTypeAbout,
			},
			entityType: graph.NodeTypeCompany,
		},
	}
}

func (e *IdentityExtractor) Name() string { return e.base.name }

func (e *IdentityExtractor) Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	return e.base.run(ctx, pages)
}
