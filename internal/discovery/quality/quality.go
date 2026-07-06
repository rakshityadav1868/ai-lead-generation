// Package quality provides deterministic data-quality primitives for the
// Discovery Engine's handoff to Research: metadata completeness, evidence-aware
// confidence, a blended candidate quality score, pre-graph validation
// (dedupe + invalid-entity rejection + quality threshold), and validation
// reports. Everything here is pure Go — no LLM, no network — so it is fully
// unit-testable and cheap to run over thousands of candidates.
package quality

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
)

func nonEmpty(s string) bool { return strings.TrimSpace(s) != "" }

// completenessField mirrors the parser's field set but reads a merged
// CandidateCompany (which may have been enriched from the website). Weights sum
// to 100 so the score is a direct percentage.
type completenessField struct {
	name    string
	weight  int
	present func(merge.CandidateCompany) bool
}

var completenessFields = []completenessField{
	{"name", 15, func(c merge.CandidateCompany) bool { return nonEmpty(c.Name) }},
	{"description", 12, func(c merge.CandidateCompany) bool { return nonEmpty(c.Description) || nonEmpty(c.About) }},
	{"industry", 12, func(c merge.CandidateCompany) bool { return nonEmpty(c.Industry) }},
	{"employees", 11, func(c merge.CandidateCompany) bool { return nonEmpty(c.EmployeeCount) }},
	{"website", 15, func(c merge.CandidateCompany) bool { return nonEmpty(c.Website) }},
	{"headquarters", 8, func(c merge.CandidateCompany) bool { return nonEmpty(c.Headquarters) || nonEmpty(c.Location) }},
	{"followers", 7, func(c merge.CandidateCompany) bool { return nonEmpty(c.Followers) }},
	{"specialities", 8, func(c merge.CandidateCompany) bool { return len(c.Specialities) > 0 }},
	{"company_type", 6, func(c merge.CandidateCompany) bool { return nonEmpty(c.CompanyType) }},
	{"location", 6, func(c merge.CandidateCompany) bool { return nonEmpty(c.Location) || nonEmpty(c.Headquarters) }},
}

// Completeness returns the weighted metadata completeness percentage (0-100)
// and the missing field names in declaration order.
func Completeness(c merge.CandidateCompany) (score int, missing []string) {
	total, got := 0, 0
	for _, f := range completenessFields {
		total += f.weight
		if f.present(c) {
			got += f.weight
		} else {
			missing = append(missing, f.name)
		}
	}
	if total == 0 {
		return 0, missing
	}
	return int(float64(got)/float64(total)*100 + 0.5), missing
}

// bestEvidenceConfidence returns the highest confidence among a candidate's
// aggregated evidence items (0 if none).
func bestEvidenceConfidence(c merge.CandidateCompany) int {
	best := 0
	for _, e := range c.Evidence {
		if e.Confidence > best {
			best = e.Confidence
		}
	}
	for _, e := range c.Evidences {
		if e.Confidence > best {
			best = e.Confidence
		}
	}
	return best
}

func evidenceCount(c merge.CandidateCompany) int {
	n := len(c.Evidence) + len(c.Evidences)
	if c.UniqueEvidenceCount > n {
		return c.UniqueEvidenceCount
	}
	return n
}

// DeriveConfidence computes an evidence-aware confidence (0-100) for a
// candidate along with human-readable reasons. Confidence is NOT arbitrary: it
// is a weighted blend of metadata completeness, evidence quality (best tier +
// volume), source verification (website present), and signal richness. Missing
// metadata lowers confidence but never zeroes it when strong external evidence
// exists — Discovery is recall-first.
func DeriveConfidence(c merge.CandidateCompany) (int, []string) {
	completeness, _ := Completeness(c)
	bestEv := bestEvidenceConfidence(c)
	evCount := evidenceCount(c)
	signals := len(c.Signals)
	hasWebsite := nonEmpty(c.Website)

	// Weighted components (each contributes up to its cap).
	completenessComp := float64(completeness) * 0.40 // up to 40
	evidenceComp := float64(bestEv) * 0.30 / 1.0     // best evidence tier, up to 30
	if evidenceComp > 30 {
		evidenceComp = 30
	}
	volumeComp := 0.0
	if evCount >= 3 {
		volumeComp = 10
	} else {
		volumeComp = float64(evCount) * 3.3
	}
	websiteComp := 0.0
	if hasWebsite {
		websiteComp = 12
	}
	signalComp := float64(signals) * 2
	if signalComp > 8 {
		signalComp = 8
	}

	score := int(completenessComp + evidenceComp + volumeComp + websiteComp + signalComp + 0.5)
	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}

	reasons := []string{
		"metadata completeness " + itoa(completeness) + "%",
		"best evidence confidence " + itoa(bestEv),
		"evidence items " + itoa(evCount),
	}
	if hasWebsite {
		reasons = append(reasons, "website verified")
	} else {
		reasons = append(reasons, "no website (enrichment recommended)")
	}
	if signals > 0 {
		reasons = append(reasons, itoa(signals)+" discovery signals")
	}
	return score, reasons
}

// QualityScore blends completeness, evidence, website verification, and
// confidence into a single 0-100 candidate quality score used for the quality
// threshold gate. It is deterministic.
func QualityScore(c merge.CandidateCompany) int {
	completeness, _ := Completeness(c)
	conf, _ := DeriveConfidence(c)
	website := 0
	if nonEmpty(c.Website) {
		website = 100
	}
	evidence := bestEvidenceConfidence(c)

	// Weighted blend.
	score := float64(completeness)*0.35 +
		float64(conf)*0.30 +
		float64(website)*0.20 +
		float64(evidence)*0.15
	s := int(score + 0.5)
	if s > 100 {
		s = 100
	}
	return s
}

func itoa(n int) string {
	// small, allocation-light int→string for reason strings
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
