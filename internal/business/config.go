package business

import (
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
	// MinConfidence filters out low confidence entities from entering the graph.
	MinConfidence int
}

// DefaultConfig returns standard configurations.
func DefaultConfig(provider llm.Provider) Config {
	return Config{
		LLMProvider:    provider,
		RetryConfig:    llm.DefaultRetryConfig(),
		MaxTokenBudget: 32000,
		Concurrency:    1,
		MinConfidence:  40,
	}
}
