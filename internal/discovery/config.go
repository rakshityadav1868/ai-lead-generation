package discovery

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/pool"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/safety"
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
	Safety          safety.Config

	// Browser launch configurations for autonomous relaunching
	BrowserEngine  string
	Headless       bool
	ChromeProfile  string
	FirefoxProfile string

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

	// Throughput tuning
	SearchWorkers      int           // goroutines dedicated to LinkedIn search
	CollectWorkers     int           // goroutines dedicated to company profile collection
	SearchCacheEnabled bool          // cache search results to skip identical reruns
	SearchCacheDir     string        // directory for persisted search cache files
	RequestJitterMin   time.Duration // minimum random jitter between LinkedIn requests
	RequestJitterMax   time.Duration // maximum random jitter between LinkedIn requests
	BackoffBase        time.Duration // base delay for exponential backoff on 429/CAPTCHA
	BackoffMax         time.Duration // ceiling for exponential backoff
	AdaptiveWorkers    bool          // reduce worker count automatically under high failure rate

	// Rate limiting & resilience (ratelimit package)
	LinkedInRequestInterval    time.Duration // min delay between linkedin.com requests
	DefaultRequestInterval     time.Duration // min delay for non-LinkedIn domains
	RequestJitter              time.Duration // max random jitter added on top of interval
	CBThreshold                int           // consecutive 429s before circuit breaker trips
	CBBasePause                time.Duration // initial breaker pause (doubles each trip)
	CBMaxPause                 time.Duration // max breaker pause
	AdaptiveInitialConcurrency int           // starting adaptive concurrency
	AdaptiveMinConcurrency     int           // floor for adaptive concurrency
	AdaptiveMaxConcurrency     int           // ceiling for adaptive concurrency
	AdaptiveFailThreshold      int           // consecutive failures before shrinking
	AdaptiveRecoverThreshold   int           // consecutive successes before growing
	EnableResumeQueue          bool          // persist failed queries for next run
	ResumeQueueDir             string        // directory for resume_queue.json
}

func DefaultConfig(provider llm.Provider) Config {
	return Config{
		LLMProvider:               provider,
		Safety:                    safety.DefaultConfig(),
		MaxCompanies:              2000,
		ResultsPerQuery:           5,
		ModelName:                 "gemini-2.5-flash",
		BrowserEngine:             "chrome",
		Headless:                  false,
		CacheFilePath:             ".discovery_cache.json",
		CacheTTL:                  24 * time.Hour,
		Search: types.SearchConfig{
			MaxPages:       8,   // raised from 5 → more URLs per query
			MinDelay:       4,
			MaxDelay:       8,
			RetryCount:     1,
			ScrollCount:    3,
			ResultsPerPage: 10,
		},
		MaxTotalCompanyQueries:    80,  // raised from 60 → wider search budget
		MaxTotalPostQueries:       60,
		MinConfidenceThreshold:    70,
		MaxDiversityConcentration: 0.35,
		WorkerCount:               4,
		MinBrowserTabs:            4,
		MaxBrowserTabs:            5,   // Option B: 5 tabs (not 8)
		MaxConcurrentRequests:     20,
		SearchTabShare:            0.4,
		TabsPerQuery:              0.5,
		URLQueueSize:              1000,
		AdaptiveDiscoveryEnabled:  false,
		MaxAdaptiveIterations:     1,
		MinimumNewCompanies:       1,
		MaximumQueries:            250,
		MaximumPages:              800,
		MaximumRuntime:            20 * time.Minute,
		MaximumDuplicateRate:      0.70,
		MaximumEmptyPages:         3,
		MinimumCompaniesPerPage:   1.0,
		MaximumPagesPerQuery:      8,
		MinimumPagesPerQuery:      1,
		SearchBudgetStrategy:      "simple",
		IncrementalDiscoveryEnabled: false,
		CompanyStaleAfter:           30 * 24 * time.Hour,
		FingerprintStrategy:         "default",
		UpdateConfidenceThreshold:   80,
		PersistDiscoveryState:       false,
		OutputGraphPath:             "discovery-graph.json",
		MaxMentionSearches:          5,
		MinConcurrency:              4,
		MaxConcurrency:              8,   // search goroutines can go up to 8
		RateLimitRPS:                0.7,
		RateLimitBurst:              2,
		BaseCooldown:                5 * time.Second,
		MaxCooldown:                 15 * time.Second,
		MaxRetries:                  3,   // raised for exp backoff
		RetryMultiplier:             2.0, // exponential: 1s, 2s, 4s
		RampUpSpeed:                 1,
		SearchPauseThreshold:        2,
		SimulateRateLimit:           false,

		// Throughput tuning defaults
		SearchWorkers:      8,                    // high search concurrency
		CollectWorkers:     6,                    // moderate collection concurrency
		SearchCacheEnabled: true,                 // skip identical searches on rerun
		SearchCacheDir:     ".discovery/search_cache",
		RequestJitterMin:   200 * time.Millisecond,
		RequestJitterMax:   800 * time.Millisecond,
		BackoffBase:        2 * time.Second,
		BackoffMax:         30 * time.Second,
		AdaptiveWorkers:    true, // auto-reduce under high failure rate

		// Rate limiting & resilience defaults
		LinkedInRequestInterval:    2500 * time.Millisecond, // 1 req / 2.5 s on linkedin.com
		DefaultRequestInterval:     200 * time.Millisecond,  // fast for Google/DDG/Yahoo
		RequestJitter:              600 * time.Millisecond,  // up to 600 ms extra randomness
		CBThreshold:                5,                       // 5 consecutive 429s → trip
		CBBasePause:                30 * time.Second,        // first pause 30s
		CBMaxPause:                 120 * time.Second,       // cap at 2 min
		AdaptiveInitialConcurrency: 5,
		AdaptiveMinConcurrency:     2,
		AdaptiveMaxConcurrency:     8,
		AdaptiveFailThreshold:      5,  // shrink after 5 consecutive failures
		AdaptiveRecoverThreshold:   20, // grow after 20 consecutive successes
		EnableResumeQueue:          true,
		ResumeQueueDir:             ".discovery",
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
