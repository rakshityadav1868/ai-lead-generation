// Package context provides the BusinessContext object that flows through the
// entire Business Understanding Engine pipeline. Instead of passing many
// separate arguments between components, every pipeline stage reads from and
// writes to this single context.
package context

import (
	"log/slog"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// Re-use llm.TokenUsage
type TokenUsage = llm.TokenUsage

// CostTracker accumulates token usage across all LLM calls in a pipeline run.
type CostTracker struct {
	mu      sync.Mutex
	entries []TokenUsage
}

// NewCostTracker creates an empty cost tracker.
func NewCostTracker() *CostTracker {
	return &CostTracker{}
}

// Record adds a token usage entry.
func (ct *CostTracker) Record(usage TokenUsage) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	ct.entries = append(ct.entries, usage)
}

// Entries returns a copy of all recorded usage entries.
func (ct *CostTracker) Entries() []TokenUsage {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	out := make([]TokenUsage, len(ct.entries))
	copy(out, ct.entries)
	return out
}

// TotalInputTokens returns the sum of input tokens across all calls.
func (ct *CostTracker) TotalInputTokens() int {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	total := 0
	for _, e := range ct.entries {
		total += e.InputTokens
	}
	return total
}

// TotalOutputTokens returns the sum of output tokens across all calls.
func (ct *CostTracker) TotalOutputTokens() int {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	total := 0
	for _, e := range ct.entries {
		total += e.OutputTokens
	}
	return total
}

// TotalEstimatedCost returns the sum of estimated costs across all calls.
func (ct *CostTracker) TotalEstimatedCost() float64 {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	total := 0.0
	for _, e := range ct.entries {
		total += e.EstimatedCost
	}
	return total
}

// PerExtractor returns a map of extractor name → aggregated TokenUsage.
func (ct *CostTracker) PerExtractor() map[string]TokenUsage {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	m := make(map[string]TokenUsage)
	for _, e := range ct.entries {
		agg := m[e.ExtractorName]
		agg.InputTokens += e.InputTokens
		agg.OutputTokens += e.OutputTokens
		agg.EstimatedCost += e.EstimatedCost
		agg.Latency += e.Latency
		agg.Model = e.Model
		agg.ExtractorName = e.ExtractorName
		m[e.ExtractorName] = agg
	}
	return m
}

// ExtractorPerf records performance metrics for a single extractor execution.
type ExtractorPerf struct {
	Name               string        `json:"name"`
	Duration           time.Duration `json:"duration"`
	PageCount          int           `json:"page_count"`
	PromptTokens       int           `json:"prompt_tokens"`
	CompletionTokens   int           `json:"completion_tokens"`
	TotalTokens        int           `json:"total_tokens"`
	InputChars         int           `json:"input_chars"`
	OriginalInputChars int           `json:"original_input_chars"`
	FilteredInputChars int           `json:"filtered_input_chars"`
	SectionCount       int           `json:"section_count"`
	CompressionRatio   float64       `json:"compression_ratio"`
}

// PipelineMetrics tracks observable metrics across the pipeline.
type PipelineMetrics struct {
	mu sync.Mutex

	PagesLoaded              int                      `json:"pages_loaded"`
	PagesFiltered            int                      `json:"pages_filtered"`
	EntitiesExtracted        int                      `json:"entities_extracted"`
	RelationshipsCreated     int                      `json:"relationships_created"`
	DuplicatesRemoved        int                      `json:"duplicates_removed"`
	ConfidenceDistribution   map[string]int           `json:"confidence_distribution"`
	ReasoningDuration        time.Duration            `json:"reasoning_duration"`
	GraphBuildDuration       time.Duration            `json:"graph_build_duration"`
	ValidationErrors         int                      `json:"validation_errors"`
	ExtractorFailures        map[string]string        `json:"extractor_failures"`
	// ExtractorDurations records the wall-clock execution time per extractor.
	ExtractorDurations       map[string]time.Duration `json:"extractor_durations"`
	LoaderDuration           time.Duration            `json:"loader_duration"`
	ProjectionDuration       time.Duration            `json:"projection_duration"`
	ExtractorPerfs           []ExtractorPerf          `json:"extractor_perfs"`
}

// NewPipelineMetrics creates metrics with initialized maps.
func NewPipelineMetrics() *PipelineMetrics {
	return &PipelineMetrics{
		ConfidenceDistribution: make(map[string]int),
		ExtractorFailures:      make(map[string]string),
		ExtractorDurations:     make(map[string]time.Duration),
		ExtractorPerfs:         make([]ExtractorPerf, 0),
	}
}

// RecordExtractorPerf appends extractor execution metrics safely.
func (pm *PipelineMetrics) RecordExtractorPerf(perf ExtractorPerf) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.ExtractorPerfs = append(pm.ExtractorPerfs, perf)
}

// GetExtractorPerfs returns a copy of the recorded extractor performance metrics.
func (pm *PipelineMetrics) GetExtractorPerfs() []ExtractorPerf {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	out := make([]ExtractorPerf, len(pm.ExtractorPerfs))
	copy(out, pm.ExtractorPerfs)
	return out
}

// RecordExtractorFailure records a failed extractor with its error message.
func (pm *PipelineMetrics) RecordExtractorFailure(name, errMsg string) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.ExtractorFailures[name] = errMsg
}

// RecordExtractorDuration records the execution duration for a named extractor.
func (pm *PipelineMetrics) RecordExtractorDuration(name string, d time.Duration) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.ExtractorDurations[name] = d
}

// IncrementEntities atomically adds to the entity count.
func (pm *PipelineMetrics) IncrementEntities(n int) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.EntitiesExtracted += n
}

// IncrementRelationships atomically adds to the relationship count.
func (pm *PipelineMetrics) IncrementRelationships(n int) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.RelationshipsCreated += n
}

// IncrementDuplicates atomically adds to the duplicate count.
func (pm *PipelineMetrics) IncrementDuplicates(n int) {
	pm.mu.Lock()
	defer pm.mu.Unlock()
	pm.DuplicatesRemoved += n
}

// BusinessContext carries all state through the pipeline. Components read what
// they need and write their results back.
type BusinessContext struct {
	// GraphMetadata is the metadata for the output graph.
	GraphMetadata graph.GraphMetadata

	// CostTracker accumulates LLM token usage.
	CostTracker *CostTracker

	// Metrics tracks pipeline-level observability.
	Metrics *PipelineMetrics

	// Logger is the structured logger shared across the pipeline.
	Logger *slog.Logger
}

// NewBusinessContext creates a BusinessContext with all trackers initialized.
func NewBusinessContext(rootURL string, logger *slog.Logger) *BusinessContext {
	if logger == nil {
		logger = slog.Default()
	}
	return &BusinessContext{
		GraphMetadata: graph.GraphMetadata{
			RootURL:       rootURL,
			WebsiteURL:    rootURL,
			GraphVersion:  "1.0.0",
			EngineVersion: "1.0.0",
			CreatedAt:     time.Now().UTC(),
			UpdatedAt:     time.Now().UTC(),
		},
		CostTracker: NewCostTracker(),
		Metrics:     NewPipelineMetrics(),
		Logger:      logger,
	}
}
