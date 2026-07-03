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
	}
}
