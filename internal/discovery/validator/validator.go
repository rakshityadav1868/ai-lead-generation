package validator

import (
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualifier"
)

// Validate checks that the final list of qualified companies meets all output requirements.
func Validate(companies []qualifier.QualifiedCompany) error {
	seenDomains := make(map[string]bool)

	for i, c := range companies {
		if c.Name == "" {
			return fmt.Errorf("company at index %d has no name", i)
		}

		if c.Website == "" {
			return fmt.Errorf("company %q has no website URL", c.Name)
		}

		domain := cleanDomain(c.Website)
		if domain == "" {
			return fmt.Errorf("company %q has invalid website URL: %q", c.Name, c.Website)
		}

		if seenDomains[domain] {
			return fmt.Errorf("duplicate company domain found: %q for company %q", domain, c.Name)
		}
		seenDomains[domain] = true

		if c.Qualification.OpportunityScore < 0 || c.Qualification.OpportunityScore > 100 {
			return fmt.Errorf("company %q has out-of-bounds opportunity score: %d", c.Name, c.Qualification.OpportunityScore)
		}

		if c.Qualification.CandidateConfidence < 0 || c.Qualification.CandidateConfidence > 100 {
			return fmt.Errorf("company %q has out-of-bounds candidate confidence score: %d", c.Name, c.Qualification.CandidateConfidence)
		}

		if c.Qualification.Priority == qualifier.PriorityReject {
			return fmt.Errorf("company %q was selected despite being marked REJECT", c.Name)
		}

		if c.Qualification.Status != "QUEUED_FOR_RESEARCH" && c.Qualification.Status != "RESEARCH_REQUIRED" && c.Qualification.Status != "RESEARCH_PENDING" && c.Qualification.Status != "QUALIFIED" {
			return fmt.Errorf("company %q has invalid lifecycle status: %q", c.Name, c.Qualification.Status)
		}

		if c.Qualification.QualificationVersion != "v1.0" && c.Qualification.QualificationVersion != "v1.1" {
			return fmt.Errorf("company %q has invalid qualification version: %q", c.Name, c.Qualification.QualificationVersion)
		}

		if c.Qualification.Classification.CandidateType == "" {
			return fmt.Errorf("company %q has empty candidate type classification", c.Name)
		}

		if c.Qualification.Classification.ClassificationConfidence < 0 || c.Qualification.Classification.ClassificationConfidence > 100 {
			return fmt.Errorf("company %q has out-of-bounds classification confidence: %d", c.Name, c.Qualification.Classification.ClassificationConfidence)
		}

		if c.Qualification.PrimaryIndustry == "" {
			return fmt.Errorf("company %q has empty primary industry taxonomy", c.Name)
		}

		diff := c.Qualification.ResearchDifficulty
		if diff != "EASY" && diff != "MEDIUM" && diff != "HARD" {
			return fmt.Errorf("company %q has invalid research difficulty level: %q", c.Name, diff)
		}

		breakdownSum := c.Qualification.ScoreBreakdown.IndustryMatch +
			c.Qualification.ScoreBreakdown.ICPMatch +
			c.Qualification.ScoreBreakdown.CapabilityMatch +
			c.Qualification.ScoreBreakdown.BuyingTriggerMatch +
			c.Qualification.ScoreBreakdown.TechnologyMatch +
			c.Qualification.ScoreBreakdown.MetadataQuality +
			c.Qualification.ScoreBreakdown.ProviderConfidence +
			c.Qualification.ScoreBreakdown.CompetitorPenalty +
			c.Qualification.ScoreBreakdown.NegativeTargetPenalty
		clampedSum := breakdownSum
		if clampedSum < 0 {
			clampedSum = 0
		}
		if clampedSum > 100 {
			clampedSum = 100
		}
		if c.Qualification.OpportunityScore != clampedSum {
			return fmt.Errorf("company %q opportunity score (%d) does not match sum of breakdown components (%d)", c.Name, c.Qualification.OpportunityScore, clampedSum)
		}

		if c.ResearchPriority <= 0 {
			return fmt.Errorf("company %q has invalid research priority sequence: %d", c.Name, c.ResearchPriority)
		}
	}

	return nil
}

func cleanDomain(webURL string) string {
	s := strings.ToLower(webURL)
	if idx := strings.Index(s, "://"); idx >= 0 {
		s = s[idx+3:]
	}
	if idx := strings.Index(s, "/"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimPrefix(s, "www.")
	return s
}
