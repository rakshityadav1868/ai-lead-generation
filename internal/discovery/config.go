package discovery

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
)

type Config struct {
	LLMProvider          llm.Provider
	MaxCompanies         int
	MinScore             int
	TargetDomain         string
	CacheFilePath        string
	CacheTTL             time.Duration
	CheckpointFilePath   string
	ModelName            string
	SkipEvidenceReasoning bool // If true, skip Stage 5 LLM evidence reasoning
}

func DefaultConfig(provider llm.Provider, targetDomain string) Config {
	return Config{
		LLMProvider:        provider,
		MaxCompanies:       100,
		MinScore:           40,
		TargetDomain:       targetDomain,
		CacheFilePath:      ".discovery_cache.json",
		CacheTTL:           24 * time.Hour,
		CheckpointFilePath: ".discovery_checkpoint.json",
	}
}
