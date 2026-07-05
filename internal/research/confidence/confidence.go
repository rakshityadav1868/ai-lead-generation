// Package confidence computes verdict confidence deterministically. The LLM
// never produces confidence: evidence quality (tiers), source diversity, and
// agreement/contradiction balance do.
//
// Quality over quantity: each dimension scores by the BEST tier supporting
// it; ten Tier-3 pages can never outrank one Tier-1 page.
package confidence

import (
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// Compute returns a 0-100 confidence for a verdict derived from coverage
// (per-dimension best-tier scores), findings polarity balance, and source
// diversity among the evidence actually referenced by findings.
func Compute(
	coverage map[research.Dimension]float64,
	findings []research.Finding,
	ev []research.EvidenceRecord,
) int {
	if len(coverage) == 0 {
		return 0
	}

	// 1. Base: mean of per-dimension best-tier scores (0..1).
	var sum float64
	for _, score := range coverage {
		sum += score
	}
	base := sum / float64(len(coverage)) // 0..1

	// 2. Contradiction penalty: refuting findings erode trust in the picture.
	supports, refutes := 0, 0
	for _, f := range findings {
		switch f.Polarity {
		case research.PolaritySupports:
			supports++
		case research.PolarityRefutes:
			refutes++
		}
	}
	contradictionPenalty := 0.0
	if supports+refutes > 0 {
		contradictionPenalty = 0.3 * float64(refutes) / float64(supports+refutes)
	}

	// 3. Diversity bonus: independent domains among evidence cited by findings,
	//    capped so quantity can never dominate quality.
	referenced := make(map[string]bool)
	for _, f := range findings {
		for _, id := range f.EvidenceIDs {
			referenced[id] = true
		}
	}
	domains := make(map[string]bool)
	for _, rec := range ev {
		if referenced[rec.ID] {
			domains[rec.Domain] = true
		}
	}
	diversityBonus := 0.05 * float64(len(domains))
	if diversityBonus > 0.15 {
		diversityBonus = 0.15
	}

	score := base - contradictionPenalty + diversityBonus
	if score < 0 {
		score = 0
	}
	if score > 1 {
		score = 1
	}
	return int(score*100 + 0.5)
}
