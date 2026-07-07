package discovery

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/pool"
)

type Config struct {
	// Rebuilt minimal config fields
	LLMProvider     llm.Provider
	ModelName       string
	WorkerCount     int // default concurrency / legacy
	ResultsPerQuery int
	MaxCompanies    int
	MaximumQueries  int
	SearchDelay     time.Duration
	SearchRetry     int
	OutputGraphPath string
	DebugBrowser    bool

	// Legacy / Compatibility fields (kept as stubs to prevent compile failures)
	CacheFilePath             string
	CacheTTL                  time.Duration
	Search                    types.SearchConfig
	MaxTotalCompanyQueries    int
	MaxTotalPostQueries       int
	MinConfidenceThreshold    int
	MaxDiversityConcentration float64
	MinBrowserTabs            int
	MaxBrowserTabs            int
	MaxConcurrentRequests     int
	SearchTabShare            float64
	TabsPerQuery              float64
	URLQueueSize              int
	AdaptiveDiscoveryEnabled  bool
	MaxAdaptiveIterations     int
	MinimumNewCompanies       int
	MaximumPages              int
	MaximumRuntime            time.Duration
	MaximumDuplicateRate      float64
	MaximumEmptyPages         int
	MinimumCompaniesPerPage   float64
	MaximumPagesPerQuery      int
	MinimumPagesPerQuery      int
	SearchBudgetStrategy      string
	IncrementalDiscoveryEnabled bool
	CompanyStaleAfter           time.Duration
	FingerprintStrategy         string
	UpdateConfidenceThreshold   int
	PersistDiscoveryState       bool
	MaxMentionSearches          int
	MinConcurrency              int
	MaxConcurrency              int
	RateLimitRPS                float64
	RateLimitBurst              int
	BaseCooldown                time.Duration
	MaxCooldown                 time.Duration
	MaxRetries                  int
	RetryMultiplier             float64
	RampUpSpeed                 int
	SearchPauseThreshold        int
	SimulateRateLimit           bool
}

func DefaultConfig(provider llm.Provider) Config {
	return Config{
		LLMProvider:               provider,
		MaxCompanies:              2000,
		ResultsPerQuery:           5,
		ModelName:                 "gemini-2.5-flash",
		CacheFilePath:             ".discovery_cache.json",
		CacheTTL:                  24 * time.Hour,
		Search: types.SearchConfig{
			MaxPages:       5,
			MinDelay:       4,
			MaxDelay:       8,
			RetryCount:     1, // retry once as requested
			ScrollCount:    3,
			ResultsPerPage: 10,
		},
		MaxTotalCompanyQueries:    60,
		MaxTotalPostQueries:       60,
		MinConfidenceThreshold:    70,
		MaxDiversityConcentration: 0.35,
		WorkerCount:               3,
		MinBrowserTabs:            3,
		MaxBrowserTabs:            3,
		MaxConcurrentRequests:     10,
		SearchTabShare:            0.4,
		TabsPerQuery:              0.5,
		URLQueueSize:              1000,
		AdaptiveDiscoveryEnabled:  false, // disabled by default
		MaxAdaptiveIterations:     1,
		MinimumNewCompanies:       1,
		MaximumQueries:            250,
		MaximumPages:              600,
		MaximumRuntime:            15 * time.Minute,
		MaximumDuplicateRate:      0.70,
		MaximumEmptyPages:         3,
		MinimumCompaniesPerPage:   1.0,
		MaximumPagesPerQuery:      5,
		MinimumPagesPerQuery:      1,
		SearchBudgetStrategy:      "simple",
		IncrementalDiscoveryEnabled: false, // disabled by default
		CompanyStaleAfter:           30 * 24 * time.Hour,
		FingerprintStrategy:         "default",
		UpdateConfidenceThreshold:   80,
		PersistDiscoveryState:       false,
		OutputGraphPath:             "discovery-graph.json",
		MaxMentionSearches:          5,
		MinConcurrency:              3,
		MaxConcurrency:              3,
		RateLimitRPS:                0.7,
		RateLimitBurst:              2,
		BaseCooldown:                5 * time.Second,
		MaxCooldown:                 15 * time.Second,
		MaxRetries:                  1,
		RetryMultiplier:             1.5,
		RampUpSpeed:                 1,
		SearchPauseThreshold:        2,
		SimulateRateLimit:           false,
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
