package qualify

import (
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

const engineVersion = "1.0.0"

// ApplyToGraph overlays the qualification outcome onto the research graph:
// one opportunity node per ranked company, linked to its candidate_company
// node with HAS_OPPORTUNITY. Provenance (score breakdown, reasoning, ICP hash)
// travels in the node properties so the ranking stays explainable in the graph.
func ApplyToGraph(g *graph.KnowledgeGraph, result *Result) (nodesAdded, relsAdded int) {
	now := time.Now().UTC()
	trace := graph.TraceInfo{
		ExtractionID:  "qualify_" + now.Format("20060102_150405"),
		PromptVersion: "deterministic",
		Model:         "none",
	}

	for _, opp := range result.Opportunities {
		candidateID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, opp.CompanyID)
		oppNode := &graph.Node{
			ID:            graph.GenerateNodeID(graph.NodeTypeOpportunity, opp.CompanyID),
			Type:          graph.NodeTypeOpportunity,
			Value:         opp.CompanyName,
			CanonicalName: "Opportunity: " + opp.CompanyName,
			Confidence:    opp.Confidence,
			Properties: map[string]string{
				"company_id":         opp.CompanyID,
				"priority":           fmt.Sprintf("%d", opp.Priority),
				"tier":               string(opp.Tier),
				"next_action":        string(opp.NextAction),
				"reasoning":          strings.Join(opp.Reasoning, " | "),
				"icp_fit":            fmt.Sprintf("%.3f", opp.Breakdown.ICPFit),
				"evidence_quality":   fmt.Sprintf("%.3f", opp.Breakdown.EvidenceQuality),
				"buying_intent":      fmt.Sprintf("%.3f", opp.Breakdown.BuyingIntent),
				"coverage":           fmt.Sprintf("%.3f", opp.Breakdown.Coverage),
				"verdict_confidence": fmt.Sprintf("%.3f", opp.Breakdown.VerdictConfidence),
				"icp_hash":           opp.ICPHash,
				"researched_at":      opp.ResearchedAt.Format(time.RFC3339),
			},
			Trace:     trace,
			CreatedAt: now,
			UpdatedAt: now,
		}
		g.AddNode(oppNode)
		nodesAdded++

		if g.GetNode(candidateID) != nil {
			if err := g.AddRelationship(&graph.Relationship{
				ID:         graph.GenerateRelationshipID(candidateID, oppNode.ID, graph.RelTypeHasOpportunity),
				SourceID:   candidateID,
				TargetID:   oppNode.ID,
				Type:       graph.RelTypeHasOpportunity,
				Confidence: opp.Confidence,
				Trace:      trace,
				CreatedAt:  now,
			}); err == nil {
				relsAdded++
			}
		}
	}
	return nodesAdded, relsAdded
}

// StampMetadata updates graph metadata for the qualification pass.
func StampMetadata(g *graph.KnowledgeGraph) {
	g.Metadata.EngineVersion = engineVersion
	g.Metadata.UpdatedAt = time.Now().UTC()
}
