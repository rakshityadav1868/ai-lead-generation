package outreach

import (
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

const engineVersion = "1.0.0"

// ApplyToGraph overlays drafts onto the knowledge graph: one outreach node per
// draft with GENERATED_OUTREACH from the company and ADDRESSED_TO toward the
// contact. Evidence citations travel as SUPPORTED_BY edges so every message
// remains traceable to research evidence (PRD Vol 4 acceptance criteria).
func ApplyToGraph(g *graph.KnowledgeGraph, result *Result, modelName string) (nodesAdded, relsAdded int) {
	now := time.Now().UTC()
	trace := graph.TraceInfo{
		ExtractionID:  "outreach_" + now.Format("20060102_150405"),
		PromptVersion: "outreach-engine-v1",
		Model:         modelName,
	}

	for _, d := range result.Drafts {
		companyNodeID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, d.CompanyID)
		outreachNode := &graph.Node{
			ID:            graph.GenerateNodeID(graph.NodeTypeOutreach, d.ID),
			Type:          graph.NodeTypeOutreach,
			Value:         d.ColdEmail.Subject,
			CanonicalName: "Outreach: " + d.CompanyName + " → " + d.ContactName,
			Confidence:    80,
			Properties: map[string]string{
				"draft_id":     d.ID,
				"company_id":   d.CompanyID,
				"contact_name": d.ContactName,
				"contact_role": d.ContactRole,
				"subject":      d.ColdEmail.Subject,
				"status":       string(d.Status),
				"generated_at": d.GeneratedAt.Format(time.RFC3339),
				"citations":    strings.Join(citedIDs(d), ", "),
			},
			Trace:     trace,
			CreatedAt: now,
			UpdatedAt: now,
		}
		g.AddNode(outreachNode)
		nodesAdded++

		if g.GetNode(companyNodeID) != nil {
			if err := g.AddRelationship(&graph.Relationship{
				ID:        graph.GenerateRelationshipID(companyNodeID, outreachNode.ID, graph.RelTypeGeneratedOutreach),
				SourceID:  companyNodeID,
				TargetID:  outreachNode.ID,
				Type:      graph.RelTypeGeneratedOutreach,
				Trace:     trace,
				CreatedAt: now,
			}); err == nil {
				relsAdded++
			}
		}
		if d.ContactID != "" && g.GetNode(d.ContactID) != nil {
			if err := g.AddRelationship(&graph.Relationship{
				ID:        graph.GenerateRelationshipID(outreachNode.ID, d.ContactID, graph.RelTypeAddressedTo),
				SourceID:  outreachNode.ID,
				TargetID:  d.ContactID,
				Type:      graph.RelTypeAddressedTo,
				Trace:     trace,
				CreatedAt: now,
			}); err == nil {
				relsAdded++
			}
		}
		for _, ref := range d.Evidence {
			evNodeID := graph.GenerateNodeID(graph.NodeTypeEvidence, ref.EvidenceID)
			if g.GetNode(evNodeID) == nil {
				continue // evidence node exists only in graphs carrying the research overlay
			}
			if err := g.AddRelationship(&graph.Relationship{
				ID:        graph.GenerateRelationshipID(outreachNode.ID, evNodeID, graph.RelTypeSupportedBy),
				SourceID:  outreachNode.ID,
				TargetID:  evNodeID,
				Type:      graph.RelTypeSupportedBy,
				Trace:     trace,
				CreatedAt: now,
			}); err == nil {
				relsAdded++
			}
		}
	}
	return nodesAdded, relsAdded
}

func citedIDs(d Draft) []string {
	ids := make([]string, 0, len(d.Evidence))
	for _, ref := range d.Evidence {
		ids = append(ids, ref.EvidenceID)
	}
	return ids
}

// StampMetadata updates graph metadata for the outreach pass.
func StampMetadata(g *graph.KnowledgeGraph, modelName string) {
	g.Metadata.EngineVersion = engineVersion
	g.Metadata.ModelName = modelName
	g.Metadata.UpdatedAt = time.Now().UTC()
}
