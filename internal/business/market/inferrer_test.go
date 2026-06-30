package market

import (
	"context"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func TestMarketInference_ScanAndSummary(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://parallel.ai")

	// Add nodes simulating Parallel
	now := time.Now().UTC()
	comp := graph.Node{
		ID:         "company_1",
		Type:       graph.NodeTypeCompany,
		Value:      "Parallel",
		Confidence: 100,
		Evidence: []graph.Evidence{
			{PageURL: "https://parallel.ai", PageType: "homepage", Snippet: "A web API purpose-built for AIs", Confidence: 100},
		},
		Properties: map[string]string{
			"description": "A web API purpose-built for AIs",
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	g.AddNode(&comp)

	prod := graph.Node{
		ID:         "product_1",
		Type:       graph.NodeTypeProduct,
		Value:      "Search API",
		Confidence: 95,
		Evidence: []graph.Evidence{
			{PageURL: "https://parallel.ai", PageType: "homepage", Snippet: "Search API - Web search tool calls for AI agents", Confidence: 95},
		},
		Properties: map[string]string{
			"description": "Web search tool calls for AI agents",
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	g.AddNode(&prod)

	bp := graph.Node{
		ID:         "buyer_persona_1",
		Type:       graph.NodeTypeBuyerPersona,
		Value:      "AI Engineer",
		Confidence: 90,
		Evidence: []graph.Evidence{
			{PageURL: "https://parallel.ai", PageType: "homepage", Snippet: "AI Engineer primary user", Confidence: 90},
		},
		Properties: map[string]string{
			"department": "Engineering",
			"seniority":  "individual_contributor",
			"is_buyer":   "false",
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	g.AddNode(&bp)

	cust := graph.Node{
		ID:         "customer_1",
		Type:       graph.NodeTypeCustomer,
		Value:      "Attio",
		Confidence: 85,
		Evidence: []graph.Evidence{
			{PageURL: "https://parallel.ai", PageType: "homepage", Snippet: "Trusted by Attio", Confidence: 85},
		},
		Properties: map[string]string{
			"company_size": "startup",
			"industry":     "CRM",
			"is_named":     "true",
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	g.AddNode(&cust)

	sigs := ScanGraph(g)

	// Verify signals detected
	if !sigs.HasAPIRef {
		t.Errorf("expected API reference signal to be detected")
	}
	if sigs.CustomerCount != 1 {
		t.Errorf("expected customer count of 1, got %d", sigs.CustomerCount)
	}
	if len(sigs.DepartmentValues) != 1 || sigs.DepartmentValues[0] != "Engineering" {
		t.Errorf("expected department 'Engineering', got %v", sigs.DepartmentValues)
	}

	summary := BuildCompactSummary(g, sigs)
	if !stringsContains(summary, "COMPANY: Parallel") {
		t.Errorf("summary missing company info: %s", summary)
	}
	if !stringsContains(summary, "PRODUCTS (1)") {
		t.Errorf("summary missing products: %s", summary)
	}
}

func TestMarketInference_InferAndApply(t *testing.T) {
	mockJSON := `{
  "primary_industries": [
    {"value": "AI Infrastructure", "confidence": 95, "reasoning": "Product is API for AI agents.", "evidence_snippets": ["purpose-built for AIs"], "supporting_nodes": ["Search API"]}
  ],
  "secondary_industries": [
    {"value": "Legal Technology", "confidence": 60, "reasoning": "Serving Harvey.", "evidence_snippets": ["Harvey logo"], "supporting_nodes": ["Harvey"]}
  ],
  "company_sizes": [
    {"value": "Enterprise", "confidence": 85, "reasoning": "Offers SSO.", "evidence_snippets": ["SSO support"], "supporting_nodes": ["SSO"]}
  ],
  "departments": [
    {"value": "Engineering", "confidence": 90, "reasoning": "Dev focus.", "evidence_snippets": ["API integration"], "supporting_nodes": ["AI Engineer"]}
  ],
  "technical_maturity": {"value": "API First", "confidence": 95, "reasoning": "API product", "evidence_snippets": ["web API"], "supporting_nodes": ["Search API"]},
  "buying_motion": {"value": "Usage Based", "confidence": 90, "reasoning": "Usage based cost", "evidence_snippets": ["Price per request"], "supporting_nodes": ["pricing"]},
  "product_category": {"value": "AI Infrastructure", "confidence": 92, "reasoning": "AI search", "evidence_snippets": ["web search for AI"], "supporting_nodes": ["Search API"]},
  "market_position": {"value": "Developer First", "confidence": 88, "reasoning": "Dev focus", "evidence_snippets": ["for developers"], "supporting_nodes": ["AI Engineer"]}
}`

	mock := llm.NewMockProvider()
	mock.DefaultResponse = mockJSON

	g := graph.NewKnowledgeGraph("https://parallel.ai")
	now := time.Now().UTC()
	// Add company node so relationship endpoint matches
	g.AddNode(&graph.Node{
		ID:         graph.GenerateNodeID(graph.NodeTypeCompany, "Parallel"),
		Type:       graph.NodeTypeCompany,
		Value:      "Parallel",
		Confidence: 100,
		Evidence:   []graph.Evidence{{PageURL: "https://parallel.ai", Snippet: "Parallel", Confidence: 100}},
		CreatedAt:  now,
		UpdatedAt:  now,
	})

	inf := NewInferrer(mock, llm.DefaultRetryConfig())
	res, err := inf.Infer(context.Background(), g)
	if err != nil {
		t.Fatalf("unexpected error during Infer: %v", err)
	}

	if res.TechnicalMaturity.Value != "API First" {
		t.Errorf("expected TechnicalMaturity value 'API First', got %q", res.TechnicalMaturity.Value)
	}
	if len(res.PrimaryIndustries) != 1 || res.PrimaryIndustries[0].Value != "AI Infrastructure" {
		t.Errorf("expected PrimaryIndustries to contain 'AI Infrastructure'")
	}

	ApplyToGraph(g, res, 40)

	// Check if nodes are in graph
	matNode := g.Nodes[graph.GenerateNodeID(graph.NodeTypeTechnicalMaturity, "API First")]
	if matNode.Value != "API First" {
		t.Errorf("expected market node for Technical Maturity in graph")
	}
	if matNode.Properties["inferred"] != "true" {
		t.Errorf("expected inferred node property to be 'true'")
	}

	// Verify target market relations exist
	foundRel := false
	for _, rel := range g.Relationships {
		if rel.Type == graph.RelTypeHasTechnicalMaturity {
			foundRel = true
			break
		}
	}
	if !foundRel {
		t.Errorf("expected to find HAS_TECHNICAL_MATURITY relationship")
	}
}

func stringsContains(s, substr string) bool {
	return len(substr) > 0 && len(s) >= len(substr) && stringsFind(s, substr)
}

func stringsFind(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
