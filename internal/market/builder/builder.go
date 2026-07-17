// Package builder converts MarketInferences into typed graph nodes and
// relationships, conforming to the redesigned high-fidelity Knowledge Graph
// architecture: Company -> Product -> Capability -> Evidence -> Inference -> Market Insight.
package builder

import (
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/research"
)

const (
	extractorName = "market_understanding_engine"
	promptVersion = "1.2.0"
)

// Builder applies MarketInferences to an existing KnowledgeGraph.
type Builder struct {
	minConfidence int
}

// New creates a Builder. minConfidence is the minimum score for a node to be added.
func New(minConfidence int) *Builder {
	return &Builder{minConfidence: minConfidence}
}

// Apply writes all inferences conforming to the target graph architecture:
// Company -> Product -> Capability -> Evidence -> Inference -> Market Insight.
// Every Insight is explainable and traversable back to the Evidence and URL.
func (b *Builder) Apply(g *graph.KnowledgeGraph, inferences *research.MarketInferences, validatedFacts []research.ValidatedFact) (nodesAdded, relsAdded int) {
	companies := g.GetNodesByType(graph.NodeTypeCompany)
	if len(companies) == 0 {
		return 0, 0
	}
	company := companies[0]

	products := g.GetNodesByType(graph.NodeTypeProduct)
	var product *graph.Node
	if len(products) > 0 {
		product = products[0]
	} else {
		// Fallback: create a placeholder product for the company if none exists
		productID := graph.GenerateNodeID(graph.NodeTypeProduct, company.Value+" Core Product")
		product = &graph.Node{
			ID:            productID,
			Type:          graph.NodeTypeProduct,
			Value:         company.Value + " Core Product",
			CanonicalName: company.Value + " Core Product",
			Confidence:    100,
			CreatedAt:     time.Now().UTC(),
			UpdatedAt:     time.Now().UTC(),
		}
		g.AddNode(product)
		nodesAdded++

		// Link Company -> OFFERS -> Product
		relID := graph.GenerateRelationshipID(company.ID, productID, graph.RelTypeOffers)
		rel := &graph.Relationship{
			ID:         relID,
			SourceID:   company.ID,
			TargetID:   productID,
			Type:       graph.RelTypeOffers,
			Confidence: 100,
			CreatedAt:  time.Now().UTC(),
		}
		_ = g.AddRelationship(rel)
		relsAdded++
	}

	now := time.Now().UTC()

	// Map fact IDs to validated facts for snippet retrieval.
	factMap := make(map[string]research.ValidatedFact)
	for _, f := range validatedFacts {
		factMap[f.ID] = f
	}

	// Helper to add the target architecture sub-graph for an inferred item.
	addRedesignedGraph := func(nodeType graph.NodeType, relType graph.RelationType, item research.InferredItem) {
		if item.Value == "" || item.Confidence < b.minConfidence {
			return
		}

		// 1. Resolve and verify supporting evidence first.
		var evidenceNodesToCreate []*graph.Node
		var evidenceIDs []string
		for _, factID := range item.SupportingEvidenceIDs {
			fact, ok := factMap[factID]
			if !ok {
				continue
			}

			evidenceValue := fact.Fact
			if evidenceValue == "" {
				evidenceValue = fact.Snippet
			}
			if len(evidenceValue) > 100 {
				evidenceValue = evidenceValue[:97] + "..."
			}

			// Content-addressed stable ID: Hash of URL + Snippet
			evidenceNodeID := graph.GenerateNodeID(graph.NodeTypeEvidence, fact.SourceURL+"|"+fact.Snippet)
			evidenceNode := &graph.Node{
				ID:            evidenceNodeID,
				Type:          graph.NodeTypeEvidence,
				Value:         evidenceValue,
				CanonicalName: evidenceValue,
				Confidence:    fact.Confidence,
				Properties: map[string]string{
					"url":       fact.SourceURL,
					"snippet":   fact.Snippet,
					"category":  fact.Category,
					"reasoning": fact.Reasoning,
				},
				CreatedAt: now,
				UpdatedAt: now,
			}
			evidenceNodesToCreate = append(evidenceNodesToCreate, evidenceNode)
			evidenceIDs = append(evidenceIDs, evidenceNodeID)
		}

		// If no validated evidence supports this item, discard it to avoid orphans and hallucination.
		if len(evidenceIDs) == 0 {
			return
		}

		// 2. Create Market Insight Node
		insightID := graph.GenerateNodeID(nodeType, item.Value)
		insightNode := &graph.Node{
			ID:            insightID,
			Type:          nodeType,
			Value:         item.Value,
			CanonicalName: item.Value,
			Confidence:    clamp(item.Confidence),
			Properties: map[string]string{
				"reasoning":               item.Reasoning,
				"inferred":                "true",
				"source":                  extractorName,
				"inference_type":          string(nodeType),
				"confidence":              fmt.Sprintf("%d", item.Confidence),
				"supporting_evidence_ids": strings.Join(item.SupportingEvidenceIDs, ", "),
				"source_urls":             strings.Join(item.SourceURLs, ", "),
				"generated_from":          item.GeneratedFrom,
			},
			Trace: graph.TraceInfo{
				ExtractionID:    fmt.Sprintf("%s_%s", extractorName, nodeType),
				ReasoningPass:   string(nodeType),
				PromptVersion:   promptVersion,
				Model:           "market_engine",
				SourceExtractor: extractorName,
			},
			CreatedAt: now,
			UpdatedAt: now,
		}

		// 3. Create Inference Node
		inferenceValue := "Inferred: " + item.Value
		inferenceID := graph.GenerateNodeID(graph.NodeTypeInference, inferenceValue)
		inferenceNode := &graph.Node{
			ID:            inferenceID,
			Type:          graph.NodeTypeInference,
			Value:         inferenceValue,
			CanonicalName: inferenceValue,
			Confidence:    clamp(item.Confidence),
			Properties: map[string]string{
				"reasoning":      item.Reasoning,
				"generated_from": item.GeneratedFrom,
			},
			CreatedAt: now,
			UpdatedAt: now,
		}

		// 4. Create Capability Node
		capabilityValue := item.Capability
		if capabilityValue == "" {
			capabilityValue = item.Value + " Capability"
			if item.GeneratedFrom != "" {
				capabilityValue = item.GeneratedFrom + " Capability"
			}
		}
		capabilityID := graph.GenerateNodeID(graph.NodeTypeCapability, capabilityValue)
		capabilityNode := &graph.Node{
			ID:            capabilityID,
			Type:          graph.NodeTypeCapability,
			Value:         capabilityValue,
			CanonicalName: capabilityValue,
			Confidence:    clamp(item.Confidence),
			Properties: map[string]string{
				"source": extractorName,
			},
			CreatedAt: now,
			UpdatedAt: now,
		}

		g.AddNode(insightNode)
		g.AddNode(inferenceNode)
		g.AddNode(capabilityNode)
		nodesAdded += 3

		// Add all validated evidence nodes and link them
		for idx, evidenceNode := range evidenceNodesToCreate {
			g.AddNode(evidenceNode)
			nodesAdded++

			fact := factMap[item.SupportingEvidenceIDs[idx]]

			// Link Evidence -> SUPPORTS -> Capability
			relEvidenceCapID := graph.GenerateRelationshipID(evidenceNode.ID, capabilityID, graph.RelTypeSupports)
			relEvidenceCap := &graph.Relationship{
				ID:         relEvidenceCapID,
				SourceID:   evidenceNode.ID,
				TargetID:   capabilityID,
				Type:       graph.RelTypeSupports,
				Confidence: fact.Confidence,
				CreatedAt:  now,
			}
			_ = g.AddRelationship(relEvidenceCap)
			relsAdded++

			// Link Evidence -> SUPPORTS -> Inference
			relEvidenceInfID := graph.GenerateRelationshipID(evidenceNode.ID, inferenceID, graph.RelTypeSupports)
			relEvidenceInf := &graph.Relationship{
				ID:         relEvidenceInfID,
				SourceID:   evidenceNode.ID,
				TargetID:   inferenceID,
				Type:       graph.RelTypeSupports,
				Confidence: fact.Confidence,
				CreatedAt:  now,
			}
			_ = g.AddRelationship(relEvidenceInf)
			relsAdded++

			// Link Evidence -> SUPPORTS -> Market Insight (direct edge)
			relEvidenceInsightID := graph.GenerateRelationshipID(evidenceNode.ID, insightID, graph.RelTypeSupports)
			relEvidenceInsight := &graph.Relationship{
				ID:         relEvidenceInsightID,
				SourceID:   evidenceNode.ID,
				TargetID:   insightID,
				Type:       graph.RelTypeSupports,
				Confidence: fact.Confidence,
				CreatedAt:  now,
			}
			_ = g.AddRelationship(relEvidenceInsight)
			relsAdded++
		}

		// Update EvidenceIDs list in nodes
		insightNode.EvidenceIDs = append(insightNode.EvidenceIDs, evidenceIDs...)
		inferenceNode.EvidenceIDs = append(inferenceNode.EvidenceIDs, evidenceIDs...)
		capabilityNode.EvidenceIDs = append(capabilityNode.EvidenceIDs, evidenceIDs...)

		// 5. Connect Product -> USES -> Capability
		relProductCapID := graph.GenerateRelationshipID(product.ID, capabilityID, graph.RelTypeUses)
		relProductCap := &graph.Relationship{
			ID:          relProductCapID,
			SourceID:    product.ID,
			TargetID:    capabilityID,
			Type:        graph.RelTypeUses,
			Confidence:  clamp(item.Confidence),
			EvidenceIDs: evidenceIDs,
			CreatedAt:   now,
		}
		_ = g.AddRelationship(relProductCap)
		relsAdded++

		// 6. Connect Inference -> SUPPORTS -> Market Insight
		relInfInsightID := graph.GenerateRelationshipID(inferenceID, insightID, graph.RelTypeSupports)
		relInfInsight := &graph.Relationship{
			ID:          relInfInsightID,
			SourceID:    inferenceID,
			TargetID:    insightID,
			Type:        graph.RelTypeSupports,
			Confidence:  clamp(item.Confidence),
			EvidenceIDs: evidenceIDs,
			CreatedAt:   now,
		}
		_ = g.AddRelationship(relInfInsight)
		relsAdded++

		// 7. Connect Company -> relType -> Market Insight (direct edge for compatibility)
		relCompanyInsightID := graph.GenerateRelationshipID(company.ID, insightID, relType)
		relCompanyInsight := &graph.Relationship{
			ID:          relCompanyInsightID,
			SourceID:    company.ID,
			TargetID:    insightID,
			Type:        relType,
			Confidence:  clamp(item.Confidence),
			EvidenceIDs: evidenceIDs,
			CreatedAt:   now,
		}
		_ = g.AddRelationship(relCompanyInsight)
		relsAdded++
	}

	// Apply target architecture for all inference arrays.
	for _, item := range inferences.PrimaryIndustries {
		addRedesignedGraph(graph.NodeTypeIndustry, graph.RelTypeTargets, item)
	}
	for _, item := range inferences.SecondaryIndustries {
		addRedesignedGraph(graph.NodeTypeIndustry, graph.RelTypeTargets, item)
	}
	for _, item := range inferences.ICP.EmployeeSizeRanges {
		addRedesignedGraph(graph.NodeTypeMarketSegment, graph.RelTypeTargets, item)
	}
	for _, item := range inferences.ICP.Regions {
		addRedesignedGraph(graph.NodeTypeRegion, graph.RelTypeDeployedIn, item)
	}
	for _, item := range inferences.ICP.Departments {
		addRedesignedGraph(graph.NodeTypeDepartment, graph.RelTypeTargets, item)
	}
	for _, item := range inferences.ICP.TechnicalMaturity {
		addRedesignedGraph(graph.NodeTypeTechnicalMaturity, graph.RelTypeHasTechnicalMaturity, item)
	}
	for _, item := range inferences.BuyingTriggers {
		addRedesignedGraph(graph.NodeTypeBuyingTrigger, graph.RelTypeTriggersDemand, item)
	}
	for _, item := range inferences.PainTriggers {
		addRedesignedGraph(graph.NodeTypePainTrigger, graph.RelTypeHasPain, item)
	}
	for _, item := range inferences.NegativeTargets {
		addRedesignedGraph(graph.NodeTypeNegativeTarget, graph.RelTypeExcludes, item)
	}
	for _, item := range inferences.SearchStrategies {
		addRedesignedGraph(graph.NodeTypeSearchStrategy, graph.RelTypeSuggestsStrategy, item)
	}
	for _, item := range inferences.Competitors {
		addRedesignedGraph(graph.NodeTypeCompetitor, graph.RelTypeCompetesWith, item)
	}

	// Tech signals - Technology nodes with TARGETS relationship
	for _, ts := range inferences.TechSignals {
		if ts.Technology == "" || ts.Confidence < b.minConfidence {
			continue
		}
		itemWrapper := research.InferredItem{
			Value:                 ts.Technology,
			Confidence:            ts.Confidence,
			Reasoning:             ts.Reasoning,
			SupportingEvidenceIDs: ts.SupportingEvidenceIDs,
			SourceURLs:            ts.SourceURLs,
			GeneratedFrom:         ts.GeneratedFrom,
		}
		addRedesignedGraph(graph.NodeTypeTechnology, graph.RelTypeTargets, itemWrapper)
	}

	return nodesAdded, relsAdded
}

func clamp(c int) int {
	if c < 0 {
		return 0
	}
	if c > 100 {
		return 100
	}
	return c
}
