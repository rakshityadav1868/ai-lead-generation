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

const qualificationSystemPrompt = `You are a Lead Qualification Engine.
Your job is to determine whether an enriched company profile matches the Ideal Customer Profile (ICP).

You must NOT do any web crawling or searching. Only use the provided company profile details.

You will receive:
1. Ideal Customer Profile (ICP)
2. Enriched Company Profile

Compare the company against the ICP:
- Employee size
- Geography
- Industry
- Business Model
- Technology fit
- Buying Signals
- Competitor Detection
- Website Liveness
- ICP Match

Your output MUST be a single, valid JSON object with this exact schema:
{
  "decision": "HOT_LEAD | QUALIFIED | LOW_PRIORITY | REJECT",
  "confidence": 0-100,
  "reason": "Detailed reasoning for your decision",
  "positive_signals": ["list of positive signals found"],
  "negative_signals": ["list of negative signals/disqualifiers found"]
}

Only return raw JSON. Do NOT wrap output in markdown code blocks.`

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

		var decision LLMDecision
		if err := json.Unmarshal([]byte(content), &decision); err != nil {
			return nil, fmt.Errorf("failed parsing qualification JSON for company %s: %w, content: %q", n.CanonicalName, err, content)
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
