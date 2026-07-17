// Package gates implements the deterministic rejection gates of the research
// funnel. Gates are pure functions: dossier + RuleSet + findings in, verdict
// out. They are the cheapest and most trusted layer of the engine.
package gates

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/icprules"
)

// Result is a gate outcome. Passed=false carries the reasons for rejection.
type Result struct {
	Gate    string
	Passed  bool
	Reasons []research.Reason
}

// pass returns a passing result.
func pass(gate string) Result { return Result{Gate: gate, Passed: true} }

// ─── S1: Static gates (metadata only, zero network) ─────────────────────────

// RunStaticGates evaluates the RuleSet against discovery metadata. Unknown
// fields never pass or fail here - they surface later as coverage gaps.
func RunStaticGates(d research.CompanyDossier, rules *icprules.RuleSet) []Result {
	return []Result{
		employeeGate(d, rules),
		geographyGate(d, rules),
		industryGate(d, rules),
		businessModelGate(d, rules),
		negativeKeywordGate(d, rules),
	}
}

func employeeGate(d research.CompanyDossier, rules *icprules.RuleSet) Result {
	const gate = "static_employee_range"
	matches, known := rules.MatchesEmployeeRanges(d.EmployeeCount)
	if !known || matches {
		return pass(gate)
	}
	return Result{Gate: gate, Passed: false, Reasons: []research.Reason{{
		Code:      "employee_range_mismatch",
		Statement: "Employee count " + d.EmployeeCount + " is outside every ICP range",
		ICPField:  "customer_understanding.employee_sizes",
	}}}
}

func geographyGate(d research.CompanyDossier, rules *icprules.RuleSet) Result {
	const gate = "static_geography"
	location := d.Location
	if strings.TrimSpace(location) == "" {
		location = d.About // weaker fallback; often carries HQ
	}
	blocked, blockedBy, allowed, known := rules.Geographies.Evaluate(location)
	if blocked {
		return Result{Gate: gate, Passed: false, Reasons: []research.Reason{{
			Code:      "geography_excluded",
			Statement: "Location matches excluded geography keyword: " + blockedBy,
			ICPField:  "customer_understanding.geographies",
		}}}
	}
	if known && !allowed && strings.TrimSpace(d.Location) != "" {
		return Result{Gate: gate, Passed: false, Reasons: []research.Reason{{
			Code:      "geography_mismatch",
			Statement: "Location " + d.Location + " matches no ICP geography",
			ICPField:  "customer_understanding.geographies",
		}}}
	}
	return pass(gate)
}

func industryGate(d research.CompanyDossier, rules *icprules.RuleSet) Result {
	const gate = "static_industry"
	text := d.Industry + " " + strings.Join(d.Specialities, " ")
	blocked, blockedBy, _, _ := rules.Industries.Evaluate(text)
	if blocked {
		return Result{Gate: gate, Passed: false, Reasons: []research.Reason{{
			Code:      "industry_excluded",
			Statement: "Industry matches excluded keyword: " + blockedBy,
			ICPField:  "discovery_dimensions.industries",
		}}}
	}
	// Note: no allow-mismatch rejection here - LinkedIn industry labels are
	// noisy; the evidence gates verify industry from real evidence instead.
	return pass(gate)
}

func businessModelGate(d research.CompanyDossier, rules *icprules.RuleSet) Result {
	const gate = "static_business_model"
	text := strings.Join([]string{d.CompanyType, d.About, d.Description}, " ")
	blocked, blockedBy, _, _ := rules.BusinessModels.Evaluate(text)
	if blocked {
		return Result{Gate: gate, Passed: false, Reasons: []research.Reason{{
			Code:      "business_model_excluded",
			Statement: "Company description matches excluded business model: " + blockedBy,
			ICPField:  "business_understanding.model",
		}}}
	}
	return pass(gate)
}

func negativeKeywordGate(d research.CompanyDossier, rules *icprules.RuleSet) Result {
	const gate = "static_negative_target"
	text := strings.Join([]string{d.Name, d.Industry, d.CompanyType, d.About, d.Description}, " ")
	if kw, hit := icprules.MatchKeywords(text, rules.NegativeKeywords); hit {
		return Result{Gate: gate, Passed: false, Reasons: []research.Reason{{
			Code:      "negative_target_match",
			Statement: "Company matches negative target: " + kw,
			ICPField:  "market_graph.negative_targets",
		}}}
	}
	return pass(gate)
}

// ─── S6: Evidence gates (post-analysis) ──────────────────────────────────────

// hardDimensions are dimensions where a well-sourced refutation is fatal.
var hardDimensions = map[research.Dimension]bool{
	research.DimBusinessModel: true,
	research.DimGeography:     true,
	research.DimScale:         true,
}

// RunEvidenceGate rejects when a refuting finding on a hard dimension is
// backed by Tier-1 or Tier-2 evidence (or by verified discovery metadata,
// which has no evidence IDs but came from the scale analyzer's parse).
func RunEvidenceGate(findings []research.Finding, ev []research.EvidenceRecord) Result {
	const gate = "evidence_hard_negative"
	tierOf := indexTiers(ev)
	var reasons []research.Reason
	for _, f := range findings {
		if f.Polarity != research.PolarityRefutes || !hardDimensions[f.Dimension] {
			continue
		}
		if len(f.EvidenceIDs) == 0 || hasStrongEvidence(f.EvidenceIDs, tierOf) {
			reasons = append(reasons, research.Reason{
				Code:        "hard_negative_" + string(f.Dimension),
				Statement:   f.Statement,
				EvidenceIDs: f.EvidenceIDs,
			})
		}
	}
	if len(reasons) > 0 {
		return Result{Gate: gate, Passed: false, Reasons: reasons}
	}
	return pass(gate)
}

func indexTiers(ev []research.EvidenceRecord) map[string]research.Tier {
	m := make(map[string]research.Tier, len(ev))
	for _, rec := range ev {
		m[rec.ID] = rec.Tier
	}
	return m
}

func hasStrongEvidence(evidenceIDs []string, tierOf map[string]research.Tier) bool {
	for _, id := range evidenceIDs {
		if t, ok := tierOf[id]; ok && (t == research.Tier1 || t == research.Tier2) {
			return true
		}
	}
	return false
}

// ─── S8: Coverage gate ───────────────────────────────────────────────────────

// ComputeCoverage scores each required dimension by the best tier of evidence
// supporting it (quality over count): Tier1 → 1.0, Tier2 → 0.7, Tier3 → 0.4,
// nothing → 0.
func ComputeCoverage(rules *icprules.RuleSet, findings []research.Finding, ev []research.EvidenceRecord) map[research.Dimension]float64 {
	tierOf := indexTiers(ev)
	coverage := make(map[research.Dimension]float64)
	for _, dim := range rules.RequiredDimensions {
		coverage[research.Dimension(dim)] = 0
	}

	// Unrestricted dimensions are implicitly covered (Not Applicable constraints)
	if len(rules.Geographies.Allow) == 0 {
		coverage[research.DimGeography] = 1.0
	}
	if len(rules.Industries.Allow) == 0 {
		coverage[research.DimIndustry] = 1.0
	}
	if len(rules.BusinessModels.Allow) == 0 {
		coverage[research.DimBusinessModel] = 1.0
	}

	for _, f := range findings {
		if f.Polarity == research.PolarityRefutes {
			continue // refutations do not cover a dimension, they attack it
		}
		score := 0.4 // finding without resolvable evidence (metadata-derived) counts as weak
		best := research.Tier(0)
		for _, id := range f.EvidenceIDs {
			if t, ok := tierOf[id]; ok && (best == 0 || t < best) {
				best = t
			}
		}
		if best != 0 {
			score = best.Weight()
		}
		if score > coverage[f.Dimension] {
			coverage[f.Dimension] = score
		}
	}
	return coverage
}

// Gaps returns required dimensions with zero evidence coverage.
func Gaps(rules *icprules.RuleSet, coverage map[research.Dimension]float64) []research.Dimension {
	var gaps []research.Dimension
	for _, dim := range rules.RequiredDimensions {
		if coverage[research.Dimension(dim)] == 0 {
			gaps = append(gaps, research.Dimension(dim))
		}
	}
	return gaps
}

var hardRequiredDimensions = map[research.Dimension]bool{
	research.DimBusinessModel: true,
	research.DimIndustry:      true,
	research.DimScale:         true,
	research.DimGeography:      true,
	research.DimIdentity:       true,
}

// RunCoverageGate finalizes the absence-of-evidence rule AFTER the reflection
// retry: still-uncovered required dimensions block approval.
func RunCoverageGate(rules *icprules.RuleSet, coverage map[research.Dimension]float64) Result {
	const gate = "coverage"
	gaps := Gaps(rules, coverage)
	var fatalGaps []research.Dimension
	for _, g := range gaps {
		if hardRequiredDimensions[g] {
			fatalGaps = append(fatalGaps, g)
		}
	}
	if len(fatalGaps) == 0 {
		return pass(gate)
	}
	reasons := make([]research.Reason, 0, len(fatalGaps))
	for _, g := range fatalGaps {
		reasons = append(reasons, research.Reason{
			Code:      "uncovered_dimension_" + string(g),
			Statement: "No evidence found for required dimension '" + string(g) + "' after targeted retry",
		})
	}
	return Result{Gate: gate, Passed: false, Reasons: reasons}
}
