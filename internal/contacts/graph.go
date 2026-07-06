package contacts

import (
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

const engineVersion = "1.0.0"

// ApplyToGraph overlays verified contacts onto the knowledge graph: one
// contact node per person with a CONTACT_FOR edge to the candidate company,
// plus evidence nodes so every contact remains traceable to its source page.
func ApplyToGraph(g *graph.KnowledgeGraph, result *Result, modelName string) (nodesAdded, relsAdded int) {
	now := time.Now().UTC()
	trace := graph.TraceInfo{
		ExtractionID:  "contacts_" + now.Format("20060102_150405"),
		PromptVersion: "contacts-engine-v1",
		Model:         modelName,
	}

	for _, cc := range result.Companies {
		candidateID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, cc.CompanyID)
		for _, c := range cc.Contacts {
			contactNode := &graph.Node{
				ID:            c.ID,
				Type:          graph.NodeTypeContact,
				Value:         c.Name,
				CanonicalName: c.Name,
				Confidence:    c.Confidence,
				Properties: map[string]string{
					"company_id":  c.CompanyID,
					"role":        c.Role,
					"influence":   string(c.Influence),
					"profile_url": c.ProfileURL,
					"email":       c.Email,
					"reasons":     strings.Join(c.Reasons, " | "),
				},
				Trace:     trace,
				CreatedAt: now,
				UpdatedAt: now,
			}
			g.AddNode(contactNode)
			nodesAdded++

			if g.GetNode(candidateID) != nil {
				if err := g.AddRelationship(&graph.Relationship{
					ID:         graph.GenerateRelationshipID(contactNode.ID, candidateID, graph.RelTypeContactFor),
					SourceID:   contactNode.ID,
					TargetID:   candidateID,
					Type:       graph.RelTypeContactFor,
					Confidence: c.Confidence,
					Trace:      trace,
					CreatedAt:  now,
				}); err == nil {
					relsAdded++
				}
			}

			for i, ev := range c.Evidence {
				evNode := &graph.Node{
					ID:            graph.GenerateNodeID(graph.NodeTypeEvidence, fmt.Sprintf("%s_ev%d", c.ID, i)),
					Type:          graph.NodeTypeEvidence,
					Value:         ev.URL,
					CanonicalName: "Contact evidence: " + c.Name,
					Confidence:    c.Confidence,
					Properties: map[string]string{
						"url":          ev.URL,
						"snippet":      ev.Excerpt,
						"tier":         "1",
						"retrieved_at": ev.RetrievedAt.Format(time.RFC3339),
					},
					Trace:     trace,
					CreatedAt: now,
					UpdatedAt: now,
				}
				g.AddNode(evNode)
				nodesAdded++
				if err := g.AddRelationship(&graph.Relationship{
					ID:        graph.GenerateRelationshipID(contactNode.ID, evNode.ID, graph.RelTypeSupportedBy),
					SourceID:  contactNode.ID,
					TargetID:  evNode.ID,
					Type:      graph.RelTypeSupportedBy,
					Trace:     trace,
					CreatedAt: now,
				}); err == nil {
					relsAdded++
				}
			}
		}
	}
	return nodesAdded, relsAdded
}

// StampMetadata updates graph metadata for the contact discovery pass.
func StampMetadata(g *graph.KnowledgeGraph, modelName string) {
	g.Metadata.EngineVersion = engineVersion
	g.Metadata.ModelName = modelName
	g.Metadata.UpdatedAt = time.Now().UTC()
}
