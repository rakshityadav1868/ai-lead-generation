// Package news is a provider stub for company news signals — funding rounds and
// other buying/intent events pulled from news sources. It declares the
// capabilities it will serve so the orchestrator routes to it today; only the
// Fetch body remains to implement.
package news

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// Provider surfaces news-derived signals (funding, expansion). HTTP only.
type Provider struct{}

// New builds the news provider.
func New() *Provider { return &Provider{} }

func (p *Provider) Name() string { return "news" }

// Capabilities: funding events + general news signals.
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.FindFunding,
	}
}

// Fetch is not yet implemented. TODO: query a news API for the ICP's companies
// and emit Signal{Kind: SignalFunding/SignalNews}.
func (p *Provider) Fetch(_ context.Context, _ provider.FetchRequest) (provider.FetchResult, error) {
	return provider.FetchResult{}, nil
}
