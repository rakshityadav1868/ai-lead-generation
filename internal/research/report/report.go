// Package report builds the Research Report — the engine's primary artifact —
// and assembles the research overlay onto the knowledge graph.
//
// Evidence is the asset; the verdict is the report's last, disposable section.
package report

import (
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/verdict"
)

// Build assembles the full ResearchReport for one company. assessment is nil
// for companies that never reached the committee (early rejections) — their
// executive summary is generated deterministically from the reasons.
func Build(
	d research.CompanyDossier,
	ev []research.EvidenceRecord,
	findings []research.Finding,
	coverage map[research.Dimension]float64,
	assessment *verdict.VerifiedAssessment,
	v research.ResearchVerdict,
) research.ResearchReport {
	r := research.ResearchReport{
		CompanyID:   d.ID,
		CompanyName: d.Name,
		Evidence:    ev,
		Findings:    findings,
		Coverage:    coverage,
		ICPMatch:    make(map[research.Dimension]research.DimensionAssessment),
		Verdict:     v,
	}

	if assessment != nil {
		r.ExecutiveSummary = assessment.ExecutiveSummary
		r.BuyingSignals = assessment.BuyingSignals
		r.NegativeSignals = assessment.NegativeSignals
		r.Risks = assessment.Risks
		r.OpenQuestions = assessment.OpenQuestions
		for _, dc := range assessment.DimensionAssessments {
			r.ICPMatch[research.Dimension(dc.Dimension)] = research.DimensionAssessment{
				Assessment:  dc.Assessment,
				Claim:       dc.Claim,
				EvidenceIDs: dc.EvidenceIDs,
			}
		}
	} else {
		r.ExecutiveSummary = deterministicSummary(d, v)
		fillFromFindings(&r, findings)
	}

	// Dimension view on the verdict mirrors the report's ICP match.
	if v.Dimensions == nil {
		v.Dimensions = make(map[research.Dimension]string)
	}
	for dim, da := range r.ICPMatch {
		v.Dimensions[dim] = da.Assessment
	}
	r.Verdict = v

	// Open questions always include uncovered dimensions.
	for dim, score := range coverage {
		if score == 0 {
			r.OpenQuestions = append(r.OpenQuestions,
				fmt.Sprintf("No evidence was found for the '%s' dimension", dim))
		}
	}
	return r
}

// deterministicSummary writes the executive summary for early rejections —
// no LLM involved, purely from reasons and metadata.
func deterministicSummary(d research.CompanyDossier, v research.ResearchVerdict) string {
	var sb strings.Builder
	sb.WriteString(d.Name)
	if d.Industry != "" {
		sb.WriteString(" (" + d.Industry + ")")
	}
	switch v.Verdict {
	case research.VerdictRejected:
		sb.WriteString(" was rejected at stage '" + v.DecidedBy + "'.")
	case research.VerdictInsufficient:
		sb.WriteString(" could not be validated: required evidence is missing after a targeted retry.")
	case research.VerdictErrored:
		sb.WriteString(" could not be researched due to an execution error.")
	default:
		sb.WriteString(" verdict: " + string(v.Verdict) + ".")
	}
	for i, reason := range v.Reasons {
		if i >= 3 {
			break
		}
		sb.WriteString(" " + reason.Statement + ".")
	}
	return sb.String()
}

// fillFromFindings derives report sections from deterministic findings when
// no committee assessment exists.
func fillFromFindings(r *research.ResearchReport, findings []research.Finding) {
	dims := make(map[research.Dimension]research.DimensionAssessment)
	for _, f := range findings {
		switch f.Polarity {
		case research.PolaritySupports:
			if f.Dimension == research.DimBuyingSignal {
				r.BuyingSignals = append(r.BuyingSignals, research.CitedStatement{Statement: f.Statement, EvidenceIDs: f.EvidenceIDs})
			}
			if existing, ok := dims[f.Dimension]; !ok || existing.Assessment != "misaligned" {
				dims[f.Dimension] = research.DimensionAssessment{Assessment: "aligned", Claim: f.Statement, EvidenceIDs: f.EvidenceIDs}
			}
		case research.PolarityRefutes:
			r.NegativeSignals = append(r.NegativeSignals, research.CitedStatement{Statement: f.Statement, EvidenceIDs: f.EvidenceIDs})
			dims[f.Dimension] = research.DimensionAssessment{Assessment: "misaligned", Claim: f.Statement, EvidenceIDs: f.EvidenceIDs}
		}
	}
	for dim, da := range dims {
		r.ICPMatch[dim] = da
	}
}

// NewVerdict constructs a verdict in its zero (REJECTED) state for a company.
func NewVerdict(companyID, icpHash string) research.ResearchVerdict {
	return research.ResearchVerdict{
		CompanyID:    companyID,
		Verdict:      research.VerdictRejected,
		Dimensions:   make(map[research.Dimension]string),
		ICPHash:      icpHash,
		ResearchedAt: time.Now().UTC(),
	}
}
