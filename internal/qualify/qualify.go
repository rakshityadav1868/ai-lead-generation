package qualify

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// LoadReports reads every persisted research report from dir and keeps the
// most recent report per company.
func LoadReports(dir string) ([]research.ResearchReport, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("qualify: reading reports dir: %w", err)
	}

	latest := make(map[string]research.ResearchReport)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue
		}
		var r research.ResearchReport
		if err := json.Unmarshal(data, &r); err != nil || r.CompanyID == "" {
			continue
		}
		if prev, ok := latest[r.CompanyID]; !ok || r.Verdict.ResearchedAt.After(prev.Verdict.ResearchedAt) {
			latest[r.CompanyID] = r
		}
	}

	reports := make([]research.ResearchReport, 0, len(latest))
	for _, r := range latest {
		reports = append(reports, r)
	}
	// Deterministic input order regardless of directory listing.
	sort.Slice(reports, func(i, j int) bool { return reports[i].CompanyID < reports[j].CompanyID })
	return reports, nil
}

// Run ranks research survivors. APPROVED companies become scored opportunities.
func Run(cfg Config, reports []research.ResearchReport) *Result {
	start := time.Now()
	metrics := &Metrics{ReportsLoaded: len(reports)}

	var opportunities []Opportunity
	var reResearch []ReResearchItem

	for _, r := range reports {
		switch r.Verdict.Verdict {
		case research.VerdictApproved:
			metrics.Approved++
			opp := buildOpportunity(cfg, r)
			if cfg.MinScore > 0 && opp.Priority < cfg.MinScore {
				continue
			}
			opportunities = append(opportunities, opp)

		case research.VerdictInsufficient:
			metrics.Insufficient++
			reResearch = append(reResearch, buildReResearch(cfg, r))

		case research.VerdictErrored:
			metrics.Errored++

		default: // REJECTED
			metrics.Rejected++
		}
	}

	// Deterministic ranking: score desc, confidence desc, evidence desc, ID asc.
	sort.Slice(opportunities, func(i, j int) bool {
		a, b := opportunities[i], opportunities[j]
		if a.Priority != b.Priority {
			return a.Priority > b.Priority
		}
		if a.Confidence != b.Confidence {
			return a.Confidence > b.Confidence
		}
		if a.EvidenceCount != b.EvidenceCount {
			return a.EvidenceCount > b.EvidenceCount
		}
		return a.CompanyID < b.CompanyID
	})
	sort.Slice(reResearch, func(i, j int) bool { return reResearch[i].CompanyID < reResearch[j].CompanyID })

	metrics.Opportunities = len(opportunities)
	metrics.ReResearch = len(reResearch)
	for _, o := range opportunities {
		switch o.Tier {
		case TierP1:
			metrics.P1++
		case TierP2:
			metrics.P2++
		default:
			metrics.P3++
		}
	}
	metrics.Duration = time.Since(start)

	return &Result{
		Opportunities: opportunities,
		ReResearch:    reResearch,
		Metrics:       metrics,
		GeneratedAt:   time.Now().UTC(),
	}
}

// buildOpportunity scores one approved report and derives tier + next action.
func buildOpportunity(cfg Config, r research.ResearchReport) Opportunity {
	b := scoreReport(r)
	score := priorityScore(b, cfg.Weights)

	tier := TierP3
	switch {
	case score >= cfg.P1Threshold:
		tier = TierP1
	case score >= cfg.P2Threshold:
		tier = TierP2
	}

	action := ActionContactDiscovery
	if tier == TierP3 {
		action = ActionHumanReview
	}

	return Opportunity{
		CompanyID:       r.CompanyID,
		CompanyName:     r.CompanyName,
		Priority:        score,
		Tier:            tier,
		NextAction:      action,
		Confidence:      r.Verdict.Confidence,
		Reasoning:       reasoning(r, b),
		Breakdown:       b,
		EvidenceCount:   len(r.Evidence),
		BuyingSignals:   len(r.BuyingSignals),
		NegativeSignals: len(r.NegativeSignals),
		ICPHash:         r.Verdict.ICPHash,
		ResearchedAt:    r.Verdict.ResearchedAt,
	}
}

// buildReResearch derives the re-research queue entry with coverage gaps.
func buildReResearch(cfg Config, r research.ResearchReport) ReResearchItem {
	var gaps []research.Dimension
	for dim, v := range r.Coverage {
		if v < cfg.CoverageGapThreshold {
			gaps = append(gaps, dim)
		}
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i] < gaps[j] })

	reasons := []string{
		fmt.Sprintf("Research ended INSUFFICIENT_EVIDENCE (decided by %s)", r.Verdict.DecidedBy),
	}
	if len(gaps) > 0 {
		strs := make([]string, len(gaps))
		for i, g := range gaps {
			strs[i] = string(g)
		}
		reasons = append(reasons, fmt.Sprintf("Coverage gaps: %s", strings.Join(strs, ", ")))
	}
	if len(r.OpenQuestions) > 0 {
		reasons = append(reasons, fmt.Sprintf("Open questions: %s", strings.Join(r.OpenQuestions, " | ")))
	}

	return ReResearchItem{
		CompanyID:   r.CompanyID,
		CompanyName: r.CompanyName,
		NextAction:  ActionReResearch,
		Gaps:        gaps,
		Reasoning:   reasons,
		ICPHash:     r.Verdict.ICPHash,
	}
}

// Save persists the qualification result as a JSON artifact.
func Save(path string, result *Result) error {
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("qualify: creating output dir: %w", err)
	}
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return fmt.Errorf("qualify: marshaling result: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}

// ─── Phase 3 Graph Qualification Engine ──────────────────────────────────────

const qualificationSystemPrompt = `You are an AI Lead Qualification Engine.

Your job is to determine whether an enriched company matches the campaign's Ideal Customer Profile (ICP).

You must NOT browse the web.
Only use the provided campaign strategy and company profile.

The campaign strategy contains:
- Target industries
- Target company sizes
- Target geographies
- Business model fit
- Target technologies
- Buying signals
- Qualification hints
- Prioritization rules
- Decision maker roles
- Excluded company types
- Competitor definitions
- Disqualifiers

Evaluate the company across:

1. ICP Match
2. Industry Fit
3. Company Size Fit
4. Geography Fit
5. Business Model Fit
6. Technology Fit
7. Buying Signals
8. Growth Signals
9. Decision Maker Availability
10. Competitor Detection
11. Disqualifiers
12. Website / Company Validity

Important:

- Never infer competitors. Only use the provided competitors list inside qualification_rules.
- Never invent exclusions. Only use the provided excluded_companies or excluded_industries list inside qualification_rules.
- If a rule is absent (e.g. competitors, excluded_companies, or disqualifiers list is empty or missing), ignore that dimension completely instead of guessing.
- Do not hardcode product categories such as payment gateway, CRM, HR software, cybersecurity, etc.
- Every decision must be based only on the supplied campaign strategy.

Return exactly:

{
  "decision": "HOT_LEAD | QUALIFIED | LOW_PRIORITY | REJECT",
  "confidence": 0-100,
  "reason": "...",
  "positive_signals": [],
  "negative_signals": [],
  "missing_information": [],
  "risk_factors": []
}

Return ONLY valid JSON.`

type QualificationEngine struct {
	provider llm.Provider
}

func NewQualificationEngine(provider llm.Provider) *QualificationEngine {
	return &QualificationEngine{provider: provider}
}

type LLMDecision struct {
	Decision        string   `json:"decision"`
	Confidence      int      `json:"confidence"`
	Reason          string   `json:"reason"`
	PositiveSignals []string `json:"positive_signals"`
	NegativeSignals []string `json:"negative_signals"`
}

// RunQualification evaluates all candidate companies in the graph statically.
func (qe *QualificationEngine) RunQualification(ctx context.Context, g *graph.KnowledgeGraph, planner *ltypes.PlannerStrategy) (*Result, error) {
	start := time.Now()
	metrics := &Metrics{}

	var opportunities []Opportunity
	compNodes := g.GetNodesByType(graph.NodeTypeCandidateCompany)
	metrics.ReportsLoaded = len(compNodes)

	for _, n := range compNodes {
		// Build enriched company profile representation for the LLM
		compProfile := map[string]interface{}{
			"name":                  n.CanonicalName,
			"linkedin_url":          n.Value,
			"website":               n.Properties["website"],
			"about":                 n.Properties["about"],
			"description":           n.Properties["description"],
			"industry":              n.Properties["industry"],
			"employee_count":        n.Properties["employee_count"],
			"headquarters":          n.Properties["headquarters"],
			"geography":             n.Properties["location"],
			"business_model":        n.Properties["business_model"],
			"technologies":          n.Properties["technologies"],
			"buying_signals":        n.Properties["buying_signals"],
			"products":              n.Properties["products"],
			"services":              n.Properties["services"],
			"liveness":              n.Properties["liveness"],
			"extraction_confidence": n.Properties["extraction_confidence"],
		}

		// Deterministic checks before calling LLM
		isRejected := false
		rejectReason := ""

		if planner != nil {
			rules := planner.QualificationRules

			// 1. ExcludedCompanies check
			if matchesAny(n.CanonicalName, rules.ExcludedCompanies) {
				isRejected = true
				rejectReason = fmt.Sprintf("Company matches excluded company in campaign rules (%s)", n.CanonicalName)
			}

			// 2. Competitors check
			if !isRejected && matchesAny(n.CanonicalName, rules.Competitors) {
				isRejected = true
				rejectReason = fmt.Sprintf("Company matches classified competitor in campaign rules (%s)", n.CanonicalName)
			}

			// 3. ExcludedIndustries check
			industryVal := fmt.Sprintf("%v", n.Properties["industry"])
			if !isRejected && industryVal != "" && matchesAny(industryVal, rules.ExcludedIndustries) {
				isRejected = true
				rejectReason = fmt.Sprintf("Company industry %q matches excluded industry in campaign rules", industryVal)
			}

			// 4. MustHaveSignals check
			if !isRejected {
				for _, reqSig := range rules.MustHaveSignals {
					if reqSig != "" && !matchesSignal(compProfile, reqSig) {
						isRejected = true
						rejectReason = fmt.Sprintf("Required buying signal %q is missing from the company profile", reqSig)
						break
					}
				}
			}

			// 5. MustNotHaveSignals check
			if !isRejected {
				for _, forbiddenSig := range rules.MustNotHaveSignals {
					if forbiddenSig != "" && matchesSignal(compProfile, forbiddenSig) {
						isRejected = true
						rejectReason = fmt.Sprintf("Forbidden buying signal %q was detected on the company profile", forbiddenSig)
						break
					}
				}
			}
		}

		var decision LLMDecision
		if isRejected {
			decision = LLMDecision{
				Decision:        "REJECT",
				Confidence:      100,
				Reason:          rejectReason,
				PositiveSignals: []string{},
				NegativeSignals: []string{rejectReason},
			}
		} else {
			payload := struct {
				ICP     *ltypes.PlannerStrategy `json:"icp"`
				Company map[string]interface{}  `json:"company"`
			}{
				ICP:     planner,
				Company: compProfile,
			}

			payloadBytes, _ := json.Marshal(payload)

			resp, err := qe.provider.Complete(ctx, llm.CompletionRequest{
				SystemPrompt: qualificationSystemPrompt,
				UserPrompt:   string(payloadBytes),
				MaxTokens:    1500,
				Temperature:  0.1,
			})
			if err != nil {
				return nil, fmt.Errorf("failed LLM qualification for company %s: %w", n.CanonicalName, err)
			}

			content := strings.TrimSpace(resp.Content)
			content = strings.TrimPrefix(content, "```json")
			content = strings.TrimPrefix(content, "```")
			content = strings.TrimSuffix(content, "```")
			content = strings.TrimSpace(content)

			if err := json.Unmarshal([]byte(content), &decision); err != nil {
				return nil, fmt.Errorf("failed parsing qualification JSON for company %s: %w, content: %q", n.CanonicalName, err, content)
			}
		}

		// Calculate deterministic priority score and tier in Go
		priority := calculatePriorityScore(decision.Decision, len(decision.PositiveSignals), len(decision.NegativeSignals))
		tier := TierP3
		if priority >= 75 {
			tier = TierP1
		} else if priority >= 55 {
			tier = TierP2
		}

		nextAction := ActionContactDiscovery
		if tier == TierP3 {
			nextAction = ActionHumanReview
		}

		// Save decision properties back on the company graph node
		n.Properties["decision"] = decision.Decision
		n.Properties["qualification_score"] = fmt.Sprintf("%d", priority)
		n.Properties["confidence_score"] = fmt.Sprintf("%d", decision.Confidence)
		n.Properties["qualification_reason"] = decision.Reason
		n.Properties["positive_signals"] = strings.Join(decision.PositiveSignals, ",")
		n.Properties["negative_signals"] = strings.Join(decision.NegativeSignals, ",")

		// Record metrics
		switch decision.Decision {
		case "HOT_LEAD", "QUALIFIED":
			metrics.Approved++
		case "LOW_PRIORITY":
			metrics.Insufficient++
		case "REJECT":
			metrics.Rejected++
		default:
			metrics.Errored++
		}

		opp := Opportunity{
			CompanyID:       n.ID,
			CompanyName:     n.CanonicalName,
			Priority:        priority,
			Tier:            tier,
			NextAction:      nextAction,
			Confidence:      decision.Confidence,
			Reasoning:       []string{decision.Reason},
			EvidenceCount:   len(n.EvidenceIDs),
			BuyingSignals:   len(decision.PositiveSignals),
			NegativeSignals: len(decision.NegativeSignals),
			ResearchedAt:    time.Now().UTC(),
		}
		opportunities = append(opportunities, opp)
	}

	// Deterministic ranking: score desc, confidence desc, ID asc
	sort.Slice(opportunities, func(i, j int) bool {
		a, b := opportunities[i], opportunities[j]
		if a.Priority != b.Priority {
			return a.Priority > b.Priority
		}
		if a.Confidence != b.Confidence {
			return a.Confidence > b.Confidence
		}
		return a.CompanyID < b.CompanyID
	})

	metrics.Opportunities = len(opportunities)
	for _, o := range opportunities {
		switch o.Tier {
		case TierP1:
			metrics.P1++
		case TierP2:
			metrics.P2++
		default:
			metrics.P3++
		}
	}
	metrics.Duration = time.Since(start)

	return &Result{
		Opportunities: opportunities,
		Metrics:       metrics,
		GeneratedAt:   time.Now().UTC(),
	}, nil
}

func calculatePriorityScore(decision string, posCount, negCount int) int {
	score := 50 // baseline default
	switch decision {
	case "HOT_LEAD":
		score = 90
	case "QUALIFIED":
		score = 75
	case "LOW_PRIORITY":
		score = 40
	case "REJECT":
		score = 10
	}

	// Adjust by BuyingSignals (+3 each, max +15)
	buyingBonus := posCount * 3
	if buyingBonus > 15 {
		buyingBonus = 15
	}
	score += buyingBonus

	// Adjust by NegativeSignals (-5 each, max -20)
	negativePenalty := negCount * 5
	if negativePenalty > 20 {
		negativePenalty = 20
	}
	score -= negativePenalty

	if score < 0 {
		score = 0
	} else if score > 100 {
		score = 100
	}
	return score
}

func matchesAny(val string, list []string) bool {
	valLower := strings.ToLower(strings.TrimSpace(val))
	if valLower == "" {
		return false
	}
	for _, item := range list {
		itemLower := strings.ToLower(strings.TrimSpace(item))
		if itemLower == "" {
			continue
		}
		if valLower == itemLower || strings.Contains(valLower, itemLower) || strings.Contains(itemLower, valLower) {
			return true
		}
	}
	return false
}

func matchesSignal(cProfile map[string]interface{}, signal string) bool {
	sigLower := strings.ToLower(strings.TrimSpace(signal))
	if sigLower == "" {
		return false
	}
	
	if bs, ok := cProfile["buying_signals"].(string); ok && bs != "" {
		if strings.Contains(strings.ToLower(bs), sigLower) {
			return true
		}
	}
	if ab, ok := cProfile["about"].(string); ok && ab != "" {
		if strings.Contains(strings.ToLower(ab), sigLower) {
			return true
		}
	}
	if desc, ok := cProfile["description"].(string); ok && desc != "" {
		if strings.Contains(strings.ToLower(desc), sigLower) {
			return true
		}
	}
	return false
}
