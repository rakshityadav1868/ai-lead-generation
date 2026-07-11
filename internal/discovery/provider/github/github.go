// Package github is a provider stub for GitHub-derived hiring/technology
// signals — org activity, job-adjacent repos, tech stack. It declares the
// capabilities it will serve so the orchestrator routes to it today; only the
// Fetch body remains to implement.
package github

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// Provider surfaces GitHub-derived signals. Uses the GitHub API (token optional
// for higher rate limits); HTTP only, safe on serverless.
type Provider struct{}

// New builds the github provider.
func New() *Provider { return &Provider{} }

func (p *Provider) Name() string { return "github" }

// Capabilities: hiring signals (activity/growth).
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.FindHiringSignals,
	}
}

// Fetch is not yet implemented. TODO: query the GitHub API for the ICP's
// companies and emit Signal{Kind: SignalHiring/SignalTechnology}.
func (p *Provider) Fetch(_ context.Context, _ provider.FetchRequest) (provider.FetchResult, error) {
	return provider.FetchResult{}, nil
}
