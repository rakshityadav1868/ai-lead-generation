package research

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// Inputs are the parsed upstream artifacts. The plan carries the ICP and is
// treated strictly read-only.
type Inputs struct {
	DiscoveryGraph *graph.KnowledgeGraph
	Plan           *ltypes.PlannerStrategy
	MarketGraph    *graph.KnowledgeGraph // optional
	BusinessGraph  *graph.KnowledgeGraph // optional
	Dossiers       []CompanyDossier      // built by intake
}

// Result is the engine output.
type Result struct {
	Graph   *graph.KnowledgeGraph
	Reports []ResearchReport
	Metrics *Metrics
	ICPHash string
}

// Engine orchestrates the rejection funnel. Concrete stage logic lives in the
// subpackages; the engine wires them via the deps seam so tests can replace
// every network and LLM touchpoint.
type Engine struct {
	cfg      Config
	logger   *slog.Logger
	provider llm.Provider
	deps     Deps
	metrics  *Metrics

	llmCalls atomic.Int64
	llmSem   chan struct{}
}

// Deps are the replaceable stage implementations. Production wiring happens
// in NewEngine (via the wiring file); tests inject fakes.
type Deps struct {
	CompileRules func(ctx context.Context, in Inputs, stateDir string) (RuleSetHandle, bool, error)
	ResearchOne  func(ctx context.Context, e *Engine, d CompanyDossier, rules RuleSetHandle, in Inputs) ResearchReport
	MemoryLookup func(d CompanyDossier, icpHash string, now time.Time) (ResearchReport, bool)
	MemoryRecord func(r ResearchReport, discoveryFingerprint string)
	MemorySave   func() error
	AppendRun    func(meta RunSummary)
	ApplyToGraph func(g *graph.KnowledgeGraph, candidateNodeID string, r ResearchReport)
}

// RuleSetHandle is an opaque handle to the compiled RuleSet passed between
// wiring code and stage implementations (avoids an import cycle with icprules).
type RuleSetHandle interface{ ICPHashValue() string }

// RunSummary mirrors memory.RunMetadata without importing it here.
type RunSummary struct {
	RunID        string
	Started      time.Time
	Finished     time.Time
	Admitted     int
	MemoryHits   int
	Researched   int
	Approved     int
	Rejected     int
	Insufficient int
	Errored      int
	LLMCalls     int
	LLMCost      float64
	Runtime      time.Duration
}

// NewEngineWithDeps creates an engine with explicit dependencies (test seam).
func NewEngineWithDeps(cfg Config, logger *slog.Logger, deps Deps) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	llmConc := cfg.LLMConcurrency
	if llmConc <= 0 {
		llmConc = 1
	}
	return &Engine{
		cfg:      cfg,
		logger:   logger,
		provider: llm.WithRetry(cfg.LLMProvider, cfg.RetryConfig),
		deps:     deps,
		llmSem:   make(chan struct{}, llmConc),
	}
}

// Config exposes the engine configuration to stage implementations.
func (e *Engine) Config() Config { return e.cfg }

// Logger exposes the engine logger to stage implementations.
func (e *Engine) Logger() *slog.Logger { return e.logger }

// Provider returns the retry-wrapped LLM provider.
func (e *Engine) Provider() llm.Provider { return e.provider }

// Metrics returns the live run metrics (valid during Run).
func (e *Engine) Metrics() *Metrics { return e.metrics }

// AcquireLLM reserves an LLM slot under the concurrency semaphore and the
// hard per-run call ceiling. ok=false means the cost budget is exhausted —
// callers must degrade to INSUFFICIENT_EVIDENCE, never approve.
func (e *Engine) AcquireLLM(ctx context.Context) (release func(), ok bool) {
	if e.cfg.MaxLLMCalls > 0 && e.llmCalls.Add(1) > int64(e.cfg.MaxLLMCalls) {
		e.llmCalls.Add(-1)
		return nil, false
	}
	select {
	case e.llmSem <- struct{}{}:
		return func() { <-e.llmSem }, true
	case <-ctx.Done():
		return nil, false
	}
}

// LLMCallCount reports LLM calls consumed so far.
func (e *Engine) LLMCallCount() int { return int(e.llmCalls.Load()) }

// Run executes the research funnel over all admitted dossiers.
func (e *Engine) Run(ctx context.Context, in Inputs) (*Result, error) {
	if in.DiscoveryGraph == nil {
		return nil, fmt.Errorf("research engine: discovery graph is nil")
	}
	if in.Plan == nil {
		return nil, fmt.Errorf("research engine: planner strategy (ICP) is nil")
	}

	start := time.Now()
	metrics := NewMetrics()
	e.metrics = metrics
	metrics.CandidatesInGraph = len(in.DiscoveryGraph.GetNodesByType(graph.NodeTypeCandidateCompany))
	metrics.Admitted = len(in.Dossiers)

	if e.cfg.MaxRuntime > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, e.cfg.MaxRuntime)
		defer cancel()
	}

	// ── RuleSet compilation (1 cached LLM call per ICP hash) ────────────────
	rules, fromCache, err := e.deps.CompileRules(ctx, in, e.cfg.StateDir)
	if err != nil {
		return nil, fmt.Errorf("research engine: ICP rule compilation failed: %w", err)
	}
	icpHash := rules.ICPHashValue()
	metrics.RuleSetCompiled = !fromCache
	metrics.RuleSetFromCache = fromCache
	if !fromCache {
		metrics.LLMCalls++ // the single per-ICP-hash compile call
	}
	e.logger.Info("icp_ruleset_ready", "icp_hash", icpHash[:12], "from_cache", fromCache)

	// ── Memory short-circuit + work selection ───────────────────────────────
	now := time.Now()
	reports := make([]ResearchReport, len(in.Dossiers))
	var toResearch []int
	for i, d := range in.Dossiers {
		if e.cfg.MemoryEnabled && !e.cfg.Force && e.deps.MemoryLookup != nil {
			if cached, ok := e.deps.MemoryLookup(d, icpHash, now); ok {
				reports[i] = cached
				metrics.MemoryHits++
				continue
			}
		}
		toResearch = append(toResearch, i)
	}
	metrics.Researched = len(toResearch)
	e.logger.Info("research_workload", "admitted", metrics.Admitted, "memory_hits", metrics.MemoryHits, "to_research", len(toResearch))

	// ── Worker pool (deterministic reassembly by index) ─────────────────────
	workers := e.cfg.CompanyWorkers
	if workers <= 0 {
		workers = 1
	}
	jobs := make(chan int, len(toResearch))
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				d := in.Dossiers[idx]
				reports[idx] = e.researchSafely(ctx, d, rules, in)
				if e.deps.MemoryRecord != nil {
					e.deps.MemoryRecord(reports[idx], d.DiscoveryFingerprint)
				}
				metrics.RecordVerdict(reports[idx].Verdict)
				e.logger.Info("company_finalized",
					"name", d.Name,
					"verdict", reports[idx].Verdict.Verdict,
					"decided_by", reports[idx].Verdict.DecidedBy,
					"confidence", reports[idx].Verdict.Confidence,
				)
			}
		}()
	}
	for _, idx := range toResearch {
		jobs <- idx
	}
	close(jobs)
	wg.Wait()

	// ── Graph assembly: evidence-first overlay onto the discovery graph ─────
	for i, r := range reports {
		if r.CompanyID == "" {
			continue // never scheduled (should not happen) — leave graph untouched
		}
		if e.deps.ApplyToGraph != nil {
			e.deps.ApplyToGraph(in.DiscoveryGraph, in.Dossiers[i].CandidateNodeID, r)
		}
	}

	if e.deps.MemorySave != nil {
		if err := e.deps.MemorySave(); err != nil {
			e.logger.Error("memory_save_failed", "error", err)
		}
	}

	metrics.TotalDuration = time.Since(start)

	if e.deps.AppendRun != nil {
		e.deps.AppendRun(RunSummary{
			RunID:        "run_" + start.Format("20060102_150405"),
			Started:      start,
			Finished:     time.Now(),
			Admitted:     metrics.Admitted,
			MemoryHits:   metrics.MemoryHits,
			Researched:   metrics.Researched,
			Approved:     metrics.Approved,
			Rejected:     metrics.Rejected,
			Insufficient: metrics.Insufficient,
			Errored:      metrics.Errored,
			LLMCalls:     metrics.LLMCalls,
			LLMCost:      metrics.LLMEstimatedCost,
			Runtime:      metrics.TotalDuration,
		})
	}

	final := make([]ResearchReport, 0, len(reports))
	for _, r := range reports {
		if r.CompanyID != "" {
			final = append(final, r)
		}
	}

	return &Result{Graph: in.DiscoveryGraph, Reports: final, Metrics: metrics, ICPHash: icpHash}, nil
}

// researchSafely runs one company with panic recovery: a company that crashes
// is journaled as ERRORED and never approved; the run continues.
func (e *Engine) researchSafely(ctx context.Context, d CompanyDossier, rules RuleSetHandle, in Inputs) (r ResearchReport) {
	defer func() {
		if rec := recover(); rec != nil {
			e.logger.Error("company_research_panic", "company", d.Name, "panic", fmt.Sprintf("%v", rec))
			r = ResearchReport{
				CompanyID:   d.ID,
				CompanyName: d.Name,
				ExecutiveSummary: fmt.Sprintf("%s could not be researched due to an internal error.", d.Name),
				ICPMatch:    map[Dimension]DimensionAssessment{},
				Verdict: ResearchVerdict{
					CompanyID:    d.ID,
					Verdict:      VerdictErrored,
					DecidedBy:    "panic_recovery",
					ICPHash:      rules.ICPHashValue(),
					ResearchedAt: time.Now().UTC(),
					Reasons:      []Reason{{Code: "internal_error", Statement: fmt.Sprintf("panic: %v", rec)}},
					Dimensions:   map[Dimension]string{},
				},
			}
		}
	}()
	return e.deps.ResearchOne(ctx, e, d, rules, in)
}
