package business

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
)

// Config represents engine configuration settings.
type Config struct {
	// LLMProvider is the provider to use for completion calls.
	LLMProvider llm.Provider
	// RetryConfig dictates LLM retry strategies.
	RetryConfig llm.RetryConfig
	// MaxTokenBudget limits tokens processed per LLM call.
	MaxTokenBudget int
	// Concurrency limits parallel extractor executions.
	Concurrency int
	// MinConfidence filters out low confidence entities from the BusinessProfile.
	MinConfidence int
	// ExtractorTimeout is the maximum duration allowed for a single extractor LLM call.
	ExtractorTimeout time.Duration
}

// DefaultConfig returns standard configurations.
func DefaultConfig(provider llm.Provider) Config {
	return Config{
		LLMProvider:    provider,
		RetryConfig:    llm.DefaultRetryConfig(),
		MaxTokenBudget: 32000,
		Concurrency:    8,
		MinConfidence:  40,
		// customer_understanding + use_case routinely exceed 30s on full site corpora;
		// 90s + retry (llm.WithRetry) stops customers=0 from hard timeouts.
		ExtractorTimeout: 90 * time.Second,
	}
}
