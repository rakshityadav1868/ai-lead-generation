// Package website is a provider stub for company-website crawling: team/about
// pages for decision-makers and firmographic enrichment. It declares the
// capabilities it will serve so the orchestrator already routes to it; the
// Fetch body is the only thing left to implement (fetch pages via
// internal/research/gather, parse people/firmographics), which is why it lives
// behind the same interface as every paid provider.
package website

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// Provider crawls company websites. It needs no API key (HTTP only), so it is
// safe to register everywhere including serverless.
type Provider struct{}

// New builds the website provider.
func New() *Provider { return &Provider{} }

func (p *Provider) Name() string { return "website" }

// Capabilities: decision-makers from team pages + company enrichment.
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.FindDecisionMakers,
		provider.EnrichCompany,
	}
}

// Fetch is not yet implemented — it returns an empty result so registering the
// provider is harmless until the crawl+parse logic lands. TODO: fetch the
// company's team/about pages and parse people + firmographics.
func (p *Provider) Fetch(_ context.Context, _ provider.FetchRequest) (provider.FetchResult, error) {
	return provider.FetchResult{}, nil
}
