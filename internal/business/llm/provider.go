// Package llm provides a provider-agnostic interface for LLM completions.
// The Business Understanding Engine interacts with LLMs exclusively through
// this interface, making the system testable with mocks and portable across
// providers.
package llm

import (
	"context"
	"time"
)

// TokenUsage records consumption metrics for a single LLM call.
type TokenUsage struct {
	InputTokens        int           `json:"input_tokens"`
	OutputTokens       int           `json:"output_tokens"`
	Model              string        `json:"model"`
	Latency            time.Duration `json:"latency"`
	EstimatedCost      float64       `json:"estimated_cost"`
	ExtractorName      string        `json:"extractor_name"`
	InputChars         int           `json:"input_chars"`
	PageCount          int           `json:"page_count"`
	OriginalInputChars int           `json:"original_input_chars"`
	FilteredInputChars int           `json:"filtered_input_chars"`
	SectionCount       int           `json:"section_count"`
	CompressionRatio   float64       `json:"compression_ratio"`
}

// CompletionRequest describes a single LLM completion request.
type CompletionRequest struct {
	// SystemPrompt sets the LLM's role and output format expectations.
	SystemPrompt string
	// UserPrompt contains the page content and extraction instructions.
	UserPrompt string
	// MaxTokens limits the response length.
	MaxTokens int
	// Temperature controls randomness (0.0 = deterministic, 1.0 = creative).
	Temperature float64
}

// CompletionResponse holds the LLM's response and usage metrics.
type CompletionResponse struct {
	// Content is the raw text response from the LLM.
	Content string
	// Usage records token consumption and cost.
	Usage TokenUsage
}

// Provider is the interface that all LLM backends must implement.
// The engine never calls an LLM directly — it always goes through a Provider.
type Provider interface {
	// Complete sends a completion request to the provider API.
	Complete(ctx context.Context, req CompletionRequest) (*CompletionResponse, error)

	// IsRetryable determines whether a completion failure warrants a retry.
	IsRetryable(err error) bool
}
