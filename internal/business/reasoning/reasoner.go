package reasoning

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// CrossPageReason performs Pass 3 of the reasoning pipeline. It correlates
// entities extracted from different pages, identifies cross-page insights,
// and flags contradictions.
func CrossPageReason(
	ctx context.Context,
	provider llm.Provider,
	pm *prompts.Manager,
	entities []extractor.Entity,
	relationships []extractor.RawRelationship,
	pages []loader.RankedPage,
) (*CrossPageResult, error) {
	result := &CrossPageResult{
		Entities:      entities,
		Relationships: relationships,
	}

	// If there are no entities or pages, nothing to reason about.
	if len(entities) == 0 || len(pages) == 0 {
		return result, nil
	}

	// Prepare a summary of current entities and relationships for the LLM.
	summary := buildGraphSummary(entities, relationships)

	// Load reasoner prompt template.
	systemPrompt, err := pm.Load("reasoner")
	if err != nil {
		return nil, fmt.Errorf("cross-page reasoner: %w", err)
	}

	// Construct user prompt.
	userPrompt := fmt.Sprintf("Graph Summary:\n%s\n\nWebsite Pages:\n", summary)
	var sb strings.Builder
	sb.WriteString(userPrompt)
	for _, p := range pages {
		content := loader.PageContent(&p)
		if content != "" {
			sb.WriteString(fmt.Sprintf("--- PAGE: %s [%s] ---\n", p.Result.URL, p.Result.PageType))
			if len(content) > 3000 {
				content = content[:3000] + "\n...[truncated]"
			}
			sb.WriteString(content)
			sb.WriteString("\n\n")
		}
	}
	userPrompt = sb.String()

	// Call LLM for cross-page reasoning.
	resp, err := provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    4096,
		Temperature:  0.1,
	})
	if err != nil {
		return nil, fmt.Errorf("cross-page reasoner: llm call failed: %w", err)
	}

	// Parse response.
	parsed, err := llm.ParseReasonerResponse(resp.Content)
	if err != nil {
		return nil, fmt.Errorf("cross-page reasoner: parse failed: %w", err)
	}

	// Apply reclassifications (e.g., changing node types if misclassified).
	applyReclassifications(result, parsed.Reclassifications)

	// Add inferred relationships.
	trace := graph.TraceInfo{
		ReasoningPass:   "cross_page_reasoning",
		PromptVersion:   pm.PromptVersion(),
		SourceExtractor: "reasoner",
	}

	for _, pr := range parsed.InferredRelationships {
		result.Relationships = append(result.Relationships, extractor.RawRelationship{
			SourceValue: pr.SourceValue,
			SourceType:  graph.NodeType(pr.SourceType),
			TargetValue: pr.TargetValue,
			TargetType:  graph.NodeType(pr.TargetType),
			RelType:     graph.RelationType(pr.RelType),
			Confidence:  pr.Confidence,
			Evidence:    llm.ConvertEvidence(pr.Evidence),
			Trace:       trace,
		})
	}

	result.Insights = parsed.Insights
	result.Contradictions = parsed.Contradictions

	return result, nil
}

func buildGraphSummary(entities []extractor.Entity, relationships []extractor.RawRelationship) string {
	var sb strings.Builder
	sb.WriteString("Entities:\n")
	for _, e := range entities {
		sb.WriteString(fmt.Sprintf("- [%s] %s (Confidence: %d)\n", e.Type, e.Value, e.Confidence))
		if len(e.Properties) > 0 {
			propsJSON, _ := json.Marshal(e.Properties)
			sb.WriteString(fmt.Sprintf("  Properties: %s\n", string(propsJSON)))
		}
	}
	sb.WriteString("\nRelationships:\n")
	for _, r := range relationships {
		sb.WriteString(fmt.Sprintf("- %s [%s] -> %s [%s] (%s, Confidence: %d)\n",
			r.SourceValue, r.SourceType, r.TargetValue, r.TargetType, r.RelType, r.Confidence))
	}
	return sb.String()
}

func applyReclassifications(res *CrossPageResult, reclassifications []llm.Reclassification) {
	reclassMap := make(map[string]graph.NodeType)
	for _, r := range reclassifications {
		reclassMap[strings.ToLower(r.EntityValue)] = graph.NodeType(r.NewType)
	}

	// Update entity types.
	for i, e := range res.Entities {
		if newType, ok := reclassMap[strings.ToLower(e.Value)]; ok {
			res.Entities[i].Type = newType
		}
	}

	// Update relationship endpoints.
	for i, r := range res.Relationships {
		if newType, ok := reclassMap[strings.ToLower(r.SourceValue)]; ok {
			res.Relationships[i].SourceType = newType
		}
		if newType, ok := reclassMap[strings.ToLower(r.TargetValue)]; ok {
			res.Relationships[i].TargetType = newType
		}
	}
}
