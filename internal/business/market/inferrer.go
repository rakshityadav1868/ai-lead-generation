package market

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// marketInferencePrompt is the system prompt for the market inference call.
// It instructs the LLM to reason across the entire graph — not just homepage text.
const marketInferencePrompt = `You are a senior market analyst tasked with inferring target market characteristics from a Business Knowledge Graph.

You will receive a structured summary of a company's Business Knowledge Graph (products, features, customers, competitors, pricing, personas, use cases, problems). Your job is to infer:

1. PRIMARY INDUSTRIES - Which industries receive the MOST value (highest confidence)
2. SECONDARY INDUSTRIES - Additional industries with meaningful but lower signals
3. COMPANY SIZES - Ideal customer company sizes (Solo Founder, Startup, SMB, Mid Market, Enterprise)
4. DEPARTMENTS - Primary buyer/user departments (Engineering, AI Team, Sales, Marketing, Finance, Legal, Product, Operations)
5. TECHNICAL MATURITY - Customer technical sophistication (Non Technical, Low Code, Technical, Developer First, API First, AI Native)
6. BUYING MOTION - How product is purchased (Product Led Growth, Enterprise Sales, Self Serve, Usage Based, Bottom Up Adoption, Top Down Procurement)
7. PRODUCT CATEGORY - What the company fundamentally sells (AI Infrastructure, Developer Tools, CRM, Sales Intelligence, Payment Infrastructure, Design Software, etc.)
8. MARKET POSITION - Strategic market position (Developer First, Enterprise First, API First, AI Native, Open Source, B2B SaaS, Vertical SaaS, Horizontal SaaS)

CRITICAL REASONING RULES:

Multi-hop reasoning is REQUIRED. Trace through the graph:
- Customer "Harvey" → Legal AI company → Legal Technology industry
- Customer "Attio" → CRM startup → Sales Technology industry
- Product "Search API" → Used by AI agents → AI Infrastructure industry
- Competitor "Exa" → Web search API → confirms AI Infrastructure market
- Persona "AI Engineer" → Engineering department → Developer First / API First market

Confidence rules:
- Confidence INCREASES when: multiple customers in same industry, competitors serve same market, personas align with inferred market, pricing matches customer profile
- Confidence DECREASES when: only one weak signal, inference depends on assumptions, evidence conflicts
- Never return an industry with confidence < 40
- Return "" with confidence 0 rather than guessing ("unknown" is forbidden in value field — use empty string)

Output ONLY this JSON (no markdown, no explanation):

{
  "primary_industries": [
    {
      "value": "AI Infrastructure",
      "confidence": 92,
      "reasoning": "Products are APIs for AI agents. Competitors Exa and Tavily are AI infrastructure. Customers Attio and Manus are AI-native. Persona AI Engineer is primary user.",
      "evidence_snippets": ["A web API purpose-built for AIs", "Web search tool calls for AI agents"],
      "supporting_nodes": ["Search API", "Exa", "Tavily", "Attio", "AI Engineer"]
    }
  ],
  "secondary_industries": [
    {
      "value": "Sales Technology",
      "confidence": 65,
      "reasoning": "Use cases include CRM enrichment, lead scoring. Persona Sales Operations Manager uses product.",
      "evidence_snippets": ["Build hyper-targeted lead lists", "CRM enrichment, Lead scoring"],
      "supporting_nodes": ["Sales Operations Manager", "FindAll"]
    }
  ],
  "company_sizes": [
    {
      "value": "Startup",
      "confidence": 80,
      "reasoning": "Named customers Attio and Manus are startups. Usage-based pricing accessible to small teams.",
      "evidence_snippets": ["Attio logo", "Manus logo"],
      "supporting_nodes": ["Attio", "Manus"]
    }
  ],
  "departments": [
    {
      "value": "Engineering",
      "confidence": 95,
      "reasoning": "4 of 7 buyer personas are in Engineering. Product is an API requiring developer integration.",
      "evidence_snippets": ["Web search tool calls for AI agents"],
      "supporting_nodes": ["AI Engineer", "Engineering Manager", "CTO", "VP of Engineering"]
    }
  ],
  "technical_maturity": {
    "value": "API First",
    "confidence": 95,
    "reasoning": "Core product is a web API. Tagline says 'purpose-built for AIs'. All three products are APIs.",
    "evidence_snippets": ["A web API purpose-built for AIs"],
    "supporting_nodes": ["Search API", "FindAll", "Task"]
  },
  "buying_motion": {
    "value": "Usage Based",
    "confidence": 90,
    "reasoning": "Pricing is per-request ($0.005-$2.4). No seats or per-user subscriptions.",
    "evidence_snippets": ["Price per request: $0.005 - $2.4"],
    "supporting_nodes": ["API-as-a-Service", "Pricing"]
  },
  "product_category": {
    "value": "AI Infrastructure",
    "confidence": 92,
    "reasoning": "Search API, Task, and FindAll are all infrastructure tools for building AI agents.",
    "evidence_snippets": ["A web API purpose-built for AIs"],
    "supporting_nodes": ["Search API", "FindAll", "Task"]
  },
  "market_position": {
    "value": "API First",
    "confidence": 95,
    "reasoning": "Entire product is API-delivered. Targets AI engineers. Per-request pricing. Technical documentation focus.",
    "evidence_snippets": ["A web API purpose-built for AIs"],
    "supporting_nodes": ["Search API", "AI Engineer", "Engineering Manager"]
  }
}`

// Inferrer performs market position inference using the completed Business
// Knowledge Graph as its sole input. It runs in two passes:
// 1. Deterministic scan (zero cost, zero LLM)
// 2. LLM synthesis (one call, all 9 dimensions)
type Inferrer struct {
	provider    llm.Provider
	retryConfig llm.RetryConfig
}

// NewInferrer creates a market inferrer backed by the given LLM provider.
func NewInferrer(provider llm.Provider, rc llm.RetryConfig) *Inferrer {
	return &Inferrer{
		provider:    llm.WithRetry(provider, rc),
		retryConfig: rc,
	}
}

// Infer runs the full two-pass market inference pipeline and returns a
// MarketInferenceResult. If the LLM call fails, a partial result is derived
// from deterministic signals alone (industries and departments only).
func (inf *Inferrer) Infer(
	ctx context.Context,
	g *graph.KnowledgeGraph,
) (*MarketInferenceResult, error) {
	// Pass 1: deterministic scan.
	sigs := ScanGraph(g)
	summary := BuildCompactSummary(g, sigs)

	// Pass 2: LLM synthesis.
	userMsg := "Here is the Business Knowledge Graph summary. Infer all 9 target market dimensions:\n\n" + summary

	req := llm.CompletionRequest{
		SystemPrompt:  marketInferencePrompt,
		UserPrompt:    userMsg,
		MaxTokens:     2000,
	}

	resp, err := inf.provider.Complete(ctx, req)
	if err != nil {
		// Non-fatal: return deterministic fallback.
		return inf.deterministicFallback(sigs), fmt.Errorf("market inferrer: LLM call failed: %w", err)
	}

	result, parseErr := parseInferenceResult(resp.Content)
	if parseErr != nil {
		return inf.deterministicFallback(sigs), fmt.Errorf("market inferrer: parse failed: %w", parseErr)
	}

	// Annotate token usage if available.
	_ = resp // usage is tracked by the retryProvider

	return result, nil
}

// ApplyToGraph writes the MarketInferenceResult back into the Knowledge Graph
// as typed nodes and relationships. Only dimensions with confidence >= minConf
// are written. The company node (or the first company node found) is the
// source of all market-related relationships.
func ApplyToGraph(g *graph.KnowledgeGraph, result *MarketInferenceResult, minConf int) {
	companies := g.GetNodesByType(graph.NodeTypeCompany)
	if len(companies) == 0 {
		return
	}
	companyNode := companies[0]
	now := time.Now().UTC()

	// Helper: add a node + relationship pair to the graph.
	addMarketNode := func(
		nodeType graph.NodeType,
		relType graph.RelationType,
		dim InferredDimension,
		isPrimary bool, // for industries: primary=true vs secondary
	) {
		if dim.Value == "" || dim.Confidence < minConf {
			return
		}

		// Build evidence list from snippets.
		evidences := make([]graph.Evidence, 0, len(dim.EvidenceSnippets))
		pageURL := g.Metadata.RootURL
		if pageURL == "" {
			pageURL = g.Metadata.WebsiteURL
		}
		for _, snippet := range dim.EvidenceSnippets {
			if snippet == "" {
				continue
			}
			evidences = append(evidences, graph.Evidence{
				PageURL:    pageURL,
				PageType:   "inference",
				Snippet:    snippet,
				Confidence: dim.Confidence,
			})
		}
		// Always require at least one evidence record.
		if len(evidences) == 0 {
			evidences = append(evidences, graph.Evidence{
				PageURL:    pageURL,
				PageType:   "inference",
				Snippet:    "Inferred from Business Knowledge Graph: " + dim.Reasoning,
				Confidence: dim.Confidence,
			})
		}

		nodeID := graph.GenerateNodeID(nodeType, dim.Value)

		props := map[string]string{
			"reasoning":       dim.Reasoning,
			"supporting_nodes": strings.Join(dim.SupportingNodes, ", "),
			"inferred":        "true",
		}
		if nodeType == graph.NodeTypeIndustry {
			if isPrimary {
				props["is_primary"] = "true"
			} else {
				props["is_primary"] = "false"
			}
		}

		node := graph.Node{
			ID:         nodeID,
			Type:       nodeType,
			Value:      dim.Value,
			Confidence: dim.Confidence,
			Evidence:   evidences,
			Properties: props,
			Trace: graph.TraceInfo{
				ExtractionID:    "market_inferrer",
				PromptVersion:   "1.0.0",
				SourceExtractor: "market_inferrer",
			},
			CreatedAt: now,
			UpdatedAt: now,
		}

		g.AddNode(&node)

		// Add the relationship from company to the new node.
		relID := graph.GenerateRelationshipID(companyNode.ID, nodeID, relType)
		rel := graph.Relationship{
			ID:         relID,
			Type:       relType,
			SourceID:   companyNode.ID,
			TargetID:   nodeID,
			Confidence: dim.Confidence,
			Evidence:   evidences,
			Trace: graph.TraceInfo{
				ExtractionID:    "market_inferrer",
				PromptVersion:   "1.0.0",
				SourceExtractor: "market_inferrer",
			},
			CreatedAt: now,
		}
		_ = g.AddRelationship(&rel)
	}

	// Industries (TARGETS)
	for _, d := range result.PrimaryIndustries {
		addMarketNode(graph.NodeTypeIndustry, graph.RelTypeTargets, d, true)
	}
	for _, d := range result.SecondaryIndustries {
		addMarketNode(graph.NodeTypeIndustry, graph.RelTypeTargets, d, false)
	}

	// Company sizes (TARGETS → market_segment)
	for _, d := range result.CompanySizes {
		addMarketNode(graph.NodeTypeMarketSegment, graph.RelTypeTargets, d, false)
	}

	// Departments (TARGETS → department)
	for _, d := range result.Departments {
		addMarketNode(graph.NodeTypeDepartment, graph.RelTypeTargets, d, false)
	}

	// Singleton dimensions
	addMarketNode(graph.NodeTypeTechnicalMaturity, graph.RelTypeHasTechnicalMaturity, result.TechnicalMaturity, false)
	addMarketNode(graph.NodeTypeBuyingMotion, graph.RelTypeUsesBuyingMotion, result.BuyingMotion, false)
	addMarketNode(graph.NodeTypeProductCategory, graph.RelTypeHasProductCategory, result.ProductCategory, false)
	addMarketNode(graph.NodeTypeMarketPosition, graph.RelTypeHasMarketPosition, result.MarketPosition, false)
}

// deterministicFallback builds a minimal MarketInferenceResult from the
// deterministic signals alone when the LLM call fails. Only industry and
// department dimensions are populated.
func (inf *Inferrer) deterministicFallback(sigs GraphSignals) *MarketInferenceResult {
	result := &MarketInferenceResult{}

	for _, ind := range sigs.IndustryNodes {
		result.PrimaryIndustries = append(result.PrimaryIndustries, InferredDimension{
			Value:      ind,
			Confidence: 60,
			Reasoning:  "Deterministic fallback: extracted from existing industry node in graph",
		})
	}

	for _, dept := range sigs.DepartmentValues {
		result.Departments = append(result.Departments, InferredDimension{
			Value:      dept,
			Confidence: 55,
			Reasoning:  "Deterministic fallback: extracted from buyer_persona.department property",
		})
	}

	return result
}

// parseInferenceResult extracts and parses the JSON MarketInferenceResult from
// the LLM response content. It strips any markdown fences or surrounding text.
func parseInferenceResult(content string) (*MarketInferenceResult, error) {
	// Extract JSON block.
	jsonStr := extractJSON(content)
	if jsonStr == "" {
		return nil, fmt.Errorf("no JSON found in market inference response")
	}

	var result MarketInferenceResult
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return nil, fmt.Errorf("unmarshal market inference result: %w", err)
	}

	return &result, nil
}

// extractJSON finds the first complete JSON object in s, handling markdown code
// fences and leading explanation text.
func extractJSON(s string) string {
	start := strings.Index(s, "{")
	if start < 0 {
		return ""
	}
	depth := 0
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}
