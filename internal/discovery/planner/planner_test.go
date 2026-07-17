package planner

import (
	"context"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// richPlannerResponse is a planner output exercising the rich ICP profile and
// multi-category query groups.
const richPlannerResponse = `{
  "vendor_summary": "AI memory vendor helping agents retain context.",
  "business_understanding": {"sells": "AI memory", "problems": "context loss", "why_buy": "retention", "outcomes": "happy users", "model": "B2B SaaS", "maturity": "early", "target_scale": "SMB", "industries": "AI", "departments": "Engineering"},
  "customer_understanding": {"primary_icp": "AI startups", "secondary_icp": "scaleups", "icp_expansion": "enterprise", "company_sizes": "10-200", "funding_stages": "Seed-B", "revenues": "N/A", "employee_sizes": "10-200", "geographies": "US, EU", "decision_makers": "CTO", "champions": "Eng lead", "end_users": "Developers", "buying_committee": "CTO, VP Eng"},
  "icp_profile": {
    "primary_icp": "AI-native SaaS startups building agents",
    "secondary_icp": "developer-tools scaleups",
    "negative_icp": "non-technical agencies",
    "industries": ["Artificial Intelligence", "Developer Tools"],
    "sub_industries": ["LLM Infrastructure", "Agent Frameworks"],
    "company_sizes": ["11-50", "51-200"],
    "funding_stages": ["Seed", "Series A"],
    "regions": ["North America", "Europe"],
    "tech_stack": ["Python", "LangChain", "Pinecone"],
    "crm_systems": ["HubSpot"],
    "buying_triggers": ["hiring AI engineers", "migrating vector DB"],
    "competitors": ["Mem0", "Letta"],
    "alternative_products": ["Redis", "Postgres pgvector"],
    "compliance_requirements": ["SOC2"],
    "decision_makers": ["CTO", "VP Engineering"],
    "use_cases": ["agent memory", "RAG"]
  },
  "discovery_dimensions": {"industries": ["AI"], "technologies": ["LangChain"], "competitors": ["Mem0"], "alternative_products": ["Redis"], "integrations": ["LlamaIndex"], "job_titles": ["AI Engineer"], "pain_points": ["memory loss"], "sub_industries": ["LLM Infra"], "buying_triggers": ["vector DB migration"], "communities": ["r/LocalLLaMA"]},
  "discovery_hypotheses": [],
  "company_query_groups": [
    {"category": "Competitor Users", "queries": [
      {"query": "companies using Mem0", "priority": "High", "expected_company_count": 20, "reason": "competitor users", "confidence": 90}
    ]},
    {"category": "Technology Users", "queries": [
      {"query": "LangChain production startups", "priority": "High", "expected_company_count": 15, "reason": "tech users", "confidence": 85},
      {"query": "Pinecone vector database companies", "priority": "Medium", "expected_company_count": 10, "reason": "tech users", "confidence": 80}
    ]}
  ],
  "post_query_groups": [
    {"category": "Migration", "queries": [
      {"query": "switching from Redis to vector DB", "priority": "High", "expected_post_count": 25, "reason": "migration intent", "confidence": 88}
    ]}
  ],
  "search_budget": {"company_queries": 30, "post_queries": 30, "max_pages_per_query": 5, "expected_high_conf_companies": 50, "expected_med_conf_companies": 80, "expected_low_conf_companies": 30, "expected_relevant_posts": 150, "estimated_discovery_coverage": 85},
  "reasoning": "recall-first breadth"
}`

func TestPlannerParsesRichICPAndFlattensGroups(t *testing.T) {
	mock := llm.NewMockProvider()
	mock.Responses["You are a Senior B2B Go-to-Market (GTM) SDR Lead, Sales Architect"] = richPlannerResponse

	p := New(mock)
	market := graph.NewKnowledgeGraph("https://getzep.com")
	business := graph.NewKnowledgeGraph("https://getzep.com")

	strategy, err := p.Plan(context.Background(), market, business)
	if err != nil {
		t.Fatalf("planner failed: %v", err)
	}

	// Query groups must flatten into the downstream-compatible flat slices,
	// with each query's category backfilled from its group.
	if len(strategy.CompanyQueries) != 3 {
		t.Errorf("expected 3 flattened company queries, got %d", len(strategy.CompanyQueries))
	}
	if len(strategy.PostQueries) != 1 {
		t.Errorf("expected 1 flattened post query, got %d", len(strategy.PostQueries))
	}
	for _, q := range strategy.CompanyQueries {
		if q.Category == "" {
			t.Errorf("flattened query %q missing backfilled category", q.Query)
		}
	}

	// Rich ICP profile must be parsed.
	icp := strategy.ICPProfile
	if icp.PrimaryICP == "" {
		t.Error("expected icp_profile.primary_icp to be parsed")
	}
	if len(icp.TechStack) == 0 || len(icp.Competitors) == 0 || len(icp.BuyingTriggers) == 0 {
		t.Errorf("expected rich ICP dimensions populated, got %+v", icp)
	}
	if len(icp.ComplianceRequirements) == 0 || icp.ComplianceRequirements[0] != "SOC2" {
		t.Errorf("expected compliance requirements parsed, got %v", icp.ComplianceRequirements)
	}

	// Extended discovery dimensions must parse alongside the legacy seven.
	if len(strategy.DiscoveryDimensions.Communities) == 0 {
		t.Errorf("expected extended discovery dimension 'communities' parsed")
	}
}

// TestPlannerPromptRequestsBreadth guards the recall-first instruction so a
// future edit cannot silently revert the query-volume ambition.
func TestPlannerPromptRequestsBreadth(t *testing.T) {
	if !strings.Contains(plannerSystemPrompt, "40-60") {
		t.Error("planner prompt should request 40-60 queries per type for recall-first breadth")
	}
	if !strings.Contains(plannerSystemPrompt, "icp_profile") {
		t.Error("planner prompt should instruct filling the rich icp_profile")
	}
	// The mock-test key phrase must remain stable.
	if !strings.HasPrefix(plannerSystemPrompt, "You are a Senior B2B Go-to-Market (GTM) SDR Lead, Sales Architect") {
		t.Error("planner prompt opening phrase changed - this breaks mock-keyed tests")
	}
}
