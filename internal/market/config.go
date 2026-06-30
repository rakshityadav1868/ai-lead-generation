// Package market provides the Market Understanding Engine, which reads a
// completed Business Knowledge Graph and performs deep internet research to
// produce an enriched Market Knowledge Graph containing ICP profiles, buying
// triggers, pain triggers, negative target exclusions, and search strategies.
package market

import (
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
)

// Config holds all tunable parameters for the Market Understanding Engine.
type Config struct {
	// LLMProvider is the provider used for all LLM calls in the engine.
	LLMProvider llm.Provider
	// RetryConfig controls retry behaviour for LLM calls.
	RetryConfig llm.RetryConfig
	// MaxQueries is the maximum number of DuckDuckGo search queries to run.
	// Each query may produce up to ResultsPerQuery URLs.
	MaxQueries int
	// ResultsPerQuery is the maximum number of search result URLs to collect
	// per query (capped at 5 by the scraper).
	ResultsPerQuery int
	// MaxPages is the hard budget on total external pages downloaded.
	// This caps the total evidence collection cost.
	MaxPages int
	// MinConfidence is the minimum confidence score (0–100) for a node to be
	// written into the Market Knowledge Graph.
	MinConfidence int
	// TargetDomain is the company's own domain. Pages from this domain are
	// always skipped (no-recrawl rule).
	TargetDomain string
}

// DefaultConfig returns a production-ready default configuration.
func DefaultConfig(provider llm.Provider, targetDomain string) Config {
	return Config{
		LLMProvider:     provider,
		RetryConfig:     llm.DefaultRetryConfig(),
		MaxQueries:      5,
		ResultsPerQuery: 3,
		MaxPages:        10,
		MinConfidence:   40,
		TargetDomain:    targetDomain,
	}
}
