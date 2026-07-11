package providerbridge

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// LegacyProvider demotes the original chromedp/browser discovery engine to just
// another Provider behind the unified interface. It is no longer special — it is
// one source among many, and on serverless (Vercel) it simply isn't registered.
//
// To avoid an import cycle (discovery must not import providerbridge, and the
// engine's Stream signature is heavy), the legacy engine is injected as a plain
// runner callback that yields the internal CandidateCompany values it already
// produces. The caller in cmd/server, which owns both the engine and this
// bridge, wires the callback.
type LegacyProvider struct {
	// run executes the browser crawler for an ICP and returns the companies it
	// discovered in the internal model. Any error is surfaced to the orchestrator,
	// which treats a provider failure as best-effort (never fatal).
	run func(ctx context.Context, icp provider.ICP) ([]merge.CandidateCompany, error)
}

// NewLegacyProvider wraps a browser-crawler runner as a Provider.
func NewLegacyProvider(run func(ctx context.Context, icp provider.ICP) ([]merge.CandidateCompany, error)) *LegacyProvider {
	return &LegacyProvider{run: run}
}

func (l *LegacyProvider) Name() string { return "linkedin-browser" }

// Capabilities: the browser engine is a company-discovery source. (It could also
// declare LinkedInSignals; kept to SearchCompanies here since that is what the
// existing Stream produces.)
func (l *LegacyProvider) Capabilities() []provider.Capability {
	return []provider.Capability{provider.SearchCompanies}
}

// Fetch runs the injected crawler and normalizes its internal companies back
// into the canonical model, so the orchestrator merges browser-discovered
// companies with API-discovered ones seamlessly.
func (l *LegacyProvider) Fetch(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	if req.Capability != provider.SearchCompanies {
		return provider.FetchResult{}, provider.ErrUnsupported
	}
	if l.run == nil {
		return provider.FetchResult{}, nil
	}
	cos, err := l.run(ctx, req.ICP)
	if err != nil {
		return provider.FetchResult{}, err
	}
	out := make([]provider.Company, 0, len(cos))
	for _, c := range cos {
		out = append(out, fromCandidateCompany(c))
	}
	return provider.FetchResult{Companies: out}, nil
}

// fromCandidateCompany is the reverse map: internal → canonical, so the legacy
// engine's output can flow through the same merge/dedupe as every other source.
func fromCandidateCompany(c merge.CandidateCompany) provider.Company {
	return provider.Company{
		Domain:       firstNonEmpty(c.WebsiteDomain, provider.NormalizeDomain(c.Website)),
		LinkedInURL:  c.LinkedInURL,
		Name:         c.Name,
		Industry:     c.Industry,
		EmployeeSize: c.EmployeeCount,
		Headquarters: c.Headquarters,
		Location:     c.Location,
		Founded:      c.Founded,
		Description:  firstNonEmpty(c.Description, c.About),
		Website:      c.Website,
		Sources:      []string{"linkedin-browser"},
	}
}
