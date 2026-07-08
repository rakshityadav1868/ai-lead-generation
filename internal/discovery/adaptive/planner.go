package adaptive

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type AdaptivePlanner struct {
	provider llm.Provider
}

func NewAdaptivePlanner(provider llm.Provider) *AdaptivePlanner {
	return &AdaptivePlanner{
		provider: provider,
	}
}

const adaptivePlannerSystemPrompt = `You are a Senior B2B Go-to-Market (GTM) SDR Lead and Adaptive Discovery Engine.
Your goal is to analyze current discovery coverage, identify missing opportunity spaces, and generate additional search strategies to find new relevant companies.

You are provided with:
1. The Original Business and Market Knowledge Graphs to align with the core vendor ICP.
2. The deterministic Coverage Summary (showing covered vs missing/unexplored industries, regions, technologies, and signals).
3. The Discovery Memory, including:
   - Already searched queries (Expanded Queries). You MUST NEVER regenerate these or anything semantically duplicate.
   - Failed queries (which returned 0 companies). Do not repeat these search intents.
   - Query effectiveness metrics showing which search angles were high-performing vs low-performing.
   - Already discovered companies (names). Do not target these companies again.

CRITICAL RULES:
- FOCUS ON MISSING OPPORTUNITIES: Generate queries targeting the missing/unexplored industries, regions, technologies, and signals listed in the Coverage Summary.
- ZERO DUPLICATION: You must not generate queries that match or overlap with the listed Expanded Queries or Failed Queries. Every new query must be completely new and target an orthogonal discovery dimension.
- DO NOT START FROM SCRATCH: Reason from what has already been discovered and what works.
- TARGET ONLY NEW PLANNER QUERIES: Output only new company and post queries. Do not repeat previous query formats.
- DYNAMIC QUERY GENERATION: Generate enough categories and queries to produce at least:

- 20 company planner queries
- 20 post planner queries

if sufficient opportunity space exists.

Do not stop after generating a single category , focused strictly on the gaps.

Your output MUST be a single, valid JSON object matching the following JSON schema:
{
  "company_query_groups": [
    {
      "category": "string category name",
      "queries": [
        {
          "query": "string intent-rich company search query",
          "priority": "High | Medium | Low",
          "expected_company_count": 20,
          "category": "string category name",
          "reason": "string explaining why this query targets a missing opportunity space",
          "confidence": 90
        }
      ]
    }
  ],
  "post_query_groups": [
    {
      "category": "string category name",
      "queries": [
        {
          "query": "string intent-rich post search query",
          "priority": "High | Medium | Low",
          "expected_post_count": 30,
          "category": "string category name",
          "reason": "string explaining why this query targets a missing opportunity space",
          "confidence": 95
        }
      ]
    }
  ],
  "reasoning": "string explanation of the adaptive strategy, detailing how you identified the missing spaces and why the new queries are orthogonal to previous ones"
}

- CONCISENESS: Keep all explanations concise.
DO NOT wrap output in markdown code blocks. Return raw JSON text only. Prefer breadth over perfection.

It is acceptable to explore lower-confidence opportunity spaces if they are not duplicates. 
If Coverage Summary contains only a few missing categories, proactively decompose them into multiple independent search angles.

Example:

Customer Support

↓

Hiring

Technology

Pain Signals

Growth

Funding

Leadership

Operations

Automation

Migration

Expansion

Partnerships

Each becomes its own planner category.`

func (ap *AdaptivePlanner) Plan(
	ctx context.Context,
	marketGraph *graph.KnowledgeGraph,
	businessGraph *graph.KnowledgeGraph,
	previousStrategy *types.PlannerStrategy,
	coverage *CoverageSummary,
	memory *DiscoveryMemory,
) (*types.PlannerStrategy, error) {
	marketBytes, _ := json.Marshal(marketGraph)
	var businessBytes []byte
	if businessGraph != nil {
		businessBytes, _ = json.Marshal(businessGraph)
	}

	coverageBytes, _ := json.MarshalIndent(coverage, "", "  ")

	// Limit companies and queries printed to keep prompt size reasonable
	discoveredList := memory.DiscoveredCompanies
	if len(discoveredList) > 100 {
		discoveredList = discoveredList[:100]
	}

	memorySummary := struct {
		SearchedQueries     []string                                 `json:"searched_queries"`
		FailedQueries       []string                                 `json:"failed_queries"`
		QueryMetrics        map[string]types.PipelineMetrics         `json:"query_metrics,omitempty"` // For compatibility
		QueryEffectiveness  map[string]QueryEffectiveness            `json:"query_effectiveness"`
		DiscoveredCompanies []string                                 `json:"discovered_companies"`
		CompletedIterations int                                      `json:"completed_iterations"`
	}{
		SearchedQueries:     memory.SearchedQueries,
		FailedQueries:       memory.FailedQueries,
		QueryEffectiveness:  memory.QueryMetrics,
		DiscoveredCompanies: discoveredList,
		CompletedIterations: memory.CompletedIterations,
	}
	memoryBytes, _ := json.MarshalIndent(memorySummary, "", "  ")

	userPrompt := fmt.Sprintf(
		"Business Knowledge Graph:\n%s\n\nMarket Knowledge Graph:\n%s\n\nCoverage Summary:\n%s\n\nDiscovery Memory:\n%s\n",
		string(businessBytes),
		string(marketBytes),
		string(coverageBytes),
		string(memoryBytes),
	)

	resp, err := ap.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: adaptivePlannerSystemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    8000,
		Temperature:  0.2,
	})
	if err != nil {
		return nil, fmt.Errorf("adaptive planner: LLM complete: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var plan types.PlannerStrategy
	if err := json.Unmarshal([]byte(content), &plan); err != nil {
		return nil, fmt.Errorf("adaptive planner: failed to parse JSON strategy: %w (content was: %q)", err, content)
	}

	// Flatten query groups into compatibility arrays
	for _, group := range plan.CompanyQueryGroups {
		for _, q := range group.Queries {
			if q.Category == "" {
				q.Category = group.Category
			}
			plan.CompanyQueries = append(plan.CompanyQueries, q)
		}
	}
	for _, group := range plan.PostQueryGroups {
		for _, q := range group.Queries {
			if q.Category == "" {
				q.Category = group.Category
			}
			plan.PostQueries = append(plan.PostQueries, q)
		}
	}

	// Maintain copy of business context from previous strategy
	if previousStrategy != nil {
		plan.BusinessUnderstanding = previousStrategy.BusinessUnderstanding
		plan.CustomerUnderstanding = previousStrategy.CustomerUnderstanding
		plan.DiscoveryDimensions = previousStrategy.DiscoveryDimensions
		plan.VendorSummary = previousStrategy.VendorSummary
	}

	return &plan, nil
}
