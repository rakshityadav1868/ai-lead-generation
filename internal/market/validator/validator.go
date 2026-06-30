// Package validator validates the Market Knowledge Graph after the builder
// has applied all inferences. It enforces minimum node counts and structural
// rules specific to the redesigned target graph architecture.
package validator

import (
	"fmt"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// ValidationIssue describes a single problem found during validation.
type ValidationIssue struct {
	Severity string // "warning" or "error"
	Message  string
}

// Validate checks the market graph for structural completeness and architecture integrity.
func Validate(g *graph.KnowledgeGraph) []ValidationIssue {
	var issues []ValidationIssue

	// 1. Base graph validation.
	for _, ve := range g.Validate() {
		issues = append(issues, ValidationIssue{
			Severity: ve.Severity,
			Message:  ve.Message,
		})
	}

	// 2. Market-specific: should have at least one industry node if evidence exists.
	if len(g.GetNodesByType(graph.NodeTypeIndustry)) == 0 && len(g.GetNodesByType(graph.NodeTypeEvidence)) > 0 {
		issues = append(issues, ValidationIssue{
			Severity: "warning",
			Message:  "market graph has no industry nodes — industry reasoner may have failed",
		})
	}

	// 3. Structural checks for target architecture:
	// Company -> Product -> Capability -> Evidence -> Inference -> Market Insight.
	
	// Map relationships by source and target.
	fromMap := make(map[string][]*graph.Relationship)
	toMap := make(map[string][]*graph.Relationship)
	for _, rel := range g.Relationships {
		fromMap[rel.SourceID] = append(fromMap[rel.SourceID], rel)
		toMap[rel.TargetID] = append(toMap[rel.TargetID], rel)
	}

	// Rule: Every Inference node must have at least one incoming SUPPORTS relationship from an Evidence node.
	for _, inf := range g.GetNodesByType(graph.NodeTypeInference) {
		incoming := toMap[inf.ID]
		hasEvidenceSupport := false
		for _, rel := range incoming {
			if rel.Type == graph.RelTypeSupports {
				if src := g.GetNode(rel.SourceID); src != nil && src.Type == graph.NodeTypeEvidence {
					hasEvidenceSupport = true
					break
				}
			}
		}
		if !hasEvidenceSupport {
			issues = append(issues, ValidationIssue{
				Severity: "error",
				Message:  fmt.Sprintf("inference node %q is not supported by any evidence node", inf.Value),
			})
		}
	}

	// Rule: Every Market Insight (BuyingTrigger, PainTrigger, NegativeTarget, SearchStrategy) must
	// have at least one incoming SUPPORTS relationship from an Inference node.
	insightTypes := map[graph.NodeType]bool{
		graph.NodeTypeBuyingTrigger:  true,
		graph.NodeTypePainTrigger:    true,
		graph.NodeTypeNegativeTarget: true,
		graph.NodeTypeSearchStrategy: true,
		graph.NodeTypeCompetitor:     true,
	}
	for id, node := range g.Nodes {
		if insightTypes[node.Type] {
			incoming := toMap[id]
			hasInferenceSupport := false
			for _, rel := range incoming {
				if rel.Type == graph.RelTypeSupports {
					if src := g.GetNode(rel.SourceID); src != nil && src.Type == graph.NodeTypeInference {
						hasInferenceSupport = true
						break
					}
				}
			}
			// Only warning because business engine nodes might not have inference support (yet).
			if !hasInferenceSupport && len(g.GetNodesByType(graph.NodeTypeEvidence)) > 0 {
				issues = append(issues, ValidationIssue{
					Severity: "warning",
					Message:  fmt.Sprintf("market insight node %q has no incoming support from an inference node", node.Value),
				})
			}
		}
	}

	return issues
}
