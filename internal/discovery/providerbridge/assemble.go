package providerbridge

import (
	"context"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/apollo"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/coresignal"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/github"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/harvest"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/hiring"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/linkedinposts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/news"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/website"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
)

// The provider layer is the entire discovery path — every source is an API
// provider (no LinkedIn browser crawler). Which SOURCES participate is decided by
// which credentials are present; a provider with no key is simply never
// registered.

// BuildRegistryFromEnv wires whichever providers have credentials configured, in
// priority order: Apollo (breadth), Coresignal (funding/job-change + enrichment),
// then the Apify family (HarvestAPI people/email, hiring, post engagement). Order
// is priority — registration order is preserved by the registry.
func BuildRegistryFromEnv(log *slog.Logger) *provider.Registry {
	reg := provider.NewRegistry()

	// One shared TTL'd cache wraps every provider so an identical ICP within the
	// window costs $0. Disabled when TTL <= 0 (PROVIDER_CACHE_TTL_HOURS=0).
	cache := provider.NewDiskCache(cacheDir(), cacheTTL())
	wrap := func(p provider.Provider) provider.Provider { return provider.WithCache(p, cache) }

	if key := strings.TrimSpace(os.Getenv("APOLLO_API_KEY")); key != "" {
		reg.Register(wrap(apollo.New(key)))
	}

	// Coresignal — API-native intent source (funded companies + job-change people)
	// and last-mile email/phone enrichment. Runs its own data infra: no LinkedIn
	// cookie, zero ban risk. Registers only when its key is present.
	if key := strings.TrimSpace(os.Getenv("CORESIGNAL_API_KEY")); key != "" {
		reg.Register(wrap(coresignal.New(key,
			coresignal.WithEmployeeDataset(os.Getenv("CORESIGNAL_EMPLOYEE_DATASET")),
			coresignal.WithCompanyDataset(os.Getenv("CORESIGNAL_COMPANY_DATASET")),
		)))
	}
	if tok := strings.TrimSpace(os.Getenv("APIFY_TOKEN")); tok != "" {
		withEmail := strings.EqualFold(os.Getenv("HARVEST_EMAIL_SEARCH"), "true")
		reg.Register(wrap(harvest.New(tok,
			harvest.WithEmailSearch(withEmail),
			harvest.WithSearchActor(os.Getenv("APIFY_PROFILE_SEARCH_ACTOR")),
			harvest.WithScraperActor(os.Getenv("APIFY_PROFILE_SCRAPER_ACTOR")),
		)))
		// Hiring-intent source: companies hiring salespeople right now → SignalHiring.
		// Additive to the ICP people search; disable with PROVIDER_DISABLE_HIRING=true.
		if !disabled("HIRING") {
			reg.Register(wrap(hiring.New(tok,
				hiring.WithActor(os.Getenv("APIFY_JOBS_ACTOR")),
				hiring.WithRoles(os.Getenv("HIRING_JOB_TITLES")),
			)))
		}
		// LinkedIn post-engagement source → SignalPost: competitor post engagers
		// (ICP.CompetitorURLs) + public pain-post authors (ICP.Keywords). The two
		// intent signals no static database can serve. Disable with
		// PROVIDER_DISABLE_POSTS=true.
		if !disabled("POSTS") {
			reg.Register(wrap(linkedinposts.New(tok,
				linkedinposts.WithCompanyPostsActor(os.Getenv("APIFY_COMPANY_POSTS_ACTOR")),
				linkedinposts.WithPostSearchActor(os.Getenv("APIFY_POST_SEARCH_ACTOR")),
			)))
		}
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
		Industries:   plan.TargetIndustries,
		CompanySizes: plan.TargetCompanySizes,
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
	// Competitor LinkedIn pages seed the competitor-engagement signal.
	icp.CompetitorURLs = append(icp.CompetitorURLs, plan.CompetitorURLs...)

	// Keywords carry the pain-point phrases (public-pain-post signal). The planner's
	// own query phrasings are also folded in so keyword-search providers benefit
	// from the LLM's wording. Deduped.
	seen := make(map[string]struct{})
	addKeyword := func(kw string) {
		kw = strings.TrimSpace(kw)
		if kw == "" {
			return
		}
		if _, ok := seen[kw]; ok {
			return
		}
		seen[kw] = struct{}{}
		icp.Keywords = append(icp.Keywords, kw)
	}
	for _, kw := range plan.PainKeywords {
		addKeyword(kw)
	}
	for _, q := range plan.SearchQueries {
		addKeyword(q.Query)
	}
	return icp
}

// Run executes the full provider layer for a plan and returns a ready bridge.
// The caller then uses bridge.Batch(query) to feed the pipeline and
// bridge.People() as the pipeline's PeopleDiscoverer. reg is built from env when
// nil; callers may pass a pre-built registry (e.g. tests).
func Run(ctx context.Context, plan *planner.LeadSearchPlan, reg *provider.Registry, log *slog.Logger) (*Bridge, provider.RunMetrics) {
	if reg == nil {
		reg = BuildRegistryFromEnv(log)
	}
	// Generous per-provider timeout: most API providers finish in seconds, but the
	// Apify post/hiring actors run a live scrape on the vendor's side and can take
	// a minute or two.
	orch := provider.NewOrchestrator(reg, log).
		WithProviderTimeout(providerTimeout()).
		WithMaxEmployees(maxCompanyEmployees())
	res := orch.Discover(ctx, ICPFromPlan(plan))
	return NewBridge(res), res.Metrics
}

// maxCompanyEmployees is the headcount ceiling above which companies are dropped
// as too big to buy (default 1000). Override with MAX_COMPANY_EMPLOYEES; set 0 to
// disable the filter entirely.
func maxCompanyEmployees() int {
	if v := strings.TrimSpace(os.Getenv("MAX_COMPANY_EMPLOYEES")); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 0 {
			return n
		}
	}
	return 1000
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
