package qualify

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// LoadReports reads every persisted research report from dir and keeps the
// most recent report per company (reports accumulate across runs and ICP
// hashes; only the latest verdict stands).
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

// Run ranks research survivors. APPROVED companies become scored
// opportunities; INSUFFICIENT_EVIDENCE companies enter the re-research queue
// with their coverage gaps; REJECTED and ERRORED companies are counted and
// excluded. The whole pass is deterministic — same inputs, same output.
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

	// P1/P2 go straight to contact discovery; P3 approvals are real but weak —
	// a human decides whether they are worth contact-discovery spend.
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
