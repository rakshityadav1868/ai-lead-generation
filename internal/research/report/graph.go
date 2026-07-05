package report

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

const (
	engineVersion = "1.0.0"
	graphVersion  = "1.4.0"
)

// ApplyToGraph writes one company's research overlay onto the knowledge graph:
// evidence nodes (always — evidence is the asset, even for rejections),
// finding (inference) nodes, a research_report node, and a research_verdict
// node. MATCHES_ICP is added only for APPROVED companies.
func ApplyToGraph(g *graph.KnowledgeGraph, candidateNodeID string, r research.ResearchReport, modelName string) {
	now := time.Now().UTC()
	trace := graph.TraceInfo{
		ExtractionID:  "research_" + r.CompanyID,
		PromptVersion: "research-engine-v1",
		Model:         modelName,
	}

	// ── Evidence nodes ──────────────────────────────────────────────────────
	for _, ev := range r.Evidence {
		evNode := &graph.Node{
			ID:            graph.GenerateNodeID(graph.NodeTypeEvidence, ev.ID),
			Type:          graph.NodeTypeEvidence,
			Value:         ev.URL,
			CanonicalName: firstNonEmpty(ev.Title, ev.URL),
			Confidence:    tierConfidence(ev.Tier),
			Properties: map[string]string{
				"evidence_id":  ev.ID,
				"url":          ev.URL,
				"domain":       ev.Domain,
				"tier":         fmt.Sprintf("%d", int(ev.Tier)),
				"source_type":  string(ev.SourceType),
				"task_id":      ev.TaskID,
				"snippet":      ev.Snippet,
				"retrieved_at": ev.RetrievedAt.Format(time.RFC3339),
				"content_hash": ev.ContentHash,
			},
			Trace:     trace,
			CreatedAt: now,
			UpdatedAt: now,
		}
		g.AddNode(evNode)
		_ = g.AddRelationship(&graph.Relationship{
			ID:        graph.GenerateRelationshipID(candidateNodeID, evNode.ID, graph.RelTypeHasEvidence),
			SourceID:  candidateNodeID,
			TargetID:  evNode.ID,
			Type:      graph.RelTypeHasEvidence,
			Trace:     trace,
			CreatedAt: now,
		})
	}

	evNodeID := func(evidenceID string) string {
		return graph.GenerateNodeID(graph.NodeTypeEvidence, evidenceID)
	}

	// ── Finding (inference) nodes ───────────────────────────────────────────
	for _, f := range r.Findings {
		fNode := &graph.Node{
			ID:            graph.GenerateNodeID(graph.NodeTypeInference, f.ID),
			Type:          graph.NodeTypeInference,
			Value:         f.Statement,
			CanonicalName: f.Statement,
			Confidence:    60,
			Properties: map[string]string{
				"finding_id": f.ID,
				"analyzer":   f.Analyzer,
				"dimension":  string(f.Dimension),
				"polarity":   string(f.Polarity),
			},
			Trace:     trace,
			CreatedAt: now,
			UpdatedAt: now,
		}
		g.AddNode(fNode)
		_ = g.AddRelationship(&graph.Relationship{
			ID:        graph.GenerateRelationshipID(candidateNodeID, fNode.ID, graph.RelTypeAsserts),
			SourceID:  candidateNodeID,
			TargetID:  fNode.ID,
			Type:      graph.RelTypeAsserts,
			Trace:     trace,
			CreatedAt: now,
		})
		relType := graph.RelTypeSupportedBy
		if f.Polarity == research.PolarityRefutes {
			relType = graph.RelTypeContradicts
		}
		for _, evID := range f.EvidenceIDs {
			_ = g.AddRelationship(&graph.Relationship{
				ID:        graph.GenerateRelationshipID(fNode.ID, evNodeID(evID), relType),
				SourceID:  fNode.ID,
				TargetID:  evNodeID(evID),
				Type:      relType,
				Trace:     trace,
				CreatedAt: now,
			})
		}
	}

	// ── Report node ─────────────────────────────────────────────────────────
	reportJSON, _ := json.Marshal(struct {
		ExecutiveSummary string                                                  `json:"executive_summary"`
		ICPMatch         map[research.Dimension]research.DimensionAssessment    `json:"icp_match"`
		BuyingSignals    []research.CitedStatement                              `json:"buying_signals"`
		NegativeSignals  []research.CitedStatement                              `json:"negative_signals"`
		Risks            []string                                               `json:"risks"`
		OpenQuestions    []string                                               `json:"open_questions"`
		Coverage         map[research.Dimension]float64                         `json:"coverage"`
	}{r.ExecutiveSummary, r.ICPMatch, r.BuyingSignals, r.NegativeSignals, r.Risks, r.OpenQuestions, r.Coverage})

	reportNode := &graph.Node{
		ID:            graph.GenerateNodeID(graph.NodeTypeResearchReport, r.CompanyID),
		Type:          graph.NodeTypeResearchReport,
		Value:         "Research Report: " + r.CompanyName,
		CanonicalName: "Research Report: " + r.CompanyName,
		Confidence:    r.Verdict.Confidence,
		Properties: map[string]string{
			"company_id":        r.CompanyID,
			"executive_summary": r.ExecutiveSummary,
			"report":            string(reportJSON),
			"open_questions":    strings.Join(r.OpenQuestions, " | "),
		},
		Trace:     trace,
		CreatedAt: now,
		UpdatedAt: now,
	}
	g.AddNode(reportNode)
	_ = g.AddRelationship(&graph.Relationship{
		ID:        graph.GenerateRelationshipID(candidateNodeID, reportNode.ID, graph.RelTypeHasReport),
		SourceID:  candidateNodeID,
		TargetID:  reportNode.ID,
		Type:      graph.RelTypeHasReport,
		Trace:     trace,
		CreatedAt: now,
	})

	// ── Verdict node ────────────────────────────────────────────────────────
	reasonsJSON, _ := json.Marshal(r.Verdict.Reasons)
	verdictNode := &graph.Node{
		ID:            graph.GenerateNodeID(graph.NodeTypeResearchVerdict, r.CompanyID+"_"+r.Verdict.ICPHash),
		Type:          graph.NodeTypeResearchVerdict,
		Value:         string(r.Verdict.Verdict),
		CanonicalName: r.CompanyName + ": " + string(r.Verdict.Verdict),
		Confidence:    r.Verdict.Confidence,
		Properties: map[string]string{
			"company_id":    r.CompanyID,
			"verdict":       string(r.Verdict.Verdict),
			"decided_by":    r.Verdict.DecidedBy,
			"icp_hash":      r.Verdict.ICPHash,
			"researched_at": r.Verdict.ResearchedAt.Format(time.RFC3339),
			"reasons":       string(reasonsJSON),
		},
		Trace:     trace,
		CreatedAt: now,
		UpdatedAt: now,
	}
	g.AddNode(verdictNode)
	_ = g.AddRelationship(&graph.Relationship{
		ID:        graph.GenerateRelationshipID(candidateNodeID, verdictNode.ID, graph.RelTypeHasVerdict),
		SourceID:  candidateNodeID,
		TargetID:  verdictNode.ID,
		Type:      graph.RelTypeHasVerdict,
		Trace:     trace,
		CreatedAt: now,
	})
	_ = g.AddRelationship(&graph.Relationship{
		ID:        graph.GenerateRelationshipID(verdictNode.ID, reportNode.ID, graph.RelTypeDerivedFrom),
		SourceID:  verdictNode.ID,
		TargetID:  reportNode.ID,
		Type:      graph.RelTypeDerivedFrom,
		Trace:     trace,
		CreatedAt: now,
	})

	if r.Verdict.Verdict == research.VerdictApproved {
		_ = g.AddRelationship(&graph.Relationship{
			ID:        graph.GenerateRelationshipID(candidateNodeID, verdictNode.ID, graph.RelTypeMatchesICP),
			SourceID:  candidateNodeID,
			TargetID:  verdictNode.ID,
			Type:      graph.RelTypeMatchesICP,
			Trace:     trace,
			CreatedAt: now,
		})
	}
}

// StampMetadata updates graph metadata for the research pass.
func StampMetadata(g *graph.KnowledgeGraph, modelName string) {
	g.Metadata.GraphVersion = graphVersion
	g.Metadata.EngineVersion = engineVersion
	g.Metadata.ModelName = modelName
	g.Metadata.UpdatedAt = time.Now().UTC()
}

func tierConfidence(t research.Tier) int {
	switch t {
	case research.Tier1:
		return 90
	case research.Tier2:
		return 70
	default:
		return 50
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
