package verdict

import (
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// VerifiedAssessment is a committee assessment after citation verification:
// every surviving claim cites evidence that actually exists.
type VerifiedAssessment struct {
	Assessment
	StruckClaims int // claims removed for citing nonexistent evidence
}

// Verify strikes every claim whose evidence ids do not resolve to gathered
// evidence. The committee cannot invent sources: uncited or hallucinated
// claims simply cease to exist.
func Verify(a *Assessment, ev []research.EvidenceRecord) *VerifiedAssessment {
	known := make(map[string]bool, len(ev))
	for _, rec := range ev {
		known[rec.ID] = true
	}

	out := &VerifiedAssessment{Assessment: *a}
	struck := 0

	verifyIDs := func(ids []string) ([]string, bool) {
		if len(ids) == 0 {
			return nil, false
		}
		var valid []string
		for _, id := range ids {
			if known[id] {
				valid = append(valid, id)
			}
		}
		return valid, len(valid) > 0
	}

	var dims []DimensionClaim
	for _, dc := range a.DimensionAssessments {
		if dc.Assessment == "unknown" {
			dims = append(dims, dc) // unknown needs no citation
			continue
		}
		valid, ok := verifyIDs(dc.EvidenceIDs)
		if !ok {
			// A judgement without real evidence degrades to unknown.
			dc.Assessment = "unknown"
			dc.EvidenceIDs = nil
			struck++
			dims = append(dims, dc)
			continue
		}
		dc.EvidenceIDs = valid
		dims = append(dims, dc)
	}
	out.DimensionAssessments = dims

	out.BuyingSignals, struck = verifyStatements(a.BuyingSignals, verifyIDs, struck)
	out.NegativeSignals, struck = verifyStatements(a.NegativeSignals, verifyIDs, struck)
	out.RejectionArguments, struck = verifyStatements(a.RejectionArguments, verifyIDs, struck)

	if a.ApprovalArgument != nil {
		valid, ok := verifyIDs(a.ApprovalArgument.EvidenceIDs)
		if !ok {
			out.ApprovalArgument = nil // an approval without evidence is void
			struck++
		} else {
			arg := *a.ApprovalArgument
			arg.EvidenceIDs = valid
			out.ApprovalArgument = &arg
		}
	}

	out.StruckClaims = struck
	return out
}

func verifyStatements(
	in []research.CitedStatement,
	verifyIDs func([]string) ([]string, bool),
	struck int,
) ([]research.CitedStatement, int) {
	var out []research.CitedStatement
	for _, cs := range in {
		valid, ok := verifyIDs(cs.EvidenceIDs)
		if !ok {
			struck++
			continue
		}
		cs.EvidenceIDs = valid
		out = append(out, cs)
	}
	return out, struck
}

// CheckContract evaluates the deterministic Approval Contract over the
// verified assessment. It returns the reasons the contract is NOT met; an
// empty slice means approval is permitted.
func CheckContract(
	v *VerifiedAssessment,
	ev []research.EvidenceRecord,
	coverage map[research.Dimension]float64,
	contract research.ApprovalContract,
) []research.Reason {
	var reasons []research.Reason

	if v.Recommendation != "APPROVE" || v.ApprovalArgument == nil {
		reasons = append(reasons, research.Reason{
			Code:      "committee_rejected",
			Statement: "The committee did not produce a verified approval argument",
		})
		return reasons
	}

	byID := make(map[string]research.EvidenceRecord, len(ev))
	for _, rec := range ev {
		byID[rec.ID] = rec
	}

	cited := make(map[string]research.EvidenceRecord)
	collect := func(ids []string) {
		for _, id := range ids {
			if rec, ok := byID[id]; ok {
				cited[id] = rec
			}
		}
	}
	for _, dc := range v.DimensionAssessments {
		collect(dc.EvidenceIDs)
	}
	for _, cs := range v.BuyingSignals {
		collect(cs.EvidenceIDs)
	}
	collect(v.ApprovalArgument.EvidenceIDs)

	if len(cited) < contract.MinCitedEvidence {
		reasons = append(reasons, research.Reason{
			Code:      "contract_insufficient_citations",
			Statement: "Approval cites too little verified evidence",
		})
	}

	domains := make(map[string]bool)
	tier1 := 0
	for _, rec := range cited {
		domains[rec.Domain] = true
		if rec.Tier == research.Tier1 {
			tier1++
		}
	}
	if len(domains) < contract.MinIndependentSources {
		reasons = append(reasons, research.Reason{
			Code:      "contract_insufficient_sources",
			Statement: "Approval evidence spans too few independent sources",
		})
	}
	if len(cited) > 0 && float64(tier1)/float64(len(cited)) < contract.MinTier1Share {
		reasons = append(reasons, research.Reason{
			Code:      "contract_insufficient_tier1",
			Statement: "Approval evidence is not sufficiently grounded in Tier-1 sources",
		})
	}

	var hardRequiredDimensions = map[research.Dimension]bool{
		research.DimBusinessModel: true,
		research.DimIndustry:      true,
		research.DimScale:         true,
		research.DimGeography:      true,
		research.DimIdentity:       true,
	}

	if len(coverage) > 0 {
		covered := 0
		totalRequired := 0
		for dim, score := range coverage {
			if hardRequiredDimensions[dim] {
				totalRequired++
				if score > 0 {
					covered++
				}
			}
		}
		if totalRequired > 0 && float64(covered)/float64(totalRequired) < contract.MinCoverage {
			reasons = append(reasons, research.Reason{
				Code:      "contract_insufficient_coverage",
				Statement: "Too many required dimensions lack evidence for an approval",
			})
		}
	}

	for _, dc := range v.DimensionAssessments {
		if dc.Assessment == "misaligned" {
			reasons = append(reasons, research.Reason{
				Code:        "contract_unresolved_misalignment",
				Statement:   "Dimension '" + dc.Dimension + "' is misaligned: " + dc.Claim,
				EvidenceIDs: dc.EvidenceIDs,
			})
		}
	}

	return reasons
}
