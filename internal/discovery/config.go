package discovery

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/pool"
)

type Config struct {
	LLMProvider               llm.Provider
	MaxCompanies              int
	ResultsPerQuery           int
	ModelName                 string
	CacheFilePath             string
	CacheTTL                  time.Duration
	Search                    types.SearchConfig
	DebugBrowser              bool
	MaxTotalCompanyQueries    int
	MaxTotalPostQueries       int
	MinConfidenceThreshold    int
	MaxDiversityConcentration float64
	WorkerCount               int

	// Browser parallelism / autoscaling. The engine drives one browser that
	// spawns many isolated tabs; these bounds control how many tabs the
	// search-and-collect stage autoscales across its four roles (company/post
	// search + company/post collection). See internal/discovery/pool.
	MinBrowserTabs        int     // floor on total concurrent tabs when there is work
	MaxBrowserTabs        int     // ceiling the pool autoscales toward under load
	MaxConcurrentRequests int     // hard cap on total tabs (rate-limit guard)
	SearchTabShare        float64 // fraction of tabs for search; rest for collection
	TabsPerQuery          float64 // desired tabs ≈ TabsPerQuery × pending queries
	URLQueueSize          int     // buffered capacity of the collection URL queues

	// Adaptive Discovery Configuration
	AdaptiveDiscoveryEnabled bool
	MaxAdaptiveIterations    int
	MinimumNewCompanies      int
	MaximumQueries           int
	MaximumPages             int
	MaximumRuntime           time.Duration

	// Better Search Coverage Engine Configuration
	MaximumDuplicateRate    float64
	MaximumEmptyPages       int
	MinimumCompaniesPerPage float64
	MaximumPagesPerQuery    int
	MinimumPagesPerQuery    int
	SearchBudgetStrategy    string

	// Incremental Discovery Configuration
	IncrementalDiscoveryEnabled bool
	CompanyStaleAfter           time.Duration
	FingerprintStrategy         string
	UpdateConfidenceThreshold   int
	PersistDiscoveryState       bool
	OutputGraphPath             string
	MaxMentionSearches          int
}

func DefaultConfig(provider llm.Provider) Config {
	return Config{
		LLMProvider: provider,
		// Discovery is recall-first: collect broadly, let Research reject. The
		// target is 300–2,000 candidates before filtering, so the default
		// company ceiling is high — Research is responsible for precision.
		MaxCompanies:    2000,
		ResultsPerQuery: 5,
		ModelName:       "gemini-2.5-flash",
		CacheFilePath:   ".discovery_cache.json",
		CacheTTL:        24 * time.Hour,
		Search: types.SearchConfig{
			MaxPages:       5,
			MinDelay:       2,
			MaxDelay:       5,
			RetryCount:     3,
			ScrollCount:    3,
			ResultsPerPage: 10,
		},
		MaxTotalCompanyQueries:    60,
		MaxTotalPostQueries:       60,
		MinConfidenceThreshold:    70,
		MaxDiversityConcentration: 0.35,
		WorkerCount:               10,

		// Browser parallelism / autoscaling defaults. A meaningful step up from
		// the legacy fixed ~10-tab split, biased toward collection throughput.
		// Operators can push MaxBrowserTabs / MaxConcurrentRequests toward
		// 64–100 for aggressive recall (at higher detection risk).
		MinBrowserTabs:        6,
		MaxBrowserTabs:        24,
		MaxConcurrentRequests: 100,
		SearchTabShare:        0.4,
		TabsPerQuery:          0.5,
		URLQueueSize:          5000,

		// Adaptive defaults
		AdaptiveDiscoveryEnabled: true,
		MaxAdaptiveIterations:    4,
		MinimumNewCompanies:      15,
		MaximumQueries:           250,
		// MaximumPages is the GLOBAL page budget across every query in a pass —
		// the single biggest lever on recall. At ~10 results/page this supports
		// discovery of many hundreds of candidates before Research filtering.
		MaximumPages:   600,
		MaximumRuntime: 20 * time.Minute,

		// Better Search Coverage Engine defaults
		MaximumDuplicateRate:    0.70,
		MaximumEmptyPages:       3,
		MinimumCompaniesPerPage: 1.0,
		MaximumPagesPerQuery:    12,
		MinimumPagesPerQuery:    2,
		SearchBudgetStrategy:    "coverage-first",

		// Incremental defaults
		IncrementalDiscoveryEnabled: true,
		CompanyStaleAfter:           30 * 24 * time.Hour,
		FingerprintStrategy:         "default",
		UpdateConfidenceThreshold:   80,
		PersistDiscoveryState:       true,
		OutputGraphPath:             "discovery-graph.json",
		MaxMentionSearches:          20,
	}
}

// PoolLimits projects the browser-parallelism config onto the pool package's
// autoscaling bounds. Zero fields fall back to pool defaults via Normalize.
func (c Config) PoolLimits() pool.Limits {
	return pool.Limits{
		MinTabs:               c.MinBrowserTabs,
		MaxTabs:               c.MaxBrowserTabs,
		MaxConcurrentRequests: c.MaxConcurrentRequests,
		SearchShare:           c.SearchTabShare,
		TabsPerQuery:          c.TabsPerQuery,
	}.Normalize()
}
