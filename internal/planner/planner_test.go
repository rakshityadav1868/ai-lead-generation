package planner

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
)

func sampleProfile() *business.BusinessProfile {
	return &business.BusinessProfile{
		Name:        "bot4U",
		Tagline:     "AI assistant for small business websites",
		Description: "AI website assistant for customer support.",
		BusinessModel: &business.BusinessModel{
			Type: "saas", RevenueModel: "subscription", Confidence: 90,
		},
		Products:         []business.Product{{Name: "bot4U AI assistant"}},
		Features:         []business.Feature{{Name: "No-code embed flow"}, {Name: "Website-trained chatbot"}},
		TargetIndustries: []string{"SaaS", "Ecommerce"},
		BuyerPersonas: []business.Persona{
			{Title: "CEO", Seniority: "C-Level", Department: "Executive", IsBuyer: true},
		},
		PainPoints: []string{"Slow customer support"},
		UseCases:   []string{"Customer Support Automation"},
		Keywords:   []string{"chatbot", "customer support"},
	}
}

func sampleConfig() *campaign.CampaignConfig {
	return &campaign.CampaignConfig{
		CampaignID: "camp-123",
		Goal:       campaign.GoalBookDemos,
		IdealCustomer: campaign.IdealCustomer{
			Industries:   []string{"SaaS", "Ecommerce"},
			Countries:    []string{"United States"},
			CompanySizes: []campaign.CompanySize{campaign.CompanySizeStartup, campaign.CompanySizeSMB},
		},
		DecisionMakerRoles: []string{"CEO", "Founder", "Head of Marketing"},
		BuyingSignals: []campaign.BuyingSignal{
			campaign.SignalRecentlyRaisedFunding,
			campaign.SignalHiring,
			campaign.SignalLookingForAutomation,
		},
		Exclusions: campaign.Exclusions{
			Industries:   []string{"Gambling"},
			Keywords:     []string{"agency", "consulting"},
			Technologies: []string{"WordPress"},
			Competitors:  []string{"intercom.com"},
		},
		ReferenceCompanies: []string{"Stripe"},
		CommunicationStyle: campaign.StyleProfessional,
	}
}

// llmResponseJSON is a valid synthesis response the MockProvider returns.
const llmResponseJSON = `{
  "search_queries": [
    {"query": "SaaS customer support", "source": "linkedin_company", "category": "Industry", "intent": "Find SaaS companies", "priority": "high"},
    {"query": "Ecommerce hiring support", "source": "linkedin_posts", "category": "Hiring Intent", "intent": "Find hiring posts", "priority": "medium"},
    {"query": "companies like Stripe", "source": "web", "category": "Lookalike", "intent": "Lookalikes", "priority": "low"},
    {"query": "boutique consulting firm", "source": "linkedin_company", "category": "Noise", "intent": "excluded keyword", "priority": "low"}
  ],
  "prioritization_rules": [
    {"name": "Website maturity", "description": "Prefer companies with an active website.", "weight": 65}
  ],
  "qualification_hints": [
    {"attribute": "has_live_chat", "direction": "negative", "weight": 40, "rationale": "Already has a chat tool."}
  ],
  "strategy": "Target SaaS and ecommerce SMBs showing support-automation intent."
}`

func mockProvider(resp string) *llm.MockProvider {
	m := llm.NewMockProvider()
	m.DefaultResponse = resp
	return m
}

func TestPlan_Deterministic(t *testing.T) {
	p := New(nil, DefaultConfig())
	plan, metrics, err := p.Plan(context.Background(), sampleProfile(), sampleConfig())
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}
	if plan.Generator != "deterministic" {
		t.Errorf("expected deterministic generator, got %q", plan.Generator)
	}
	if metrics.UsedLLM {
		t.Errorf("expected UsedLLM=false")
	}
	if len(plan.SearchQueries) == 0 {
		t.Fatal("expected non-empty queries")
	}
	if plan.PlanID == "" || plan.GeneratedAt.IsZero() {
		t.Error("expected provenance fields to be set")
	}

	// Regions: "United States" retained.
	if !contains(plan.SearchRegions, "United States") {
		t.Errorf("expected region United States, got %v", plan.SearchRegions)
	}
	// Sources include posts (hiring signal present) and web.
	if !containsSource(plan.SearchSources, SourceLinkedInPosts) || !containsSource(plan.SearchSources, SourceWeb) {
		t.Errorf("expected posts+web sources, got %v", plan.SearchSources)
	}
	// Weighted signals sorted descending; funding (highest base) first.
	if len(plan.BuyingSignals) == 0 || plan.BuyingSignals[0].ID != string(campaign.SignalRecentlyRaisedFunding) {
		t.Errorf("expected funding signal first, got %+v", plan.BuyingSignals)
	}
	for i := 1; i < len(plan.BuyingSignals); i++ {
		if plan.BuyingSignals[i-1].Weight < plan.BuyingSignals[i].Weight {
			t.Errorf("signals not sorted by weight desc: %+v", plan.BuyingSignals)
		}
	}
	// Excluded companies merge competitors.
	if !contains(plan.ExcludedCompanies, "intercom.com") {
		t.Errorf("expected competitor in excluded companies, got %v", plan.ExcludedCompanies)
	}
	// Role seniority enriched from persona.
	var ceo *Role
	for i := range plan.DecisionMakerRoles {
		if plan.DecisionMakerRoles[i].Title == "CEO" {
			ceo = &plan.DecisionMakerRoles[i]
		}
	}
	if ceo == nil || ceo.Seniority != "C-Level" {
		t.Errorf("expected CEO role enriched with seniority, got %+v", ceo)
	}
}

func TestPlan_LLMSynthesis(t *testing.T) {
	p := New(mockProvider(llmResponseJSON), DefaultConfig())
	plan, metrics, err := p.Plan(context.Background(), sampleProfile(), sampleConfig())
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}
	if plan.Generator != "llm" {
		t.Errorf("expected llm generator, got %q", plan.Generator)
	}
	if !metrics.UsedLLM || metrics.LLMFailed {
		t.Errorf("expected UsedLLM=true, LLMFailed=false, got %+v", metrics)
	}
	if plan.Strategy != "Target SaaS and ecommerce SMBs showing support-automation intent." {
		t.Errorf("expected LLM strategy, got %q", plan.Strategy)
	}
	// The "consulting" query must be filtered out by the excluded-keyword rule.
	for _, q := range plan.SearchQueries {
		if q.Query == "boutique consulting firm" {
			t.Errorf("excluded-keyword query was not filtered: %q", q.Query)
		}
	}
	// LLM rule is additive on top of deterministic base rules.
	if !hasRule(plan.PrioritizationRules, "Website maturity") {
		t.Errorf("expected additive LLM rule, got %+v", plan.PrioritizationRules)
	}
	if !hasRule(plan.PrioritizationRules, "ICP industry match") {
		t.Errorf("expected base deterministic rule retained")
	}
	// LLM hint present.
	if !hasHint(plan.QualificationHints, "has_live_chat") {
		t.Errorf("expected additive LLM hint, got %+v", plan.QualificationHints)
	}
}

func TestPlan_LLMFailureFallsBack(t *testing.T) {
	p := New(mockProvider("this is not json"), DefaultConfig())
	plan, metrics, err := p.Plan(context.Background(), sampleProfile(), sampleConfig())
	if err != nil {
		t.Fatalf("Plan returned error: %v", err)
	}
	if !metrics.LLMFailed {
		t.Errorf("expected LLMFailed=true")
	}
	if plan.Generator != "deterministic" {
		t.Errorf("expected deterministic fallback, got %q", plan.Generator)
	}
	if len(plan.SearchQueries) == 0 {
		t.Error("expected fallback queries")
	}
	if len(plan.Warnings) == 0 {
		t.Error("expected a warning about LLM failure")
	}
}

func TestPlan_IsDeterministic(t *testing.T) {
	p := New(nil, DefaultConfig())
	a, _, err := p.Plan(context.Background(), sampleProfile(), sampleConfig())
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := p.Plan(context.Background(), sampleProfile(), sampleConfig())
	if err != nil {
		t.Fatal(err)
	}
	// Zero out non-deterministic provenance before comparison.
	a.PlanID, b.PlanID = "", ""
	b.GeneratedAt = a.GeneratedAt
	if !reflect.DeepEqual(a, b) {
		t.Error("deterministic planner produced differing plans across runs")
	}
}

func TestPlan_GlobalRegionCollapses(t *testing.T) {
	cfg := sampleConfig()
	cfg.IdealCustomer.Countries = []string{"Global"}
	p := New(nil, DefaultConfig())
	plan, _, err := p.Plan(context.Background(), sampleProfile(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.SearchRegions) != 0 {
		t.Errorf("expected no region filter for Global, got %v", plan.SearchRegions)
	}
}

func TestPlan_NilInputs(t *testing.T) {
	p := New(nil, DefaultConfig())
	if _, _, err := p.Plan(context.Background(), nil, sampleConfig()); err == nil {
		t.Error("expected error for nil profile")
	}
	if _, _, err := p.Plan(context.Background(), sampleProfile(), nil); err == nil {
		t.Error("expected error for nil config")
	}
}

func TestPlan_QueryCapsEnforced(t *testing.T) {
	cfg := DefaultConfig()
	cfg.MaxQueries = 5
	cfg.MaxQueriesPerSource = 3
	p := New(nil, cfg)
	plan, _, err := p.Plan(context.Background(), sampleProfile(), sampleConfig())
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.SearchQueries) > 5 {
		t.Errorf("total query cap exceeded: %d", len(plan.SearchQueries))
	}
	perSource := map[SearchSource]int{}
	for _, q := range plan.SearchQueries {
		perSource[q.Source]++
	}
	for src, n := range perSource {
		if n > 3 {
			t.Errorf("per-source cap exceeded for %s: %d", src, n)
		}
	}
}

func TestPlan_MarshalsToJSON(t *testing.T) {
	p := New(mockProvider(llmResponseJSON), DefaultConfig())
	plan, _, err := p.Plan(context.Background(), sampleProfile(), sampleConfig())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := json.Marshal(plan); err != nil {
		t.Errorf("plan does not marshal to JSON: %v", err)
	}
}

// ---- helpers ----

func contains(s []string, v string) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func containsSource(s []SearchSource, v SearchSource) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func hasRule(rules []PrioritizationRule, name string) bool {
	for _, r := range rules {
		if r.Name == name {
			return true
		}
	}
	return false
}

func hasHint(hints []QualificationHint, attr string) bool {
	for _, h := range hints {
		if h.Attribute == attr {
			return true
		}
	}
	return false
}

func TestCleanQueryText(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{
			input:    `site:linkedin.com/in "hiring SDRs" AND "customer support automation"`,
			expected: `hiring SDRs customer support automation`,
		},
		{
			input:    `site:linkedin.com/company "recently raised funding" AND "customer support"`,
			expected: `recently raised funding customer support`,
		},
		{
			input:    `site:web "no-code chatbot" AND "ecommerce"`,
			expected: `no-code chatbot ecommerce`,
		},
		{
			input:    `"migrating from Intercom" OR "migrating from Zendesk"`,
			expected: `migrating from Intercom migrating from Zendesk`,
		},
		{
			input:    `CEO AND (website conversion)`,
			expected: `CEO website conversion`,
		},
		{
			input:    `companies using Intercom`,
			expected: `companies using Intercom`,
		},
	}

	for _, tc := range tests {
		got := cleanQueryText(tc.input)
		if got != tc.expected {
			t.Errorf("cleanQueryText(%q) = %q; expected %q", tc.input, got, tc.expected)
		}
	}
}
