package research

import (
	"sync"
	"time"
)

// Metrics tracks the funnel shape and cost of a research run. The per-stage
// rejection counts ARE the health metric: a healthy run rejects most companies
// early and cheaply.
type Metrics struct {
	mu sync.Mutex

	CandidatesInGraph int `json:"candidates_in_graph"`
	Admitted          int `json:"admitted"`
	MemoryHits        int `json:"memory_hits"`
	Researched        int `json:"researched"`
	Errored           int `json:"errored"`

	// Funnel: companies terminated per stage.
	RejectedByStage map[string]int `json:"rejected_by_stage"`
	ReasonCodes     map[string]int `json:"reason_codes"`

	Approved     int `json:"approved"`
	Rejected     int `json:"rejected"`
	Insufficient int `json:"insufficient"`

	TasksPlanned      int `json:"tasks_planned"`
	TasksExecuted     int `json:"tasks_executed"`
	ReflectionRounds  int `json:"reflection_rounds"`
	EvidenceGathered  int `json:"evidence_gathered"`
	EvidenceCacheHits int `json:"evidence_cache_hits"`

	LLMCalls          int     `json:"llm_calls"`
	LLMInputTokens    int     `json:"llm_input_tokens"`
	LLMOutputTokens   int     `json:"llm_output_tokens"`
	LLMEstimatedCost  float64 `json:"llm_estimated_cost"`
	RuleSetCompiled   bool    `json:"ruleset_compiled"`
	RuleSetFromCache  bool    `json:"ruleset_from_cache"`

	TotalDuration time.Duration `json:"total_duration"`
}

// NewMetrics creates an initialized Metrics.
func NewMetrics() *Metrics {
	return &Metrics{
		RejectedByStage: make(map[string]int),
		ReasonCodes:     make(map[string]int),
	}
}

// RecordVerdict tallies a finalized verdict.
func (m *Metrics) RecordVerdict(v ResearchVerdict) {
	m.mu.Lock()
	defer m.mu.Unlock()
	switch v.Verdict {
	case VerdictApproved:
		m.Approved++
	case VerdictInsufficient:
		m.Insufficient++
	case VerdictErrored:
		m.Errored++
	default:
		m.Rejected++
		m.RejectedByStage[v.DecidedBy]++
	}
	for _, r := range v.Reasons {
		m.ReasonCodes[r.Code]++
	}
}

// RecordLLM tallies one LLM call.
func (m *Metrics) RecordLLM(inputTokens, outputTokens int, cost float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.LLMCalls++
	m.LLMInputTokens += inputTokens
	m.LLMOutputTokens += outputTokens
	m.LLMEstimatedCost += cost
}

// AddCounts safely increments gathering counters.
func (m *Metrics) AddCounts(tasksPlanned, tasksExecuted, evidence, cacheHits int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.TasksPlanned += tasksPlanned
	m.TasksExecuted += tasksExecuted
	m.EvidenceGathered += evidence
	m.EvidenceCacheHits += cacheHits
}
