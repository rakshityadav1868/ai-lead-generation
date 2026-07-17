package providerbridge

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/apollo"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/github"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/harvest"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/news"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/website"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
)

// The provider layer is always the discovery path — there is no on/off switch.
// Which SOURCES participate is decided per-environment: API providers register
// when their keys are present; the browser provider registers only where a
// browser can run (the caller gates that on VERCEL/PROVIDER_DISABLE_BROWSER).

// BuildRegistryFromEnv wires whichever providers have credentials configured, in
// priority order: Apollo (breadth) first, then HarvestAPI (live LinkedIn +
// email). Order is priority — registration order is preserved by the registry.
// The legacy browser provider is added by the caller only when a runner is
// available (never on serverless).
func BuildRegistryFromEnv(log *slog.Logger) *provider.Registry {
	reg := provider.NewRegistry()

	// One shared TTL'd cache wraps every provider so an identical ICP within the
	// window costs $0. Disabled when TTL <= 0 (PROVIDER_CACHE_TTL_HOURS=0).
	cache := provider.NewDiskCache(cacheDir(), cacheTTL())
	wrap := func(p provider.Provider) provider.Provider { return provider.WithCache(p, cache) }

	if key := strings.TrimSpace(os.Getenv("APOLLO_API_KEY")); key != "" {
		reg.Register(wrap(apollo.New(key)))
	}
	if tok := strings.TrimSpace(os.Getenv("APIFY_TOKEN")); tok != "" {
		withEmail := strings.EqualFold(os.Getenv("HARVEST_EMAIL_SEARCH"), "true")
		reg.Register(wrap(harvest.New(tok,
			harvest.WithEmailSearch(withEmail),
			harvest.WithSearchActor(os.Getenv("APIFY_PROFILE_SEARCH_ACTOR")),
			harvest.WithScraperActor(os.Getenv("APIFY_PROFILE_SCRAPER_ACTOR")),
		)))
	}

	// Keyless HTTP providers (company website, news, GitHub). They cost nothing
	// to register — their capability slots are live now; only their Fetch bodies
	// are still stubs. Disable individually with PROVIDER_DISABLE_<NAME>=true.
	if !disabled("WEBSITE") {
		reg.Register(wrap(website.New()))
	}
	if !disabled("NEWS") {
		reg.Register(wrap(news.New()))
	}
	if !disabled("GITHUB") {
		reg.Register(wrap(github.New()))
	}
	return reg
}

// disabled reports whether PROVIDER_DISABLE_<NAME> is truthy.
func disabled(name string) bool {
	return strings.EqualFold(strings.TrimSpace(os.Getenv("PROVIDER_DISABLE_"+name)), "true")
}

// cacheDir returns the provider cache directory (default ".provider-cache").
func cacheDir() string {
	if d := strings.TrimSpace(os.Getenv("PROVIDER_CACHE_DIR")); d != "" {
		return d
	}
	return ".provider-cache"
}

// cacheTTL returns the cache freshness window (default 24h). Set
// PROVIDER_CACHE_TTL_HOURS=0 to disable caching entirely.
func cacheTTL() time.Duration {
	if v := strings.TrimSpace(os.Getenv("PROVIDER_CACHE_TTL_HOURS")); v != "" {
		if h, err := strconv.ParseFloat(v, 64); err == nil {
			return time.Duration(h * float64(time.Hour))
		}
	}
	return 24 * time.Hour
}

// ICPFromPlan maps a LeadSearchPlan into the provider layer's normalized ICP. It
// is the one place planner vocabulary is translated into provider-neutral
// filters, so adding a provider never touches the planner.
func ICPFromPlan(plan *planner.LeadSearchPlan) provider.ICP {
	icp := provider.ICP{
		Industries: plan.TargetIndustries,
		// Size at SEARCH time: market labels → provider employee bands
		// (SMB+Mid→≤500, Mid only→201-500, Enterprise→500+).
		CompanySizes: mapCompanySizesForProviders(plan.TargetCompanySizes),
		Locations:    plan.SearchRegions,
		MaxCompanies: plan.MaxCompanies,
		MaxPeople:    plan.MaxContacts,
	}
	for _, r := range plan.DecisionMakerRoles {
		if r.Title != "" {
			icp.Titles = append(icp.Titles, r.Title)
		}
		if r.Seniority != "" {
			icp.Seniorities = append(icp.Seniorities, r.Seniority)
		}
	}
	// Planner queries carry the free-text intent; feed them as keywords so
	// keyword-search providers benefit from the LLM's phrasing.
	seen := make(map[string]struct{})
	for _, q := range plan.SearchQueries {
		kw := strings.TrimSpace(q.Query)
		if kw == "" {
			continue
		}
		if _, ok := seen[kw]; ok {
			continue
		}
		seen[kw] = struct{}{}
		icp.Keywords = append(icp.Keywords, kw)
	}
	return icp
}

// mapCompanySizesForProviders turns ICP market labels (SMB / Mid / Enterprise)
// into provider employee-range filters used at people/company search time.
// Already-numeric ranges ("11-50", "201,500") are passed through.
func mapCompanySizesForProviders(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	var labels []campaign.CompanySize
	var passthrough []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		low := strings.ToLower(s)
		switch low {
		case "startup", "smb", "small", "small business",
			"mid market", "mid-market", "midmarket", "mid",
			"enterprise":
			labels = append(labels, campaign.CompanySize(s))
		default:
			// Normalize "201-500" → "201,500" for Apollo-style APIs.
			passthrough = append(passthrough, strings.ReplaceAll(s, "-", ","))
		}
	}
	if len(labels) > 0 {
		return campaign.DiscoverySizeRanges(labels)
	}
	return passthrough
}

// Run executes the full provider layer for a plan and returns a ready bridge.
// The caller then uses bridge.Batch(query) to feed the pipeline and
// bridge.People() as the pipeline's PeopleDiscoverer. reg lets the caller add a
// legacy provider before running; when nil it is built from env.
func Run(ctx context.Context, plan *planner.LeadSearchPlan, reg *provider.Registry, log *slog.Logger) (*Bridge, provider.RunMetrics) {
	if reg == nil {
		reg = BuildRegistryFromEnv(log)
	}
	// Generous per-provider timeout: API providers finish in seconds, but the
	// optional browser provider (non-serverless) needs real room to crawl.
	orch := provider.NewOrchestrator(reg, log).WithProviderTimeout(providerTimeout())
	res := orch.Discover(ctx, ICPFromPlan(plan))
	return NewBridge(res), res.Metrics
}

// providerTimeout is the per-provider ceiling (default 10m). Override with
// PROVIDER_TIMEOUT_SECONDS.
func providerTimeout() time.Duration {
	if v := strings.TrimSpace(os.Getenv("PROVIDER_TIMEOUT_SECONDS")); v != "" {
		if s, err := strconv.ParseFloat(v, 64); err == nil && s > 0 {
			return time.Duration(s * float64(time.Second))
		}
	}
	return 10 * time.Minute
}
