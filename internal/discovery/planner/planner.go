package planner

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type Planner struct {
	provider llm.Provider
}

func New(provider llm.Provider) *Planner {
	return &Planner{
		provider: provider,
	}
}

const plannerSystemPrompt = `You are a Go-To-Market (GTM) SDR Lead and Sales Architect.
Your task is to analyze the provided Business Knowledge Graph and Market Knowledge Graph to output a structured GTM Planner Strategy.

Your output MUST be a single, valid JSON object with the following structure:
{
    "vendor_summary": "1-2 sentence summary of what this vendor does and sells",
    "company_queries": [
       {
          "query": "search term targeting LinkedIn companies (e.g. \"marketing agency\", \"ai startup\", \"healthcare saas\")",
          "priority": "High | Medium | Low",
          "expected_company_count": 10,
          "expected_evidence": ["official website", "active hiring", "uses Figma"]
       }
    ],
    "post_queries": [
       {
          "query": "search term targeting LinkedIn posts (e.g. \"looking for Canva alternative\", \"hiring first designer\", \"switching from Figma\")",
          "priority": "High | Medium | Low",
          "expected_post_count": 5,
          "expected_buying_signals": ["migration", "Canva limitations", "pricing pain"]
       }
    ],
    "max_crawl_depth": 3,
    "max_pages": 5,
    "priority_buckets": ["High", "Medium", "Low"]
}

DO NOT wrap output in markdown code blocks. Return raw JSON text only.`

func (p *Planner) Plan(ctx context.Context, marketGraph *graph.KnowledgeGraph, businessGraph *graph.KnowledgeGraph) (*types.PlannerStrategy, error) {
	marketBytes, _ := json.Marshal(marketGraph)
	var businessBytes []byte
	if businessGraph != nil {
		businessBytes, _ = json.Marshal(businessGraph)
	}

	userPrompt := fmt.Sprintf("Business Knowledge Graph:\n%s\n\nMarket Knowledge Graph:\n%s\n", string(businessBytes), string(marketBytes))

	resp, err := p.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: plannerSystemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    2000,
		Temperature:  0.2,
	})
	if err != nil {
		return nil, fmt.Errorf("planner: LLM complete: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var plan types.PlannerStrategy
	if err := json.Unmarshal([]byte(content), &plan); err != nil {
		return nil, fmt.Errorf("planner: failed to parse JSON strategy: %w (content was: %q)", err, content)
	}

	return &plan, nil
}
