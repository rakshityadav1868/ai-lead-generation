package scorer

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/deduplicator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/planner"
)

type ScoredCompany struct {
	deduplicator.DeduplicatedCompany
	Score       int      `json:"discovery_score"`
	WhySelected []string `json:"why_selected"`
}

// ScoreCompany computes a deterministic discovery score and compiles selection reasons.
func ScoreCompany(c deduplicator.DeduplicatedCompany, profile planner.ResearchProfile) ScoredCompany {
	score := 0
	var reasons []string

	// 1. Provider Diversity (up to 30 pts)
	pCount := len(c.Providers)
	if pCount >= 3 {
		score += 30
		reasons = append(reasons, "High provider diversity")
	} else if pCount == 2 {
		score += 20
		reasons = append(reasons, "Found across multiple providers")
	} else {
		score += 10
	}

	// 2. Keyword/Description Match (up to 25 pts)
	descLower := strings.ToLower(c.Description)
	kwMatches := []string{}
	for _, kw := range profile.Keywords {
		if kw != "" && strings.Contains(descLower, strings.ToLower(kw)) {
			kwMatches = append(kwMatches, kw)
		}
	}
	if len(kwMatches) > 0 {
		kwPoints := len(kwMatches) * 5
		if kwPoints > 25 {
			kwPoints = 25
		}
		score += kwPoints
		reasons = append(reasons, "Description matches GTM keywords: "+strings.Join(kwMatches, ", "))
	}

	// 3. Industry Match (up to 15 pts)
	indLower := strings.ToLower(c.Industry)
	industryMatched := false
	for _, ind := range profile.PrimaryIndustries {
		if ind != "" && strings.Contains(indLower, strings.ToLower(ind)) {
			score += 15
			reasons = append(reasons, "Primary industry match: "+c.Industry)
			industryMatched = true
			break
		}
	}
	if !industryMatched {
		for _, ind := range profile.SecondaryIndustries {
			if ind != "" && strings.Contains(indLower, strings.ToLower(ind)) {
				score += 8
				reasons = append(reasons, "Secondary industry match: "+c.Industry)
				break
			}
		}
	}

	// 4. Employee Size Match (up to 10 pts)
	empLower := strings.ToLower(c.Employees)
	for _, emp := range profile.EmployeeSizeRanges {
		if emp != "" && (strings.Contains(empLower, strings.ToLower(emp)) || strings.Contains(strings.ToLower(emp), empLower)) {
			score += 10
			reasons = append(reasons, "Target company size: "+c.Employees)
			break
		}
	}

	// 5. Funding Match (up to 10 pts)
	fundLower := strings.ToLower(c.Funding)
	fundingMatched := false
	// Crunchbase & YC are heavily weighted on funding rounds if they match standard GTM buying triggers
	for _, trigger := range profile.BuyingTriggerHints {
		if strings.Contains(strings.ToLower(trigger), "funding") || strings.Contains(strings.ToLower(trigger), "series") || strings.Contains(strings.ToLower(trigger), "seed") {
			if fundLower != "" && fundLower != "pre-seed" {
				score += 10
				reasons = append(reasons, "Target funding stage: "+c.Funding)
				fundingMatched = true
				break
			}
		}
	}
	if !fundingMatched && fundLower != "" {
		score += 5
	}

	// 6. Region Match (up to 5 pts)
	locLower := strings.ToLower(c.Location)
	for _, reg := range profile.Regions {
		if reg != "" && (strings.Contains(locLower, strings.ToLower(reg)) || strings.Contains(strings.ToLower(reg), locLower)) {
			score += 5
			reasons = append(reasons, "Target region match: "+c.Location)
			break
		}
	}

	// 7. Provider Confidence (up to 15 pts)
	if c.Confidence >= 0.90 {
		score += 15
		reasons = append(reasons, "Strong source confidence")
	} else if c.Confidence >= 0.80 {
		score += 10
	} else {
		score += 5
	}

	// 8. Technology/Business Model Match (up to 10 pts)
	techMatches := 0
	for _, tech := range profile.Technologies {
		if tech != "" && strings.Contains(descLower, strings.ToLower(tech)) {
			techMatches++
		}
	}
	for _, bm := range profile.BusinessModels {
		if bm != "" && strings.Contains(descLower, strings.ToLower(bm)) {
			techMatches++
		}
	}
	if techMatches > 0 {
		bmPoints := techMatches * 5
		if bmPoints > 10 {
			bmPoints = 10
		}
		score += bmPoints
		reasons = append(reasons, "Aligned business model / tech stacks")
	}

	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}

	// Ensure there is at least one selection reason
	if len(reasons) == 0 {
		reasons = append(reasons, "Valid business metadata")
	}

	return ScoredCompany{
		DeduplicatedCompany: c,
		Score:               score,
		WhySelected:         reasons,
	}
}
