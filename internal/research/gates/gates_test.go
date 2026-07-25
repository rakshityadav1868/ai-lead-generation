package gates

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/icprules"
)

func fixtureRules() *icprules.RuleSet {
	return &icprules.RuleSet{
		EmployeeRanges:     []icprules.IntRange{{Min: 11, Max: 500}},
		Geographies:        icprules.AllowBlock{Allow: []string{"united states", "canada"}},
		Industries:         icprules.AllowBlock{Allow: []string{"software"}, Block: []string{"education"}},
		BusinessModels:     icprules.AllowBlock{Allow: []string{"saas"}, Block: []string{"agency", "consultancy"}},
		NegativeKeywords:   []string{"staffing firm"},
		RequiredDimensions: []string{"identity", "scale", "business_model", "technology"},
	}
}

func failingGates(results []Result) map[string][]research.Reason {
	failed := make(map[string][]research.Reason)
	for _, r := range results {
		if !r.Passed {
			failed[r.Gate] = r.Reasons
		}
	}
	return failed
}

func TestStaticGates(t *testing.T) {
	rules := fixtureRules()

	t.Run("clean company passes", func(t *testing.T) {
		d := research.CompanyDossier{Name: "Acme", EmployeeCount: "51-200 employees", Location: "San Francisco, United States", Industry: "Software"}
		if failed := failingGates(RunStaticGates(d, rules)); len(failed) != 0 {
			t.Errorf("expected pass, failed gates: %v", failed)
		}
	})

	t.Run("employee range mismatch rejects", func(t *testing.T) {
		d := research.CompanyDossier{Name: "MegaCorp", EmployeeCount: "10,001+", Location: "United States"}
		failed := failingGates(RunStaticGates(d, rules))
		if _, ok := failed["static_employee_range"]; !ok {
			t.Errorf("expected static_employee_range to fail, got %v", failed)
		}
	})

	t.Run("unknown employee count never rejects statically", func(t *testing.T) {
		d := research.CompanyDossier{Name: "Mystery", EmployeeCount: "", Location: "United States"}
		if failed := failingGates(RunStaticGates(d, rules)); len(failed) != 0 {
			t.Errorf("unknown must not fail gates: %v", failed)
		}
	})

	t.Run("geography mismatch rejects", func(t *testing.T) {
		d := research.CompanyDossier{Name: "EuroCo", EmployeeCount: "11-50", Location: "Berlin, Germany"}
		failed := failingGates(RunStaticGates(d, rules))
		if _, ok := failed["static_geography"]; !ok {
			t.Errorf("expected static_geography to fail, got %v", failed)
		}
	})

	t.Run("agency rejects on business model", func(t *testing.T) {
		d := research.CompanyDossier{Name: "AdShop", EmployeeCount: "11-50", Location: "United States", About: "We are a full-service marketing agency"}
		failed := failingGates(RunStaticGates(d, rules))
		if _, ok := failed["static_business_model"]; !ok {
			t.Errorf("expected static_business_model to fail, got %v", failed)
		}
	})

	t.Run("negative target rejects", func(t *testing.T) {
		d := research.CompanyDossier{Name: "TalentCo", EmployeeCount: "11-50", Location: "United States", Description: "A staffing firm for engineers"}
		failed := failingGates(RunStaticGates(d, rules))
		if _, ok := failed["static_negative_target"]; !ok {
			t.Errorf("expected static_negative_target to fail, got %v", failed)
		}
	})
}

func TestEvidenceGate(t *testing.T) {
	ev := []research.EvidenceRecord{
		{ID: "ev_t1", Tier: research.Tier1, Domain: "acme.io"},
		{ID: "ev_t3", Tier: research.Tier3, Domain: "reddit.com"},
	}

	t.Run("tier1 refutation on hard dimension rejects", func(t *testing.T) {
		findings := []research.Finding{{Dimension: research.DimBusinessModel, Polarity: research.PolarityRefutes, Statement: "agency language", EvidenceIDs: []string{"ev_t1"}}}
		if res := RunEvidenceGate(findings, ev); res.Passed {
			t.Error("expected rejection")
		}
	})

	t.Run("tier3-only refutation does not reject", func(t *testing.T) {
		findings := []research.Finding{{Dimension: research.DimBusinessModel, Polarity: research.PolarityRefutes, Statement: "reddit rumor", EvidenceIDs: []string{"ev_t3"}}}
		if res := RunEvidenceGate(findings, ev); !res.Passed {
			t.Errorf("tier-3 gossip must not reject: %v", res.Reasons)
		}
	})

	t.Run("refutation on soft dimension does not reject", func(t *testing.T) {
		findings := []research.Finding{{Dimension: research.DimTechnology, Polarity: research.PolarityRefutes, Statement: "tech mismatch", EvidenceIDs: []string{"ev_t1"}}}
		if res := RunEvidenceGate(findings, ev); !res.Passed {
			t.Error("technology is not a hard dimension")
		}
	})
}

func TestCoverage(t *testing.T) {
	rules := fixtureRules()
	ev := []research.EvidenceRecord{
		{ID: "ev_t1", Tier: research.Tier1},
		{ID: "ev_t3", Tier: research.Tier3},
	}
	findings := []research.Finding{
		{Dimension: research.DimIdentity, Polarity: research.PolaritySupports, EvidenceIDs: []string{"ev_t1"}},
		{Dimension: research.DimScale, Polarity: research.PolaritySupports, EvidenceIDs: []string{"ev_t3"}},
		{Dimension: research.DimBusinessModel, Polarity: research.PolarityRefutes, EvidenceIDs: []string{"ev_t1"}}, // refutes never covers
	}

	coverage := ComputeCoverage(rules, findings, ev)
	if coverage[research.DimIdentity] != research.Tier1.Weight() {
		t.Errorf("identity coverage = %v, want tier-1 weight", coverage[research.DimIdentity])
	}
	if coverage[research.DimScale] != research.Tier3.Weight() {
		t.Errorf("scale coverage = %v, want tier-3 weight", coverage[research.DimScale])
	}
	if coverage[research.DimBusinessModel] != 0 {
		t.Error("refuting findings must not cover a dimension")
	}

	gaps := Gaps(rules, coverage)
	want := map[research.Dimension]bool{research.DimBusinessModel: true, research.DimTechnology: true}
	if len(gaps) != len(want) {
		t.Fatalf("gaps = %v, want business_model+technology", gaps)
	}
	for _, g := range gaps {
		if !want[g] {
			t.Errorf("unexpected gap %s", g)
		}
	}

	if res := RunCoverageGate(rules, coverage); res.Passed {
		t.Error("uncovered required dimensions must fail the coverage gate")
	}
}
