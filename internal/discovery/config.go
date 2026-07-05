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
	}
}
