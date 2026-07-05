package discovery

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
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

	// Adaptive Discovery Configuration
	AdaptiveDiscoveryEnabled   bool
	MaxAdaptiveIterations      int
	MinimumNewCompanies        int
	MaximumQueries             int
	MaximumPages               int
	MaximumRuntime             time.Duration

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
}

func DefaultConfig(provider llm.Provider) Config {
	return Config{
		LLMProvider:     provider,
		MaxCompanies:    100,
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
		MaxTotalCompanyQueries:    50,
		MaxTotalPostQueries:       50,
		MinConfidenceThreshold:    70,
		MaxDiversityConcentration: 0.35,
		WorkerCount:               10,

		// Adaptive defaults
		AdaptiveDiscoveryEnabled:   true,
		MaxAdaptiveIterations:      3,
		MinimumNewCompanies:        10,
		MaximumQueries:             100,
		MaximumPages:               5,
		MaximumRuntime:             10 * time.Minute,

		// Better Search Coverage Engine defaults
		MaximumDuplicateRate:    0.70,
		MaximumEmptyPages:       3,
		MinimumCompaniesPerPage: 1.0,
		MaximumPagesPerQuery:    10,
		MinimumPagesPerQuery:    1,
		SearchBudgetStrategy:    "coverage-first",

		// Incremental defaults
		IncrementalDiscoveryEnabled: true,
		CompanyStaleAfter:           30 * 24 * time.Hour,
		FingerprintStrategy:         "default",
		UpdateConfidenceThreshold:   80,
		PersistDiscoveryState:       true,
		OutputGraphPath:             "discovery-graph.json",
	}
}
