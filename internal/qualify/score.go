package qualify

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// evidenceSaturation is the evidence count at which the quality sub-score
// stops rewarding additional volume. Quality comes from tiers; volume only
// establishes that the tier average rests on enough records.
const evidenceSaturation = 4

// buyingSignalSaturation is the cited-buying-signal count worth a full
// buying-intent score.
const buyingSignalSaturation = 3

// negativeSignalPenalty is the maximum deduction cited negative signals can
// apply to the buying-intent sub-score.
const negativeSignalPenalty = 0.25

// scoreReport computes the deterministic breakdown for one research report.
func scoreReport(r research.ResearchReport) Breakdown {
	return Breakdown{
		ICPFit:            icpFit(r.ICPMatch),
		EvidenceQuality:   evidenceQuality(r.Evidence),
		BuyingIntent:      buyingIntent(len(r.BuyingSignals), len(r.NegativeSignals)),
		Coverage:          meanCoverage(r.Coverage),
		VerdictConfidence: clamp01(float64(r.Verdict.Confidence) / 100.0),
	}
}

// icpFit is the fraction of assessed ICP dimensions the committee judged
// aligned. Unknown and misaligned dimensions both count against fit — an
// unproven dimension is not a fit (rejection philosophy).
func icpFit(match map[research.Dimension]research.DimensionAssessment) float64 {
	if len(match) == 0 {
		return 0
	}
	aligned := 0
	for _, a := range match {
		if strings.EqualFold(a.Assessment, "aligned") {
			aligned++
		}
	}
	return float64(aligned) / float64(len(match))
}

// evidenceQuality is the tier-weighted mean of the evidence records, damped
// until the record count reaches saturation so a single lucky Tier-1 page
// cannot claim a perfect score.
func evidenceQuality(ev []research.EvidenceRecord) float64 {
	if len(ev) == 0 {
		return 0
	}
	var sum float64
	for _, e := range ev {
		sum += e.Tier.Weight()
	}
	mean := sum / float64(len(ev))
	volume := math.Min(1, float64(len(ev))/float64(evidenceSaturation))
	return clamp01(mean * volume)
}

// buyingIntent scores cited buying signals (already citation-verified by the
// Research Engine) and deducts for cited negative signals.
func buyingIntent(buying, negative int) float64 {
	score := math.Min(1, float64(buying)/float64(buyingSignalSaturation))
	score -= negativeSignalPenalty * math.Min(1, float64(negative)/2.0)
	return clamp01(score)
}

// meanCoverage averages the coverage map produced by the research gates.
func meanCoverage(cov map[research.Dimension]float64) float64 {
	if len(cov) == 0 {
		return 0
	}
	var sum float64
	for _, v := range cov {
		sum += v
	}
	return clamp01(sum / float64(len(cov)))
}

// priorityScore blends the breakdown into a 0..100 integer.
func priorityScore(b Breakdown, w Weights) int {
	total := b.ICPFit*w.ICPFit +
		b.EvidenceQuality*w.EvidenceQuality +
		b.BuyingIntent*w.BuyingIntent +
		b.Coverage*w.Coverage +
		b.VerdictConfidence*w.VerdictConfidence
	return int(math.Round(clamp01(total) * 100))
}

// reasoning renders the deterministic explanation for a score. Every line
// carries the numbers that produced the sub-score.
func reasoning(r research.ResearchReport, b Breakdown) []string {
	aligned, total := alignedCount(r.ICPMatch)
	tier1 := tierCount(r.Evidence, research.Tier1)
	lines := []string{
		fmt.Sprintf("ICP fit: %d/%d dimensions aligned (%s)", aligned, total, alignedDims(r.ICPMatch)),
		fmt.Sprintf("Evidence: %d records, %d tier-1 (quality %.2f)", len(r.Evidence), tier1, b.EvidenceQuality),
		fmt.Sprintf("Buying intent: %d cited buying signals, %d negative signals", len(r.BuyingSignals), len(r.NegativeSignals)),
		fmt.Sprintf("Coverage: %.0f%% mean across %d dimensions", b.Coverage*100, len(r.Coverage)),
		fmt.Sprintf("Research verdict confidence: %d/100", r.Verdict.Confidence),
	}
	return lines
}

func alignedCount(match map[research.Dimension]research.DimensionAssessment) (aligned, total int) {
	for _, a := range match {
		total++
		if strings.EqualFold(a.Assessment, "aligned") {
			aligned++
		}
	}
	return aligned, total
}

// alignedDims lists aligned dimensions in deterministic order.
func alignedDims(match map[research.Dimension]research.DimensionAssessment) string {
	var dims []string
	for d, a := range match {
		if strings.EqualFold(a.Assessment, "aligned") {
			dims = append(dims, string(d))
		}
	}
	if len(dims) == 0 {
		return "none"
	}
	sort.Strings(dims)
	return strings.Join(dims, ", ")
}

func tierCount(ev []research.EvidenceRecord, tier research.Tier) int {
	n := 0
	for _, e := range ev {
		if e.Tier == tier {
			n++
		}
	}
	return n
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
