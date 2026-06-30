// Package planner generates structured Research Tasks — each with a goal and
// targeted sub-queries — from a Business Knowledge Graph using a single LLM call.
//
// Pipeline:
//
//	Business Graph → LLM → []ResearchTask (each containing []Query)
//
// This two-level structure lets the collector and research modules know the
// intent behind each query, not just the query string itself.
package planner

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

const plannerSystemPrompt = `You are a senior Go-To-Market (GTM) research analyst.

You receive a Business Knowledge Graph summary for a company. Your task is to generate a structured RESEARCH PLAN consisting of distinct Research Tasks.

Each Research Task has:
- name: short label (e.g. "Competitor Analysis")
- goal: one sentence describing what we want to learn
- queries: 2–4 specific DuckDuckGo search queries that address this task

Research Task categories you MUST cover:
1. COMPETITOR INTELLIGENCE — How do competitors position? What are their weaknesses? Where do customers switch from?
2. ICP DISCOVERY — What kinds of companies use this product category? What are their characteristics?
3. BUYING TRIGGERS — What events or signals cause a company to urgently need this product?
4. PAIN SIGNALS — What frustrations or failures push companies to look for a solution?
5. TECHNOLOGY SIGNALS — What tech stack signals indicate a company is a good fit?

RULES:
- Output ONLY valid JSON. No markdown, no explanation.
- Total queries across all tasks must not exceed max_queries.
- Each query must be plain text, ≤ 80 characters, unique, and specific.
- Mix competitor comparisons, customer discovery, industry reports, hiring signals.
- Query strings must be DuckDuckGo-friendly (no advanced operators like site:).

Output format:
{
  "research_tasks": [
    {
      "name": "Competitor Intelligence",
      "goal": "Understand how key competitors position and where customers switch from them",
      "queries": [
        "Parallel AI alternatives legal research 2024",
        "Harvey AI vs Parallel AI comparison",
        "legal AI platform switching costs"
      ]
    },
    {
      "name": "ICP Discovery",
      "goal": "Identify the characteristics of companies most likely to buy this product",
      "queries": [
        "law firms adopting AI research tools 2024",
        "legal technology startup hiring AI engineers"
      ]
    }
  ]
}`

// ResearchTask is a structured research unit with a named goal and sub-queries.
type ResearchTask struct {
	// Name is a short label for this research area.
	Name string `json:"name"`
	// Goal describes what we want to learn from this task.
	Goal string `json:"goal"`
	// Queries are the DuckDuckGo search strings for this task.
	Queries []string `json:"queries"`
}

// Plan is the output of the research planner.
type Plan struct {
	// ResearchTasks is the structured list of research tasks with their queries.
	ResearchTasks []ResearchTask `json:"research_tasks"`
}

// AllQueries returns the flat list of all queries across all tasks.
// Preserves task order, then query order within each task.
func (p *Plan) AllQueries() []string {
	var out []string
	for _, t := range p.ResearchTasks {
		out = append(out, t.Queries...)
	}
	return out
}

// Planner uses an LLM to generate a structured research plan from the Business Graph.
type Planner struct {
	provider llm.Provider
}

// New creates a new Planner backed by the given provider.
func New(provider llm.Provider) *Planner {
	return &Planner{provider: provider}
}

// Plan reads the Business Knowledge Graph and generates a structured research plan.
// maxQueries caps the total number of queries across all tasks.
func (p *Planner) Plan(ctx context.Context, g *graph.KnowledgeGraph, maxQueries int) (*Plan, error) {
	if maxQueries <= 0 {
		maxQueries = 5
	}

	summary := buildGraphSummary(g)
	userPrompt := fmt.Sprintf(
		"Generate a research plan for the following company.\n\nmax_queries (total across all tasks): %d\n\nBusiness Knowledge Graph:\n%s",
		maxQueries, summary,
	)

	resp, err := p.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: plannerSystemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    2000,
		Temperature:  0.3,
	})
	if err != nil {
		return nil, fmt.Errorf("planner: LLM call failed: %w", err)
	}

	plan, err := parsePlan(resp.Content)
	if err != nil {
		return nil, fmt.Errorf("planner: parse failed: %w", err)
	}

	// Enforce total query budget across all tasks.
	plan = enforceBudget(plan, maxQueries)

	if len(plan.AllQueries()) == 0 {
		return nil, fmt.Errorf("planner: no search queries generated")
	}

	return plan, nil
}

// enforceBudget trims queries from tasks (round-robin from the last task) until
// the total count is within maxQueries.
func enforceBudget(plan *Plan, max int) *Plan {
	total := len(plan.AllQueries())
	if total <= max {
		return plan
	}

	// Remove from the end of the last tasks first.
	for i := len(plan.ResearchTasks) - 1; i >= 0 && total > max; i-- {
		task := &plan.ResearchTasks[i]
		for len(task.Queries) > 0 && total > max {
			task.Queries = task.Queries[:len(task.Queries)-1]
			total--
		}
		if len(task.Queries) == 0 {
			// Remove the now-empty task.
			plan.ResearchTasks = append(plan.ResearchTasks[:i], plan.ResearchTasks[i+1:]...)
		}
	}
	return plan
}

// parsePlan extracts and unmarshals the JSON plan from an LLM response.
func parsePlan(raw string) (*Plan, error) {
	jsonStr := extractJSON(raw)
	if jsonStr == "" {
		return nil, fmt.Errorf("no JSON found in planner response")
	}
	var plan Plan
	if err := json.Unmarshal([]byte(jsonStr), &plan); err != nil {
		return nil, fmt.Errorf("unmarshal plan: %w", err)
	}
	return &plan, nil
}

// buildGraphSummary produces a compact, token-efficient summary of the Business
// Knowledge Graph for the planner prompt.
func buildGraphSummary(g *graph.KnowledgeGraph) string {
	var sb strings.Builder

	for _, n := range g.GetNodesByType(graph.NodeTypeCompany) {
		sb.WriteString("Company: " + n.Value + "\n")
		if desc := n.Properties["description"]; desc != "" {
			sb.WriteString("Description: " + desc + "\n")
		}
		if tagline := n.Properties["tagline"]; tagline != "" {
			sb.WriteString("Tagline: " + tagline + "\n")
		}
	}

	writeNodes(&sb, g, graph.NodeTypeProduct, "Products")
	writeNodes(&sb, g, graph.NodeTypeFeature, "Features")
	writeNodes(&sb, g, graph.NodeTypeProblem, "Problems Solved")
	writeNodes(&sb, g, graph.NodeTypeCustomer, "Known Customers")
	writeNodes(&sb, g, graph.NodeTypeBuyerPersona, "Buyer Personas")
	writeNodes(&sb, g, graph.NodeTypeUseCase, "Use Cases")
	writeNodes(&sb, g, graph.NodeTypeIntegration, "Integrations")
	writeNodes(&sb, g, graph.NodeTypeCompetitor, "Competitors")
	writeNodes(&sb, g, graph.NodeTypeIndustry, "Industries")
	writeNodes(&sb, g, graph.NodeTypeMarketSegment, "Market Segments")
	writeNodes(&sb, g, graph.NodeTypeTechnicalMaturity, "Technical Maturity")
	writeNodes(&sb, g, graph.NodeTypeBuyingMotion, "Buying Motion")

	for _, n := range g.GetNodesByType(graph.NodeTypePricing) {
		sb.WriteString("Pricing: " + n.Value)
		if model := n.Properties["model"]; model != "" {
			sb.WriteString(" (" + model + ")")
		}
		sb.WriteString("\n")
	}

	return sb.String()
}

func writeNodes(sb *strings.Builder, g *graph.KnowledgeGraph, nt graph.NodeType, label string) {
	nodes := g.GetNodesByType(nt)
	if len(nodes) == 0 {
		return
	}
	values := make([]string, 0, len(nodes))
	for _, n := range nodes {
		if n.Value != "" {
			values = append(values, n.Value)
		}
	}
	if len(values) > 0 {
		sb.WriteString(label + ": " + strings.Join(values, ", ") + "\n")
	}
}

// extractJSON finds the first complete JSON object in s, handling markdown fences.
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
