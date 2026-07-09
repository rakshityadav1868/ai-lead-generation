package people

import (
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

const engineVersion = "1.0.0"

// ApplyToGraph overlays discovered people onto the knowledge graph: one contact
// node per person with a CONTACT_FOR edge to the candidate company. People reuse
// the existing contact node/edge types (they are contacts in the graph sense)
// and are tagged with source "people-engine" so they stay distinguishable from
// the website-only contacts engine's output.
func ApplyToGraph(g *graph.KnowledgeGraph, result *PeopleResult, modelName string) (nodesAdded, relsAdded int) {
	if g == nil || result == nil {
		return 0, 0
	}
	now := time.Now().UTC()
	trace := graph.TraceInfo{
		ExtractionID:    "people_" + now.Format("20060102_150405"),
		PromptVersion:   "people-engine-v1",
		Model:           modelName,
		SourceExtractor: "people-engine",
	}

	for _, cp := range result.Companies {
		candidateID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, cp.CompanyID)
		for _, p := range cp.People {
			node := &graph.Node{
				ID:            p.ID,
				Type:          graph.NodeTypeContact,
				Value:         p.Name,
				CanonicalName: p.Name,
				Confidence:    p.Confidence,
				Properties:    personProperties(p),
				Trace:         trace,
				CreatedAt:     now,
				UpdatedAt:     now,
			}
			g.AddNode(node)
			nodesAdded++

			if g.GetNode(candidateID) != nil {
				if err := g.AddRelationship(&graph.Relationship{
					ID:         graph.GenerateRelationshipID(node.ID, candidateID, graph.RelTypeContactFor),
					SourceID:   node.ID,
					TargetID:   candidateID,
					Type:       graph.RelTypeContactFor,
					Confidence: p.Confidence,
					Trace:      trace,
					CreatedAt:  now,
				}); err == nil {
					relsAdded++
				}
			}
		}
	}
	return nodesAdded, relsAdded
}

func personProperties(p Person) map[string]string {
	props := map[string]string{
		"source":     "people-engine",
		"company_id": p.CompanyID,
		"title":      p.Title,
		"linkedin":   p.LinkedIn,
		"website":    p.Website,
		"sources":    strings.Join(p.Sources, ","),
	}
	if e := p.Enrichment; e != nil {
		props["role"] = e.Role
		props["headline"] = e.Headline
		props["current_company"] = e.CurrentCompany
		props["location"] = e.Location
		props["payment_mentions"] = strings.Join(e.PaymentMentions, ",")
		props["technology_mentions"] = strings.Join(e.TechnologyMentions, ",")
		props["expansion_mentions"] = strings.Join(e.ExpansionMentions, ",")
		props["hiring_signals"] = strings.Join(e.HiringSignals, ",")
	}
	return props
}

// StampMetadata updates graph metadata for the people-enrichment pass.
func StampMetadata(g *graph.KnowledgeGraph, modelName string) {
	g.Metadata.EngineVersion = engineVersion
	g.Metadata.ModelName = modelName
	g.Metadata.UpdatedAt = time.Now().UTC()
}
