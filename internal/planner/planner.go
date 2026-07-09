package planner

import (
	"context"
	"crypto/rand"
	"fmt"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
)

// Planner is the strategy engine. It is safe for concurrent use: Plan does not
// mutate the Planner. A nil provider (or Config.UseLLM == false) yields a fully
// deterministic planner.
type Planner struct {
	provider llm.Provider
	cfg      Config
}

// Metrics reports what happened during planning — useful for observability and
// cost tracking, kept separate from the plan itself.
type Metrics struct {
	Duration    time.Duration  `json:"duration"`
	UsedLLM     bool           `json:"used_llm"`
	LLMFailed   bool           `json:"llm_failed"`
	TokenUsage  llm.TokenUsage `json:"token_usage"`
	QueryCount  int            `json:"query_count"`
	SignalCount int            `json:"signal_count"`
	RuleCount   int            `json:"rule_count"`
	HintCount   int            `json:"hint_count"`
}

// New creates a Planner. Pass a nil provider for deterministic-only planning.
func New(provider llm.Provider, cfg Config) *Planner {
	// Guard against unusable budgets.
	if cfg.MaxCompanies <= 0 {
		cfg.MaxCompanies = DefaultConfig().MaxCompanies
	}
	if cfg.MaxContacts <= 0 {
		cfg.MaxContacts = DefaultConfig().MaxContacts
	}
	if cfg.MaxQueries <= 0 {
		cfg.MaxQueries = DefaultConfig().MaxQueries
	}
	if cfg.MaxQueriesPerSource <= 0 {
		cfg.MaxQueriesPerSource = DefaultConfig().MaxQueriesPerSource
	}
	return &Planner{provider: provider, cfg: cfg}
}

// Plan converts a BusinessProfile and CampaignConfig into a LeadSearchPlan.
//
// It first assembles the deterministic skeleton (regions, industries, sizes,
// roles, weighted signals, exclusions, filters, budgets, base rules/hints),
// then — if enabled — enriches it with LLM-synthesized queries, extra rules,
// hints, and a strategy narrative. If the LLM is unavailable or fails, it falls
// back to deterministic query generation and records a warning, so a usable
// plan is always returned.
func (p *Planner) Plan(ctx context.Context, profile *business.BusinessProfile, cfg *campaign.CampaignConfig) (*LeadSearchPlan, *Metrics, error) {
	start := time.Now()

	if profile == nil {
		return nil, nil, fmt.Errorf("planner: business profile is nil")
	}
	if cfg == nil {
		return nil, nil, fmt.Errorf("planner: campaign config is nil")
	}

	metrics := &Metrics{}

	// 1. Deterministic skeleton.
	plan := p.assembleDeterministic(profile, cfg)
	plan.PlanID = newPlanID()
	plan.GeneratedAt = time.Now().UTC()

	// 2. LLM synthesis (optional, best-effort).
	useLLM := p.cfg.UseLLM && p.provider != nil
	if useLLM {
		metrics.UsedLLM = true
		res, usage, err := p.synthesize(ctx, profile, cfg, plan)
		if err != nil {
			metrics.LLMFailed = true
			plan.Warnings = append(plan.Warnings, "LLM synthesis failed; used deterministic query fallback: "+err.Error())
			plan.Generator = "deterministic"
			plan.SearchQueries = fallbackQueries(plan, cfg)
			plan.Strategy = baseStrategy(plan)
		} else {
			metrics.TokenUsage = usage
			plan.Generator = "llm"
			p.mergeLLM(plan, cfg, res)
		}
	} else {
		plan.Generator = "deterministic"
		plan.SearchQueries = fallbackQueries(plan, cfg)
		plan.Strategy = baseStrategy(plan)
	}

	// 3. Normalize, dedupe, enforce caps, validate.
	p.finalize(plan, cfg)
	if err := validatePlan(plan); err != nil {
		return nil, nil, fmt.Errorf("planner: %w", err)
	}

	metrics.Duration = time.Since(start)
	metrics.QueryCount = len(plan.SearchQueries)
	metrics.SignalCount = len(plan.BuyingSignals)
	metrics.RuleCount = len(plan.PrioritizationRules)
	metrics.HintCount = len(plan.QualificationHints)
	return plan, metrics, nil
}

// synthesize runs the single LLM call and parses the result.
func (p *Planner) synthesize(ctx context.Context, profile *business.BusinessProfile, cfg *campaign.CampaignConfig, plan *LeadSearchPlan) (*llmResult, llm.TokenUsage, error) {
	userPrompt := buildUserPrompt(profile, cfg, plan)

	resp, err := p.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: plannerSystemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    p.cfg.MaxTokens,
		Temperature:  p.cfg.Temperature,
	})
	if err != nil {
		return nil, llm.TokenUsage{}, fmt.Errorf("LLM complete: %w", err)
	}

	res, err := parseLLMResult(resp.Content)
	if err != nil {
		return nil, resp.Usage, fmt.Errorf("parse: %w", err)
	}
	return res, resp.Usage, nil
}

// mergeLLM folds the LLM artifacts into the deterministic plan. Deterministic
// base rules/hints are kept; the LLM's are additive. Queries come from the LLM,
// with a deterministic backfill if the model returned too few.
func (p *Planner) mergeLLM(plan *LeadSearchPlan, cfg *campaign.CampaignConfig, res *llmResult) {
	// Queries: take valid LLM queries; backfill deterministically if sparse.
	plan.SearchQueries = res.SearchQueries
	if len(plan.SearchQueries) < len(plan.SearchSources) {
		plan.SearchQueries = append(plan.SearchQueries, fallbackQueries(plan, cfg)...)
	}

	// Additive rules and hints.
	plan.PrioritizationRules = append(plan.PrioritizationRules, res.PrioritizationRules...)
	plan.QualificationHints = append(plan.QualificationHints, res.QualificationHints...)

	if res.Strategy != "" {
		plan.Strategy = res.Strategy
	} else {
		plan.Strategy = baseStrategy(plan)
	}
}

// newPlanID returns a random, URL-safe plan identifier (UUID v4).
func newPlanID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("plan-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
