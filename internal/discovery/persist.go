package discovery

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// PersistCandidate writes a single discovered/merged company into the knowledge
// graph: the candidate-company node, its field- and post-evidence nodes (via
// AttachEvidence), and its buying-signal nodes and relationships.
//
// It is the persistence business logic factored out of Run so the streaming
// pipeline can persist companies incrementally, one batch at a time, without the
// orchestrator having to duplicate any of it. Run itself is left untouched.
//
// The node schema here is identical to the one Run builds inline, so a graph
// assembled batch-by-batch through PersistCandidate is equivalent to one built
// by the monolithic path.
func PersistCandidate(g *graph.KnowledgeGraph, c *merge.CandidateCompany) {
	if g == nil || c == nil {
		return
	}

	compID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, c.LinkedInURL)

	compNode := &graph.Node{
		ID:            compID,
		Type:          graph.NodeTypeCandidateCompany,
		Value:         c.LinkedInURL,
		CanonicalName: c.Name,
		Confidence:    c.ExtractionConfidence,
		Properties: map[string]string{
			"name":                  c.Name,
			"linkedin_url":          c.LinkedInURL,
			"website":               c.Website,
			"about":                 c.About,
			"description":           c.Description,
			"industry":              c.Industry,
			"employee_count":        ternaryStr(c.EmployeeCount != "", c.EmployeeCount, "Unknown"),
			"followers":             c.Followers,
			"headquarters":          c.Headquarters,
			"founded":               c.Founded,
			"company_type":          c.CompanyType,
			"specialities":          strings.Join(c.Specialities, ","),
			"signals":               strings.Join(c.Signals, "|"),
			"business_model":        c.BusinessModel,
			"technologies":          strings.Join(c.Technologies, ","),
			"buying_signals":        strings.Join(c.BuyingSignals, "|"),
			"products":              strings.Join(c.Products, ","),
			"services":              strings.Join(c.Services, ","),
			"liveness":              c.Liveness,
			"extraction_confidence": fmt.Sprintf("%d", c.ExtractionConfidence),
			"extraction_timestamp":  c.ExtractionTimestamp,
		},
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	// Coverage flags (mirrors Run so downstream readers see the same schema).
	isBMResolved := c.Description != "" || c.About != ""
	isIndustryResolved := c.Industry != ""
	isEmployeeResolved := c.EmployeeCount != ""
	isGeoResolved := c.Location != "" || c.Headquarters != ""

	compNode.Properties["coverage_business_model"] = ternaryStr(isBMResolved, "Resolved", "Unresolved")
	compNode.Properties["coverage_industry"] = ternaryStr(isIndustryResolved, "Resolved", "Unresolved")
	compNode.Properties["coverage_employee_size"] = ternaryStr(isEmployeeResolved, "Resolved", "Unresolved")
	compNode.Properties["coverage_geography"] = ternaryStr(isGeoResolved, "Resolved", "Unresolved")
	compNode.Properties["coverage_technology"] = ternaryStr(c.Website != "" || len(c.Specialities) > 0, "Resolved", "Unresolved")

	compNode.EvidenceIDs = make([]string, 0)
	compNode.Relationships = make([]string, 0)
	compNode.EvidenceIDs = appendUniqueSlice(compNode.EvidenceIDs, c.EvidenceIDs...)
	compNode.Relationships = appendUniqueSlice(compNode.Relationships, c.Relationships...)

	g.AddNode(compNode)

	// 1. Field evidence nodes and relationships.
	uniqueDomainsMap := make(map[string]bool)
	for fieldName, prov := range c.FieldProvenance {
		fieldVal := getFieldVal(*c, fieldName)
		if fieldVal == "" {
			continue
		}
		uniqueDomainsMap[prov.SourceDomain] = true
		evidenceID := AttachEvidence(g, compNode, fieldName, fieldVal, prov)
		if evidenceID != "" {
			prov.EvidenceID = evidenceID
			c.FieldProvenance[fieldName] = prov
			provJSON, _ := json.Marshal(prov)
			compNode.Properties[fieldName+"_provenance"] = string(provJSON)
		}
	}

	// 2. Post evidence nodes and relationships.
	for _, pe := range c.PostEvidences {
		uniqueDomainsMap[cleanDomain(pe.URL)] = true
		prov := parser.FieldProvenance{
			SourceURL:    pe.URL,
			SourceDomain: cleanDomain(pe.URL),
			Extractor:    "LinkedIn Post Resolution",
			Confidence:   pe.Confidence,
		}
		_ = AttachEvidence(g, compNode, "post_content", pe.Text, prov)
	}

	compNode.SourceCount = len(uniqueDomainsMap)
	compNode.Properties["independent_source_count"] = fmt.Sprintf("%d", len(uniqueDomainsMap))

	// 3. Buying-signal nodes and signal-to-evidence links.
	for _, sig := range c.Signals {
		sigID := graph.GenerateNodeID(graph.NodeTypeDiscoverySignal, sig)
		if _, exists := g.Nodes[sigID]; !exists {
			sigNode := &graph.Node{
				ID:            sigID,
				Type:          graph.NodeTypeDiscoverySignal,
				Value:         sig,
				CanonicalName: sig,
				Confidence:    85,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
			}
			g.AddNode(sigNode)
		}

		var signalEvIDs []string
		for field, prov := range c.FieldProvenance {
			lowSig := strings.ToLower(sig)
			lowField := strings.ToLower(field)
			if strings.Contains(lowSig, "hiring") && lowField == "specialties" {
				signalEvIDs = append(signalEvIDs, prov.EvidenceID)
			}
			if strings.Contains(lowSig, "tech") && (lowField == "specialties" || lowField == "about" || lowField == "description") {
				signalEvIDs = append(signalEvIDs, prov.EvidenceID)
			}
		}
		for _, pe := range c.PostEvidences {
			postEvID := GenerateDeterministicEvidenceID(pe.URL, "post_content", pe.Text)
			for _, s := range pe.BuyingSignals {
				if strings.EqualFold(s, sig) {
					signalEvIDs = append(signalEvIDs, postEvID)
				}
			}
		}
		if len(signalEvIDs) == 0 {
			if p, ok := c.FieldProvenance["name"]; ok {
				signalEvIDs = append(signalEvIDs, p.EvidenceID)
			}
		}

		relID := graph.GenerateRelationshipID(compID, sigID, graph.RelTypeShowsBuyingSignal)
		_ = g.AddRelationship(&graph.Relationship{
			ID:          relID,
			SourceID:    compID,
			TargetID:    sigID,
			Type:        graph.RelTypeShowsBuyingSignal,
			Confidence:  85,
			EvidenceIDs: signalEvIDs,
			CreatedAt:   time.Now().UTC(),
		})

		hasSigID := graph.GenerateRelationshipID(compID, sigID, graph.RelTypeHasSignal)
		_ = g.AddRelationship(&graph.Relationship{
			ID:          hasSigID,
			SourceID:    compID,
			TargetID:    sigID,
			Type:        graph.RelTypeHasSignal,
			Confidence:  85,
			EvidenceIDs: signalEvIDs,
			CreatedAt:   time.Now().UTC(),
		})
	}
}

// PersistBatch persists every candidate in a DiscoveryBatch into the graph.
func PersistBatch(g *graph.KnowledgeGraph, batch DiscoveryBatch) {
	for i := range batch.Candidates {
		PersistCandidate(g, &batch.Candidates[i].Company)
	}
}

// PruneEmptyCompanyNodes removes candidate company nodes that have zero evidence IDs.
// These are placeholder nodes that were created but never enriched with real data.
// Returns the count of pruned nodes.
func PruneEmptyCompanyNodes(g *graph.KnowledgeGraph) int {
	if g == nil {
		return 0
	}
	pruned := 0
	for id, node := range g.Nodes {
		if node.Type == graph.NodeTypeCandidateCompany && len(node.EvidenceIDs) == 0 {
			delete(g.Nodes, id)
			pruned++
		}
	}
	return pruned
}

