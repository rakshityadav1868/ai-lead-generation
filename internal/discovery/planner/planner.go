// Package planner analyzes a Market Knowledge Graph and generates a structured
// GTM Research Profile and provider-specific query search strategy using an LLM.
package planner

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

const plannerSystemPrompt = `You are a senior B2B SaaS Go-To-Market (GTM) consultant.

You receive a summary of a Market Knowledge Graph (which describes a software vendor's product, target customers, buying triggers, pain triggers, search strategies, and industry classification).

Your task is to generate a structured DISCOVERY PLAN.

You must output ONLY valid JSON containing:
1. "profile": A GTM research profile for qualifying candidate leads.
2. "strategy": Search engine queries targeted at specific platform directories to find candidate companies.

The strategy queries must be optimized for search engine retrieval using the site: operator for platforms:
- "Crunchbase" -> "site:crunchbase.com/organization <term>"
- "YC" -> "site:ycombinator.com/companies <term>"
- "Product Hunt" -> "site:producthunt.com/products <term>" or "site:producthunt.com/posts <term>"
- "GitHub" -> "site:github.com <term>" (focused on company/org repos matching technology keywords)
- "Google" -> general search queries (e.g., "<use case> startups", "alternative to <competitor>")

RULES:
- Output ONLY valid JSON. Do NOT wrap in markdown or add explanations.
- Query strings must be ≤ 80 characters, clean, and specific.
- Keep the number of queries reasonable (e.g. 1-3 per platform).

JSON schema:
{
  "profile": {
    "primary_industries": ["e.g. developer tools", "e.g. artificial intelligence"],
    "secondary_industries": [],
    "regions": ["e.g. North America", "e.g. Europe"],
    "employee_size_ranges": ["e.g. 11-50", "e.g. 51-200"],
    "revenue_ranges": [],
    "keywords": ["RAG", "LLM", "Search API", "Vector database"],
    "technologies": [],
    "business_models": ["e.g. B2B", "e.g. SaaS"],
    "negative_industries": ["e.g. consulting", "e.g. agency", "e.g. real estate"],
    "negative_company_types": ["agency", "freelance", "university", "government"],
    "buying_trigger_hints": ["hiring AI engineers", "raising Series A"]
  },
  "strategy": [
    {
      "provider": "Crunchbase",
      "queries": [
        "site:crunchbase.com/organization AI search startup",
        "site:crunchbase.com/organization vector database platform"
      ]
    },
    {
      "provider": "YC",
      "queries": [
        "site:ycombinator.com/companies AI agents"
      ]
    },
    {
      "provider": "Product Hunt",
      "queries": [
        "site:producthunt.com/products AI developer tool"
      ]
    },
    {
      "provider": "GitHub",
      "queries": [
        "site:github.com neural search engine"
      ]
    },
    {
      "provider": "Google",
      "queries": [
        "best semantic search API for agents",
        "alternative to tavily search"
      ]
    }
  ]
}`

type ResearchProfile struct {
	PrimaryIndustries    []string `json:"primary_industries"`
	SecondaryIndustries  []string `json:"secondary_industries"`
	Regions              []string `json:"regions"`
	EmployeeSizeRanges   []string `json:"employee_size_ranges"`
	RevenueRanges        []string `json:"revenue_ranges"`
	Keywords             []string `json:"keywords"`
	Technologies         []string `json:"technologies"`
	BusinessModels       []string `json:"business_models"`
	NegativeIndustries   []string `json:"negative_industries"`
	NegativeCompanyTypes []string `json:"negative_company_types"`
	BuyingTriggerHints   []string `json:"buying_trigger_hints"`
}

type ProviderQuery struct {
	Provider string   `json:"provider"`
	Queries  []string `json:"queries"`
}

type Plan struct {
	Profile  ResearchProfile `json:"profile"`
	Strategy []ProviderQuery `json:"strategy"`
}

type Planner struct {
	provider llm.Provider
}

// New creates a new Planner.
func New(provider llm.Provider) *Planner {
	return &Planner{provider: provider}
}

// Plan generates a Discovery Plan from the Market Knowledge Graph.
func (p *Planner) Plan(ctx context.Context, g *graph.KnowledgeGraph) (*Plan, error) {
	summary := buildMarketGraphSummary(g)

	userPrompt := fmt.Sprintf(
		"Generate a discovery plan with search strategies for the target customer profile of the company represented in this Market Graph:\n\n%s",
		summary,
	)

	resp, err := p.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: plannerSystemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    2000,
		Temperature:  0.2,
	})
	if err != nil {
		return nil, fmt.Errorf("discovery planner: LLM complete failed: %w", err)
	}

	plan, err := parsePlan(resp.Content)
	if err != nil {
		return nil, fmt.Errorf("discovery planner: failed to parse JSON: %w\nRaw Content: %s", err, resp.Content)
	}

	return plan, nil
}

func parsePlan(raw string) (*Plan, error) {
	jsonStr := extractJSON(raw)
	if jsonStr == "" {
		return nil, fmt.Errorf("no JSON block found in response")
	}

	var plan Plan
	if err := json.Unmarshal([]byte(jsonStr), &plan); err != nil {
		return nil, err
	}
	return &plan, nil
}

func extractJSON(s string) string {
	s = strings.TrimSpace(s)
	start := strings.IndexByte(s, '{')
	if start < 0 {
		return ""
	}
	depth := 0
	inString := false
	escaped := false
	for i := start; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		if c == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}

func buildMarketGraphSummary(g *graph.KnowledgeGraph) string {
	var sb strings.Builder

	// Write vendor profile
	for _, n := range g.GetNodesByType(graph.NodeTypeCompany) {
		sb.WriteString("Vendor Company: " + n.Value + "\n")
		if desc := n.Properties["description"]; desc != "" {
			sb.WriteString("Vendor Description: " + desc + "\n")
		}
	}

	writeValues(&sb, g, graph.NodeTypeProduct, "Vendor Products")
	writeValues(&sb, g, graph.NodeTypeFeature, "Vendor Features")
	writeValues(&sb, g, graph.NodeTypeCapability, "Vendor Capabilities")
	writeValues(&sb, g, graph.NodeTypeBuyingTrigger, "Target Buying Triggers")
	writeValues(&sb, g, graph.NodeTypePainTrigger, "Target Pain Triggers")
	writeValues(&sb, g, graph.NodeTypeNegativeTarget, "Excluded Negative Targets")
	writeValues(&sb, g, graph.NodeTypeSearchStrategy, "Target Search Strategies")
	writeValues(&sb, g, graph.NodeTypeIndustry, "Target Industries")

	if g.Metadata.RootURL != "" {
		if u, err := url.Parse(g.Metadata.RootURL); err == nil {
			sb.WriteString("Vendor Domain: " + u.Host + "\n")
		}
	}

	return sb.String()
}

func writeValues(sb *strings.Builder, g *graph.KnowledgeGraph, nt graph.NodeType, label string) {
	nodes := g.GetNodesByType(nt)
	if len(nodes) == 0 {
		return
	}
	var vals []string
	for _, n := range nodes {
		if n.Value != "" {
			vals = append(vals, n.Value)
		}
	}
	if len(vals) > 0 {
		sb.WriteString(label + ": " + strings.Join(vals, ", ") + "\n")
	}
}
