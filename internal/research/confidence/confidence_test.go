package confidence

import (
	"fmt"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// TestQualityOverQuantity: one Tier-1-covered dimension must outscore the
// same dimension covered by many Tier-3 records.
func TestQualityOverQuantity(t *testing.T) {
	tier1Coverage := map[research.Dimension]float64{research.DimIdentity: research.Tier1.Weight()}
	tier1Findings := []research.Finding{{Dimension: research.DimIdentity, Polarity: research.PolaritySupports, EvidenceIDs: []string{"ev_1"}}}
	tier1Evidence := []research.EvidenceRecord{{ID: "ev_1", Domain: "acme.io", Tier: research.Tier1}}

	tier3Coverage := map[research.Dimension]float64{research.DimIdentity: research.Tier3.Weight()}
	var tier3Findings []research.Finding
	var tier3Evidence []research.EvidenceRecord
	for i := 0; i < 10; i++ {
		id := fmt.Sprintf("ev_t3_%d", i)
		tier3Findings = append(tier3Findings, research.Finding{Dimension: research.DimIdentity, Polarity: research.PolaritySupports, EvidenceIDs: []string{id}})
		tier3Evidence = append(tier3Evidence, research.EvidenceRecord{ID: id, Domain: fmt.Sprintf("news%d.com", i), Tier: research.Tier3})
	}

	one := Compute(tier1Coverage, tier1Findings, tier1Evidence)
	many := Compute(tier3Coverage, tier3Findings, tier3Evidence)
	if one <= many {
		t.Errorf("1 Tier-1 source (%d) must outrank 10 Tier-3 sources (%d)", one, many)
	}
}

func TestContradictionsLowerConfidence(t *testing.T) {
	coverage := map[research.Dimension]float64{research.DimIdentity: 1.0}
	clean := []research.Finding{{Dimension: research.DimIdentity, Polarity: research.PolaritySupports, EvidenceIDs: []string{"ev_1"}}}
	contested := append(clean, research.Finding{Dimension: research.DimScale, Polarity: research.PolarityRefutes, EvidenceIDs: []string{"ev_1"}})
	ev := []research.EvidenceRecord{{ID: "ev_1", Domain: "acme.io", Tier: research.Tier1}}

	if Compute(coverage, contested, ev) >= Compute(coverage, clean, ev) {
		t.Error("a refuting finding must lower confidence")
	}
}

func TestEmptyCoverageIsZero(t *testing.T) {
	if got := Compute(nil, nil, nil); got != 0 {
		t.Errorf("no coverage should be zero confidence, got %d", got)
	}
}
