package adaptive

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
)

type CoverageSummary struct {
	CoveredIndustries    []string `json:"covered_industries"`
	MissingIndustries    []string `json:"missing_industries"`
	CoveredTechnologies  []string `json:"covered_technologies"`
	MissingTechnologies  []string `json:"missing_technologies"`
	CoveredRegions       []string `json:"covered_regions"`
	MissingRegions       []string `json:"missing_regions"`
	CoveredSignals       []string `json:"covered_signals"`
	MissingSignals       []string `json:"missing_signals"`

	// Counters / Totals
	TotalIndustries    int `json:"total_industries"`
	ActiveIndustries   int `json:"active_industries"`
	TotalTechnologies  int `json:"total_technologies"`
	ActiveTechnologies int `json:"active_technologies"`
	TotalRegions       int `json:"total_regions"`
	ActiveRegions      int `json:"active_regions"`
	TotalSignals       int `json:"total_signals"`
	ActiveSignals      int `json:"active_signals"`
}

type CoverageAnalyzer struct{}

func NewCoverageAnalyzer() *CoverageAnalyzer {
	return &CoverageAnalyzer{}
}

func (ca *CoverageAnalyzer) Analyze(companies []merge.CandidateCompany, plan *types.PlannerStrategy) *CoverageSummary {
	summary := &CoverageSummary{}

	if plan == nil {
		return summary
	}

	// 1. Industries
	for _, targetInd := range plan.DiscoveryDimensions.Industries {
		targetInd = strings.TrimSpace(targetInd)
		if targetInd == "" {
			continue
		}
		summary.TotalIndustries++
		matched := false
		for _, c := range companies {
			if stringContainsNormalized(c.Industry, targetInd) ||
				stringContainsNormalized(strings.Join(c.Specialities, " "), targetInd) ||
				stringContainsNormalized(c.About, targetInd) ||
				stringContainsNormalized(c.Description, targetInd) {
				matched = true
				break
			}
		}
		if matched {
			summary.CoveredIndustries = append(summary.CoveredIndustries, targetInd)
		} else {
			summary.MissingIndustries = append(summary.MissingIndustries, targetInd)
		}
	}
	summary.ActiveIndustries = len(summary.CoveredIndustries)

	// 2. Technologies
	for _, targetTech := range plan.DiscoveryDimensions.Technologies {
		targetTech = strings.TrimSpace(targetTech)
		if targetTech == "" {
			continue
		}
		summary.TotalTechnologies++
		matched := false
		for _, c := range companies {
			if stringContainsNormalized(strings.Join(c.Specialities, " "), targetTech) ||
				stringContainsNormalized(c.About, targetTech) ||
				stringContainsNormalized(c.Description, targetTech) ||
				stringContainsNormalized(strings.Join(c.Signals, " "), targetTech) {
				matched = true
				break
			}
		}
		if matched {
			summary.CoveredTechnologies = append(summary.CoveredTechnologies, targetTech)
		} else {
			summary.MissingTechnologies = append(summary.MissingTechnologies, targetTech)
		}
	}
	summary.ActiveTechnologies = len(summary.CoveredTechnologies)

	// 3. Regions
	var targetRegions []string
	if plan.CustomerUnderstanding.Geographies != "" {
		for _, g := range strings.Split(plan.CustomerUnderstanding.Geographies, ",") {
			g = strings.TrimSpace(g)
			if g != "" {
				targetRegions = append(targetRegions, g)
			}
		}
	}
	for _, targetReg := range targetRegions {
		summary.TotalRegions++
		matched := false
		for _, c := range companies {
			if stringContainsNormalized(c.Location, targetReg) ||
				stringContainsNormalized(c.Headquarters, targetReg) ||
				stringContainsNormalized(c.About, targetReg) {
				matched = true
				break
			}
		}
		if matched {
			summary.CoveredRegions = append(summary.CoveredRegions, targetReg)
		} else {
			summary.MissingRegions = append(summary.MissingRegions, targetReg)
		}
	}
	summary.ActiveRegions = len(summary.CoveredRegions)

	// 4. Signals (Combining PainPoints, Competitors, AlternativeProducts, Integrations)
	var targetSignals []string
	targetSignals = append(targetSignals, plan.DiscoveryDimensions.PainPoints...)
	targetSignals = append(targetSignals, plan.DiscoveryDimensions.Competitors...)
	targetSignals = append(targetSignals, plan.DiscoveryDimensions.AlternativeProducts...)
	targetSignals = append(targetSignals, plan.DiscoveryDimensions.Integrations...)

	seenSignals := make(map[string]bool)
	for _, ts := range targetSignals {
		ts = strings.TrimSpace(ts)
		if ts == "" || seenSignals[strings.ToLower(ts)] {
			continue
		}
		seenSignals[strings.ToLower(ts)] = true

		summary.TotalSignals++
		matched := false
		for _, c := range companies {
			if stringContainsNormalized(strings.Join(c.Signals, " "), ts) ||
				stringContainsNormalized(c.About, ts) ||
				stringContainsNormalized(c.Description, ts) ||
				stringContainsNormalized(strings.Join(c.Specialities, " "), ts) {
				matched = true
				break
			}
		}
		if matched {
			summary.CoveredSignals = append(summary.CoveredSignals, ts)
		} else {
			summary.MissingSignals = append(summary.MissingSignals, ts)
		}
	}
	summary.ActiveSignals = len(summary.CoveredSignals)

	return summary
}

func stringContainsNormalized(s, substr string) bool {
	return strings.Contains(strings.ToLower(s), strings.ToLower(substr))
}
