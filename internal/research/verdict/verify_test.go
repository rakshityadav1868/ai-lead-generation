package verdict

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

func evidenceFixture() []research.EvidenceRecord {
	return []research.EvidenceRecord{
		{ID: "ev_1", Domain: "acme.io", Tier: research.Tier1},
		{ID: "ev_2", Domain: "linkedin.com", Tier: research.Tier1},
		{ID: "ev_3", Domain: "github.com", Tier: research.Tier2},
		{ID: "ev_4", Domain: "techcrunch.com", Tier: research.Tier3},
		{ID: "ev_5", Domain: "docs.acme.io", Tier: research.Tier1},
	}
}

func TestVerifyStrikesHallucinatedCitations(t *testing.T) {
	a := &Assessment{
		Recommendation: "APPROVE",
		DimensionAssessments: []DimensionClaim{
			{Dimension: "identity", Assessment: "aligned", Claim: "real", EvidenceIDs: []string{"ev_1"}},
			{Dimension: "scale", Assessment: "aligned", Claim: "invented", EvidenceIDs: []string{"ev_fake"}},
			{Dimension: "pain", Assessment: "unknown"},
		},
		BuyingSignals: []research.CitedStatement{
			{Statement: "hiring", EvidenceIDs: []string{"ev_2"}},
			{Statement: "made up", EvidenceIDs: []string{"ev_ghost"}},
			{Statement: "uncited claim"},
		},
		ApprovalArgument: &research.CitedStatement{Statement: "approve", EvidenceIDs: []string{"ev_hallucinated"}},
	}

	v := Verify(a, evidenceFixture())

	if v.DimensionAssessments[1].Assessment != "unknown" {
		t.Error("a judgement citing nonexistent evidence must degrade to unknown")
	}
	if v.DimensionAssessments[2].Assessment != "unknown" {
		t.Error("unknown assessments pass through")
	}
	if len(v.BuyingSignals) != 1 || v.BuyingSignals[0].Statement != "hiring" {
		t.Errorf("only the verifiably cited buying signal should survive: %v", v.BuyingSignals)
	}
	if v.ApprovalArgument != nil {
		t.Error("an approval argument with hallucinated citations must be void")
	}
	if v.StruckClaims == 0 {
		t.Error("struck claims should be counted")
	}
}

func defaultContract() research.ApprovalContract {
	return research.ApprovalContract{
		MinCitedEvidence:      3,
		MinIndependentSources: 3,
		MinTier1Share:         0.4,
		MinCoverage:           0.75,
	}
}

func fullCoverage() map[research.Dimension]float64 {
	return map[research.Dimension]float64{
		research.DimIdentity:      1.0,
		research.DimScale:         0.7,
		research.DimBusinessModel: 1.0,
		research.DimTechnology:    0.4,
	}
}

func TestCheckContractApproves(t *testing.T) {
	v := &VerifiedAssessment{Assessment: Assessment{
		Recommendation: "APPROVE",
		DimensionAssessments: []DimensionClaim{
			{Dimension: "identity", Assessment: "aligned", EvidenceIDs: []string{"ev_1", "ev_5"}},
			{Dimension: "scale", Assessment: "aligned", EvidenceIDs: []string{"ev_4"}},
		},
		BuyingSignals:    []research.CitedStatement{{Statement: "hiring", EvidenceIDs: []string{"ev_2"}}},
		ApprovalArgument: &research.CitedStatement{Statement: "strong fit", EvidenceIDs: []string{"ev_1", "ev_3"}},
	}}
	if reasons := CheckContract(v, evidenceFixture(), fullCoverage(), defaultContract()); len(reasons) != 0 {
		t.Errorf("contract should be met, got: %v", reasons)
	}
}

func TestCheckContractBlocks(t *testing.T) {
	t.Run("committee rejection blocks", func(t *testing.T) {
		v := &VerifiedAssessment{Assessment: Assessment{Recommendation: "REJECT"}}
		if reasons := CheckContract(v, evidenceFixture(), fullCoverage(), defaultContract()); len(reasons) == 0 {
			t.Error("REJECT recommendation must not pass the contract")
		}
	})

	t.Run("too few sources blocks", func(t *testing.T) {
		v := &VerifiedAssessment{Assessment: Assessment{
			Recommendation:   "APPROVE",
			ApprovalArgument: &research.CitedStatement{Statement: "fit", EvidenceIDs: []string{"ev_1"}},
			DimensionAssessments: []DimensionClaim{
				{Dimension: "identity", Assessment: "aligned", EvidenceIDs: []string{"ev_1", "ev_5"}},
			},
		}}
		reasons := CheckContract(v, evidenceFixture(), fullCoverage(), defaultContract())
		if len(reasons) == 0 {
			t.Error("citing only acme.io domains must fail MinIndependentSources")
		}
	})

	t.Run("unresolved misalignment blocks", func(t *testing.T) {
		v := &VerifiedAssessment{Assessment: Assessment{
			Recommendation:   "APPROVE",
			ApprovalArgument: &research.CitedStatement{Statement: "fit", EvidenceIDs: []string{"ev_1"}},
			DimensionAssessments: []DimensionClaim{
				{Dimension: "identity", Assessment: "aligned", EvidenceIDs: []string{"ev_1", "ev_2"}},
				{Dimension: "scale", Assessment: "aligned", EvidenceIDs: []string{"ev_4"}},
				{Dimension: "geography", Assessment: "misaligned", Claim: "wrong region", EvidenceIDs: []string{"ev_3"}},
			},
		}}
		reasons := CheckContract(v, evidenceFixture(), fullCoverage(), defaultContract())
		found := false
		for _, r := range reasons {
			if r.Code == "contract_unresolved_misalignment" {
				found = true
			}
		}
		if !found {
			t.Errorf("misaligned dimension must block approval, got: %v", reasons)
		}
	})
}
