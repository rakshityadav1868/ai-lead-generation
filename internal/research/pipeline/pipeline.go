// Package pipeline wires the research funnel: it connects the engine to the
// concrete stage implementations (planner, gather, analyze, gates, verdict,
// confidence, report, memory) and implements the per-company rejection funnel.
package pipeline

import (
	"context"
	"log/slog"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	msearch "github.com/rakshityadav1868/ai-lead-generation/internal/market/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/analyze"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/confidence"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gates"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/icprules"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/memory"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/report"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/verdict"
)

// committeeEvidenceBudget caps evidence records sent to the committee prompt.
const committeeEvidenceBudget = 12

// Pipeline holds the concrete stage implementations. Every field is a seam:
// tests replace Prober/Executor/Arbiter/Compiler with fakes.
type Pipeline struct {
	Cfg       research.Config
	Prober    gather.Prober
	Executor  *gather.Executor
	Analyzers []analyze.Analyzer
	Compiler  *icprules.Compiler
	Arbiter   verdict.Arbiter
	Memory    *memory.Memory
}

// New builds a production pipeline and its engine.
func New(cfg research.Config, logger *slog.Logger) (*research.Engine, *Pipeline, error) {
	fetcher, err := gather.NewHTTPFetcher(cfg.FetchTimeout)
	if err != nil {
		return nil, nil, err
	}
	providerWithRetry := llm.WithRetry(cfg.LLMProvider, cfg.RetryConfig)

	p := &Pipeline{
		Cfg:    cfg,
		Prober: gather.NewHTTPProber(cfg.FetchTimeout),
		Executor: &gather.Executor{
			Fetcher:         fetcher,
			Searcher:        gather.NewRateLimitedSearcher(msearch.New(5), cfg.SearchMinDelay, cfg.SearchMaxDelay),
			Cache:           gather.NewEvidenceCache(cfg.StateDir, cfg.EvidenceTTL),
			ResultsPerQuery: 3,
		},
		Analyzers: analyze.DefaultAnalyzers(),
		Compiler:  icprules.NewCompiler(providerWithRetry),
		Arbiter:   verdict.NewLLMArbiter(providerWithRetry),
		Memory:    memory.Load(cfg.StateDir),
	}
	return p.Engine(logger), p, nil
}

// Engine wires this pipeline's stages into a research.Engine.
func (p *Pipeline) Engine(logger *slog.Logger) *research.Engine {
	deps := research.Deps{
		CompileRules: func(ctx context.Context, in research.Inputs, stateDir string) (research.RuleSetHandle, bool, error) {
			return p.Compiler.Compile(ctx, in.Plan, in.MarketGraph, stateDir)
		},
		ResearchOne: p.researchOne,
		ApplyToGraph: func(g *graph.KnowledgeGraph, candidateNodeID string, r research.ResearchReport) {
			report.ApplyToGraph(g, candidateNodeID, r, p.Cfg.ModelName)
		},
	}
	if p.Memory != nil {
		deps.MemoryLookup = func(d research.CompanyDossier, icpHash string, now time.Time) (research.ResearchReport, bool) {
			entry, ok := p.Memory.Lookup(d.ID, d.DiscoveryFingerprint, icpHash, memory.TTLs{
				Rejected:     p.Cfg.RevisitRejected,
				Insufficient: p.Cfg.RevisitInsufficient,
				Approved:     p.Cfg.RevisitApproved,
			}, now)
			if !ok {
				return research.ResearchReport{}, false
			}
			cached, err := p.Memory.LoadReport(entry)
			if err != nil {
				return research.ResearchReport{}, false
			}
			return cached, true
		}
		deps.MemoryRecord = func(r research.ResearchReport, fingerprint string) {
			if p.Cfg.PersistState {
				_ = p.Memory.Record(r, fingerprint)
			}
		}
		deps.MemorySave = func() error {
			if !p.Cfg.PersistState {
				return nil
			}
			return p.Memory.Save()
		}
		deps.AppendRun = func(meta research.RunSummary) {
			if !p.Cfg.PersistState {
				return
			}
			_ = p.Memory.AppendRun(memory.RunMetadata{
				RunID:        meta.RunID,
				Started:      meta.Started,
				Finished:     meta.Finished,
				Admitted:     meta.Admitted,
				MemoryHits:   meta.MemoryHits,
				Researched:   meta.Researched,
				Approved:     meta.Approved,
				Rejected:     meta.Rejected,
				Insufficient: meta.Insufficient,
				Errored:      meta.Errored,
				LLMCalls:     meta.LLMCalls,
				LLMCost:      meta.LLMCost,
				Runtime:      meta.Runtime,
			})
		}
	}
	return research.NewEngineWithDeps(p.Cfg, logger, deps)
}

// researchOne runs the rejection funnel for a single company. Evidence and
// findings gathered up to the point of death are always kept in the report —
// evidence is the asset, the verdict is disposable.
func (p *Pipeline) researchOne(
	ctx context.Context,
	e *research.Engine,
	d research.CompanyDossier,
	rulesHandle research.RuleSetHandle,
	in research.Inputs,
) research.ResearchReport {
	cfg := e.Config()
	rules := rulesHandle.(*icprules.RuleSet)

	v := report.NewVerdict(d.ID, rules.ICPHash)
	evidence := append([]research.EvidenceRecord{}, d.DiscoveryEvidence...)
	var findings []research.Finding
	coverage := map[research.Dimension]float64{}

	livenessStatus := gather.LivenessUnknown
	livenessReason := "no_website"

	finalize := func(assessment *verdict.VerifiedAssessment) research.ResearchReport {
		v.Confidence = confidence.Compute(coverage, findings, evidence)
		if livenessStatus == gather.LivenessUnknown && v.Confidence > 5 {
			v.Confidence -= 5
		}
		return report.Build(d, evidence, findings, coverage, assessment, v)
	}

	// ── S1: static gates (RuleSet vs discovery metadata, zero network) ──────
	for _, res := range gates.RunStaticGates(d, rules) {
		if !res.Passed {
			v.Verdict = research.VerdictRejected
			v.DecidedBy = res.Gate
			v.Reasons = append(v.Reasons, res.Reasons...)
			return finalize(nil)
		}
	}

	// ── S2: liveness probe ───────────────────────────────────────────────────
	if d.Website != "" && p.Prober != nil {
		probe := p.Prober.Probe(ctx, d.Website)
		livenessStatus = probe.Liveness
		livenessReason = probe.Reason

		e.Logger().Info("Liveness Check",
			"company", d.Name,
			"website", d.Website,
			"status", string(livenessStatus),
			"reason", livenessReason,
		)

		if livenessStatus == gather.LivenessDead {
			v.Verdict = research.VerdictRejected
			v.DecidedBy = "liveness_probe"
			v.Reasons = append(v.Reasons, research.Reason{
				Code:      "dead_website_" + livenessReason,
				Statement: "Website " + d.Website + " is permanently closed (" + livenessReason + ")",
			})
			return finalize(nil)
		}
	} else {
		e.Logger().Info("Liveness Check",
			"company", d.Name,
			"website", "",
			"status", string(livenessStatus),
			"reason", livenessReason,
		)
	}

	// ── S3+S4: research planner → task execution (planned tasks ONLY) ───────
	budget := gather.NewBudget(cfg.MaxPagesPerCompany)
	seen := make(map[string]bool)
	for _, ev := range evidence {
		seen[ev.URL] = true
	}
	tasks := planner.Plan(d, rules, cfg.MaxTasksPerCompany)
	outcome := p.Executor.Execute(ctx, d, tasks, budget, seen)
	evidence = append(evidence, outcome.Evidence...)
	if m := e.Metrics(); m != nil {
		m.AddCounts(len(tasks), outcome.Executed, len(outcome.Evidence), outcome.CacheHits)
	}

	// ── S5: deterministic analysis ───────────────────────────────────────────
	findings = analyze.RunAll(p.Analyzers, d, rules, evidence)

	// ── S6: evidence gates (hard negatives) ──────────────────────────────────
	if res := gates.RunEvidenceGate(findings, evidence); !res.Passed {
		coverage = gates.ComputeCoverage(rules, findings, evidence)
		v.Verdict = research.VerdictRejected
		v.DecidedBy = res.Gate
		v.Reasons = append(v.Reasons, res.Reasons...)
		return finalize(nil)
	}

	// ── S7: reflection loop — a gap earns one targeted retry, never an
	//        immediate rejection ──────────────────────────────────────────────
	coverage = gates.ComputeCoverage(rules, findings, evidence)
	gaps := gates.Gaps(rules, coverage)
	for round := 0; round < cfg.MaxReflectionRounds && len(gaps) > 0 && ctx.Err() == nil; round++ {
		gapTasks := planner.PlanGaps(d, rules, gaps, cfg.MaxTasksPerCompany)
		if len(gapTasks) == 0 {
			break
		}
		if m := e.Metrics(); m != nil {
			m.AddCounts(len(gapTasks), 0, 0, 0)
			m.ReflectionRounds++
		}
		gapOutcome := p.Executor.Execute(ctx, d, gapTasks, budget, seen)
		evidence = append(evidence, gapOutcome.Evidence...)
		if m := e.Metrics(); m != nil {
			m.AddCounts(0, gapOutcome.Executed, len(gapOutcome.Evidence), gapOutcome.CacheHits)
		}
		findings = analyze.RunAll(p.Analyzers, d, rules, evidence)
		coverage = gates.ComputeCoverage(rules, findings, evidence)
		gaps = gates.Gaps(rules, coverage)
	}

	// Re-check hard negatives on reflection evidence.
	if res := gates.RunEvidenceGate(findings, evidence); !res.Passed {
		v.Verdict = research.VerdictRejected
		v.DecidedBy = res.Gate
		v.Reasons = append(v.Reasons, res.Reasons...)
		return finalize(nil)
	}

	// ── S8: coverage gate — absence of evidence favors rejection ────────────
	if res := gates.RunCoverageGate(rules, coverage); !res.Passed {
		if cfg.Strictness == research.StrictnessHigh {
			v.Verdict = research.VerdictRejected
		} else {
			v.Verdict = research.VerdictInsufficient
		}
		v.DecidedBy = res.Gate
		v.Reasons = append(v.Reasons, res.Reasons...)
		return finalize(nil)
	}

	// ── S9: investment-committee verdict (the only per-company LLM call) ────
	release, ok := e.AcquireLLM(ctx)
	if !ok {
		v.Verdict = research.VerdictInsufficient
		v.DecidedBy = "llm_budget"
		v.Reasons = append(v.Reasons, research.Reason{
			Code:      "llm_budget_exhausted",
			Statement: "The per-run LLM call ceiling was reached before this company could be assessed",
		})
		return finalize(nil)
	}
	topEvidence := verdict.RankEvidence(evidence, committeeEvidenceBudget)
	assessment, err := p.Arbiter.Assess(ctx, d, *in.Plan, findings, topEvidence)
	release()
	if err != nil {
		// No error path may produce an approval.
		v.Verdict = research.VerdictInsufficient
		v.DecidedBy = "committee"
		v.Reasons = append(v.Reasons, research.Reason{
			Code:      "llm_unavailable",
			Statement: "Committee assessment failed: " + err.Error(),
		})
		return finalize(nil)
	}
	if m := e.Metrics(); m != nil {
		m.RecordLLM(assessment.Usage.InputTokens, assessment.Usage.OutputTokens, assessment.Usage.EstimatedCost)
	}

	// ── S10: citation verification + approval contract ──────────────────────
	verified := verdict.Verify(assessment, evidence)
	contractReasons := verdict.CheckContract(verified, evidence, coverage, cfg.Contract)
	if len(contractReasons) > 0 {
		v.Verdict = research.VerdictRejected
		v.DecidedBy = "citation_verification"
		if verified.Recommendation != "APPROVE" {
			v.DecidedBy = "committee"
		}
		v.Reasons = append(v.Reasons, contractReasons...)
		for _, arg := range verified.RejectionArguments {
			v.Reasons = append(v.Reasons, research.Reason{
				Code:        "committee_rejection_argument",
				Statement:   arg.Statement,
				EvidenceIDs: arg.EvidenceIDs,
			})
		}
		return finalize(verified)
	}

	// ── S11: approval — the rare outcome, earned through the contract ───────
	v.Verdict = research.VerdictApproved
	v.DecidedBy = "approval_contract"
	if verified.ApprovalArgument != nil {
		v.Reasons = append(v.Reasons, research.Reason{
			Code:        "approval_contract_met",
			Statement:   verified.ApprovalArgument.Statement,
			EvidenceIDs: verified.ApprovalArgument.EvidenceIDs,
		})
	}
	return finalize(verified)
}
