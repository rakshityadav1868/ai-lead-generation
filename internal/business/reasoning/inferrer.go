package reasoning

import (
	"context"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// InferRelationships performs Pass 2 of the reasoning pipeline. It infers
// implicit relationships from entity co-occurrence and uses the LLM to resolve
// ambiguities (e.g., integration vs competitor).
func InferRelationships(
	ctx context.Context,
	provider llm.Provider,
	pm *prompts.Manager,
	entities []extractor.Entity,
	existingRels []extractor.RawRelationship,
	pages []loader.RankedPage,
) (*InferenceResult, error) {
	result := &InferenceResult{
		Relationships: make([]extractor.RawRelationship, len(existingRels)),
	}
	copy(result.Relationships, existingRels)

	// Check for entities that might be misclassified (integration vs competitor).
	integrations := filterByType(entities, graph.NodeTypeIntegration)
	competitors := filterByType(entities, graph.NodeTypeCompetitor)

	// Find overlap — same entity classified as both integration and competitor.
	overlapping := findOverlapping(integrations, competitors)

	if len(overlapping) > 0 {
		// Use LLM to resolve ambiguity.
		reclassifications, err := resolveAmbiguity(ctx, provider, pm, overlapping, pages)
		if err != nil {
			// Non-fatal: keep original classifications.
			return result, nil
		}
		result.Reclassifications = reclassifications
	}

	// Infer company → product relationships if not already present.
	companyEntities := filterByType(entities, graph.NodeTypeCompany)
	productEntities := filterByType(entities, graph.NodeTypeProduct)
	for _, company := range companyEntities {
		for _, product := range productEntities {
			if !hasRelationship(result.Relationships, company.Value, product.Value, graph.RelTypeOffers) {
				result.Relationships = append(result.Relationships, extractor.RawRelationship{
					SourceValue: company.Value,
					SourceType:  graph.NodeTypeCompany,
					TargetValue: product.Value,
					TargetType:  graph.NodeTypeProduct,
					RelType:     graph.RelTypeOffers,
					Confidence:  60,
					Evidence:    mergeEvidence(company.Evidence, product.Evidence),
					Trace: graph.TraceInfo{
						ReasoningPass:   "relationship_inference",
						PromptVersion:   pm.PromptVersion(),
						SourceExtractor: "inferrer",
					},
				})
			}
		}
	}

	// Infer product → industry relationships.
	industries := filterByType(entities, graph.NodeTypeIndustry)
	for _, product := range productEntities {
		for _, industry := range industries {
			if !hasRelationship(result.Relationships, product.Value, industry.Value, graph.RelTypeTargets) {
				result.Relationships = append(result.Relationships, extractor.RawRelationship{
					SourceValue: product.Value,
					SourceType:  graph.NodeTypeProduct,
					TargetValue: industry.Value,
					TargetType:  graph.NodeTypeIndustry,
					RelType:     graph.RelTypeTargets,
					Confidence:  50,
					Evidence:    mergeEvidence(product.Evidence, industry.Evidence),
					Trace: graph.TraceInfo{
						ReasoningPass:   "relationship_inference",
						PromptVersion:   pm.PromptVersion(),
						SourceExtractor: "inferrer",
					},
				})
			}
		}
	}

	return result, nil
}

// filterByType returns entities matching the given type.
func filterByType(entities []extractor.Entity, nodeType graph.NodeType) []extractor.Entity {
	var result []extractor.Entity
	for _, e := range entities {
		if e.Type == nodeType {
			result = append(result, e)
		}
	}
	return result
}

// findOverlapping finds entities that appear as both integrations and competitors.
func findOverlapping(integrations, competitors []extractor.Entity) []string {
	intNames := make(map[string]bool)
	for _, e := range integrations {
		intNames[normalizeString(e.Value)] = true
	}
	var overlap []string
	for _, e := range competitors {
		if intNames[normalizeString(e.Value)] {
			overlap = append(overlap, e.Value)
		}
	}
	return overlap
}

// hasRelationship checks if a relationship already exists between source and target.
func hasRelationship(rels []extractor.RawRelationship, source, target string, relType graph.RelationType) bool {
	srcNorm := normalizeString(source)
	tgtNorm := normalizeString(target)
	for _, r := range rels {
		if normalizeString(r.SourceValue) == srcNorm &&
			normalizeString(r.TargetValue) == tgtNorm &&
			r.RelType == relType {
			return true
		}
	}
	return false
}

// mergeEvidence combines evidence from two entities, capping at 3 entries.
func mergeEvidence(a, b []graph.Evidence) []graph.Evidence {
	combined := make([]graph.Evidence, 0, len(a)+len(b))
	combined = append(combined, a...)
	combined = append(combined, b...)
	if len(combined) > 3 {
		combined = combined[:3]
	}
	return combined
}

// resolveAmbiguity uses the LLM to determine whether overlapping entities
// are integrations or competitors.
func resolveAmbiguity(
	ctx context.Context,
	provider llm.Provider,
	pm *prompts.Manager,
	overlapping []string,
	pages []loader.RankedPage,
) ([]llm.Reclassification, error) {
	prompt := fmt.Sprintf(`The following entities were classified as BOTH integrations and competitors.
Determine the correct classification for each.

Entities: %s

Return a JSON array of reclassifications:
[
  {
    "entity_value": "Name",
    "old_type": "integration",
    "new_type": "competitor",
    "confidence": 80,
    "reasoning": "Why"
  }
]

Only reclassify if there is strong evidence. If uncertain, keep the original classification.`, strings.Join(overlapping, ", "))

	resp, err := provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: "You are a business analyst resolving entity classification ambiguities.",
		UserPrompt:   prompt,
		MaxTokens:    2048,
		Temperature:  0.1,
	})
	if err != nil {
		return nil, err
	}

	parsed, err := llm.ParseReasonerResponse(fmt.Sprintf(`{"reclassifications": %s, "inferred_relationships": [], "insights": [], "contradictions": []}`, resp.Content))
	if err != nil {
		return nil, err
	}

	return parsed.Reclassifications, nil
}
