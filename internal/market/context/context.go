// Package context provides the MarketContext that flows through the entire
// Market Understanding Engine pipeline, carrying state, metrics, and cost
// tracking identical in design to the BusinessContext.
package context

import (
	"log/slog"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
)

// TokenUsage re-exports llm.TokenUsage so callers need not import both packages.
type TokenUsage = llm.TokenUsage

// CostTracker accumulates token usage across all LLM calls in the pipeline.
type CostTracker struct {
	mu      sync.Mutex
	entries []TokenUsage
}

// NewCostTracker creates an empty cost tracker.
func NewCostTracker() *CostTracker { return &CostTracker{} }

// Record appends a usage entry.
func (ct *CostTracker) Record(u TokenUsage) {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	ct.entries = append(ct.entries, u)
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

// TotalEstimatedCost returns the cumulative estimated cost in USD.
func (ct *CostTracker) TotalEstimatedCost() float64 {
	ct.mu.Lock()
	defer ct.mu.Unlock()
	total := 0.0
	for _, e := range ct.entries {
		total += e.EstimatedCost
	}
	return total
}

// PipelineMetrics tracks observable metrics for the Market Understanding Engine.
type PipelineMetrics struct {
	mu sync.Mutex

	QueriesRun         int           `json:"queries_run"`
	PagesFetched       int           `json:"pages_fetched"`
	PagesSkipped       int           `json:"pages_skipped"`
	EvidenceSnippets   int           `json:"evidence_snippets"`
	NodesAdded         int           `json:"nodes_added"`
	RelationshipsAdded int           `json:"relationships_added"`
	BuyingTriggers     int           `json:"buying_triggers"`
	PainTriggers       int           `json:"pain_triggers"`
	NegativeTargets    int           `json:"negative_targets"`
	SearchStrategies   int           `json:"search_strategies"`
	ValidationErrors   int           `json:"validation_errors"`

	// Redesigned Pipeline metrics
	EvidenceExtracted int `json:"evidence_extracted"`
	EvidenceRejected  int `json:"evidence_rejected"`
	InferencesCreated int `json:"inferences_created"`

	PlannerDuration   time.Duration `json:"planner_duration"`
	CollectorDuration time.Duration `json:"collector_duration"`
	ReasonerDuration  time.Duration `json:"reasoner_duration"`
	BuilderDuration   time.Duration `json:"builder_duration"`
	TotalDuration     time.Duration `json:"total_duration"`
}

// NewPipelineMetrics creates a zeroed metrics struct.
func NewPipelineMetrics() *PipelineMetrics { return &PipelineMetrics{} }

// Inc atomically increments a metric by delta via a closure over the struct.
func (m *PipelineMetrics) add(field *int, delta int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	*field += delta
}

// IncrementQueries increments the queries-run counter.
func (m *PipelineMetrics) IncrementQueries(n int) { m.add(&m.QueriesRun, n) }

// IncrementPagesFetched increments the pages-fetched counter.
func (m *PipelineMetrics) IncrementPagesFetched(n int) { m.add(&m.PagesFetched, n) }

// IncrementPagesSkipped increments the pages-skipped counter.
func (m *PipelineMetrics) IncrementPagesSkipped(n int) { m.add(&m.PagesSkipped, n) }

// IncrementEvidenceSnippets increments the evidence-snippets counter.
func (m *PipelineMetrics) IncrementEvidenceSnippets(n int) { m.add(&m.EvidenceSnippets, n) }

// IncrementNodes increments the nodes-added counter.
func (m *PipelineMetrics) IncrementNodes(n int) { m.add(&m.NodesAdded, n) }

// IncrementRelationships increments the relationships-added counter.
func (m *PipelineMetrics) IncrementRelationships(n int) { m.add(&m.RelationshipsAdded, n) }

// IncrementEvidenceExtracted increments the evidence-extracted counter.
func (m *PipelineMetrics) IncrementEvidenceExtracted(n int) { m.add(&m.EvidenceExtracted, n) }

// IncrementEvidenceRejected increments the evidence-rejected counter.
func (m *PipelineMetrics) IncrementEvidenceRejected(n int) { m.add(&m.EvidenceRejected, n) }

// IncrementInferencesCreated increments the inferences-created counter.
func (m *PipelineMetrics) IncrementInferencesCreated(n int) { m.add(&m.InferencesCreated, n) }

// MarketContext is the pipeline-wide shared state object.
type MarketContext struct {
	// CostTracker accumulates LLM token usage.
	CostTracker *CostTracker
	// Metrics tracks pipeline-level observability.
	Metrics *PipelineMetrics
	// Logger is the structured logger shared across all stages.
	Logger *slog.Logger
}

// NewMarketContext creates a fully initialised MarketContext.
func NewMarketContext(logger *slog.Logger) *MarketContext {
	if logger == nil {
		logger = slog.Default()
	}
	return &MarketContext{
		CostTracker: NewCostTracker(),
		Metrics:     NewPipelineMetrics(),
		Logger:      logger,
	}
}
