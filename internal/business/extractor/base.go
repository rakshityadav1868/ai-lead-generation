package extractor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// baseExtractor provides shared extraction logic for all concrete extractors.
// Each concrete extractor configures its name, prompt name, target page types,
// and entity type, then delegates to baseExtractor.run().
type baseExtractor struct {
	provider        llm.Provider
	promptManager   *prompts.Manager
	name            string
	promptName      string
	targetTypes     []types.PageType
	entityType      graph.NodeType
	skipIfNoTargets bool
	maxPromptTokens int
	rules           loader.SectionSelector
}

// run executes the extraction: selects relevant pages, builds the prompt,
// calls the LLM, parses the response, and returns structured results.
func (b *baseExtractor) run(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error) {
	// Select relevant pages.
	relevant := b.selectPages(pages)
	if len(relevant) == 0 {
		return &ExtractionResult{ExtractorName: b.name}, nil
	}

	systemPrompt, err := b.promptManager.Load(b.promptName)
	if err != nil {
		return nil, fmt.Errorf("%s extractor: %w", b.name, err)
	}
	systemPrompt += "\n\nCRITICAL: Extract only the most prominent, high-value entities and relationships. Limit output to a maximum of 8 entities and 8 relationships to avoid truncation. Focus on high precision and quality."

	// Build user prompt using rule-based section selector and token budget allocator.
	filteredMarkdown, originalInputChars, filteredInputChars, sectionCount := loader.SelectAndBudgetSections(relevant, b.rules, b.maxPromptTokens)

	var sb strings.Builder
	sb.WriteString("Analyze the following website pages:\n\n")
	sb.WriteString(filteredMarkdown)
	userPrompt := sb.String()

	// Call LLM.
	resp, err := b.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    4096,
		Temperature:  0.1,
	})
	if err != nil {
		return nil, fmt.Errorf("%s extractor: llm call failed: %w", b.name, err)
	}

	// Parse response.
	parsed, err := llm.ParseExtractionResponse(resp.Content)
	if err != nil {
		return nil, fmt.Errorf("%s extractor: parse failed: %w", b.name, err)
	}

	// Convert to extraction result.
	result := b.convertResult(parsed, resp.Usage)
	result.TokenUsage.InputChars = len(systemPrompt) + len(userPrompt)
	result.TokenUsage.PageCount = len(relevant)
	result.TokenUsage.OriginalInputChars = originalInputChars
	result.TokenUsage.FilteredInputChars = filteredInputChars
	result.TokenUsage.SectionCount = sectionCount
	if originalInputChars > 0 {
		result.TokenUsage.CompressionRatio = 100.0 * (1.0 - float64(filteredInputChars)/float64(originalInputChars))
	} else {
		result.TokenUsage.CompressionRatio = 0.0
	}
	return result, nil
}

// selectPages filters pages to those matching the extractor's target page types.
// If no targets are configured, all pages are included.
func (b *baseExtractor) selectPages(pages []loader.RankedPage) []loader.RankedPage {
	if len(b.targetTypes) == 0 {
		return pages
	}
	targetSet := make(map[types.PageType]bool, len(b.targetTypes))
	for _, t := range b.targetTypes {
		targetSet[t] = true
	}
	var result []loader.RankedPage
	for _, p := range pages {
		if targetSet[p.Result.PageType] {
			result = append(result, p)
		}
	}
	// If no pages match target types, fall back to homepage.
	if len(result) == 0 {
		for _, p := range pages {
			if p.Result.PageType == types.PageTypeHomepage {
				result = append(result, p)
				break
			}
		}
	}
	return result
}

// buildUserPrompt assembles page content into a structured user prompt.
func (b *baseExtractor) buildUserPrompt(pages []loader.RankedPage) string {
	var sb strings.Builder
	sb.WriteString("Analyze the following website pages:\n\n")

	for _, p := range pages {
		content := loader.PageContent(&p)
		if content == "" {
			continue
		}
		sb.WriteString(fmt.Sprintf("--- PAGE: %s [%s] ---\n", p.Result.URL, p.Result.PageType))
		// Truncate very long pages.
		if len(content) > 12000 {
			content = content[:12000] + "\n...[truncated]"
		}
		sb.WriteString(content)
		sb.WriteString("\n\n")
	}

	return sb.String()
}

// convertResult transforms parsed LLM output into an ExtractionResult with
// proper trace information.
func (b *baseExtractor) convertResult(parsed *llm.ExtractionResponse, usage llm.TokenUsage) *ExtractionResult {
	trace := graph.TraceInfo{
		ExtractionID:    fmt.Sprintf("%s_%d", b.name, usage.Latency.Milliseconds()),
		PromptVersion:   b.promptManager.PromptVersion(),
		Model:           usage.Model,
		SourceExtractor: b.name,
	}

	entities := make([]Entity, 0, len(parsed.Entities))
	for _, pe := range parsed.Entities {
		entities = append(entities, Entity{
			Type:       graph.NodeType(pe.Type),
			Value:      pe.Value,
			Properties: stringifyProperties(pe.Properties),
			Confidence: pe.Confidence,
			Evidence:   llm.ConvertEvidence(pe.Evidence),
			Trace:      trace,
		})
	}

	relationships := make([]RawRelationship, 0, len(parsed.Relationships))
	for _, pr := range parsed.Relationships {
		relationships = append(relationships, RawRelationship{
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

	usage.ExtractorName = b.name
	return &ExtractionResult{
		Entities:      entities,
		Relationships: relationships,
		ExtractorName: b.name,
		TokenUsage:    usage,
	}
}

func stringifyProperties(props map[string]any) map[string]string {
	if props == nil {
		return nil
	}
	out := make(map[string]string)
	for k, v := range props {
		if v == nil {
			continue
		}
		switch val := v.(type) {
		case string:
			out[k] = val
		case bool:
			if val {
				out[k] = "true"
			} else {
				out[k] = "false"
			}
		case int, int32, int64, float32, float64:
			out[k] = fmt.Sprintf("%v", val)
		default:
			bytes, err := json.Marshal(val)
			if err == nil {
				out[k] = string(bytes)
			} else {
				out[k] = fmt.Sprintf("%v", val)
			}
		}
	}
	return out
}

func (b *baseExtractor) SkipIfNoTargets() bool {
	return b.skipIfNoTargets
}

func (b *baseExtractor) MaxPromptTokens() int {
	return b.maxPromptTokens
}

func (b *baseExtractor) SelectionRules() loader.SectionSelector {
	return b.rules
}
