// Package planner is the strategy engine of the lead-generation pipeline. It
// converts a factual BusinessProfile (what the company sells) and a
// CampaignConfig (who the user wants to reach) into a single, structured
// LeadSearchPlan.
//
// The planner NEVER searches, enriches, or scores leads. Its only job is to
// decide the strategy - where to search, what to search, who to target, which
// signals matter, what to exclude, and how results should be prioritized - and
// to emit a deterministic execution plan that the Discovery engine can run
// without any further reasoning.
//
// Pipeline position:
//
//	BusinessProfile + CampaignConfig → [AI Planner] → LeadSearchPlan → Discovery
//
// Design: the plan is assembled deterministically wherever the answer is a
// direct projection of the inputs (regions, industries, sizes, roles, signals,
// exclusions, filters, budgets). An LLM layer synthesizes only the genuinely
// creative artifacts (search queries, prioritization rules, qualification
// hints, and the strategy narrative). When no LLM provider is configured, or a
// call fails, the planner falls back to deterministic query generation so it
// always produces a usable plan.
package planner

import "time"

// Priority is a coarse ranking used across queries, roles, and signals so the
// Discovery engine can order work without re-deriving importance.
type Priority string

const (
	PriorityHigh   Priority = "high"
	PriorityMedium Priority = "medium"
	PriorityLow    Priority = "low"
)

// SearchSource identifies where the Discovery engine should execute a query.
type SearchSource string

const (
	// SourceLinkedInCompany searches LinkedIn company/organization pages -
	// best for firmographic targeting (industry, size, technology).
	SourceLinkedInCompany SearchSource = "linkedin_company"
	// SourceLinkedInPosts searches LinkedIn posts/content - best for
	// intent and buying-signal targeting (hiring, migrations, launches).
	SourceLinkedInPosts SearchSource = "linkedin_posts"
	// SourceWeb searches the open web - a broad fallback source.
	SourceWeb SearchSource = "web"
)

// Role is a decision-maker the outreach should target, enriched with the
// seniority/department context the Discovery and Contact engines can filter on.
type Role struct {
	Title      string   `json:"title"`
	Seniority  string   `json:"seniority,omitempty"`
	Department string   `json:"department,omitempty"`
	Priority   Priority `json:"priority"`
}

// WeightedSignal is a buying signal the plan prioritizes, carrying a 0-100
// weight (higher = stronger buying intent) and a short rationale.
type WeightedSignal struct {
	// ID is the campaign.BuyingSignal identifier (stable, machine-readable).
	ID string `json:"id"`
	// Label is the human-readable signal name.
	Label string `json:"label"`
	// Weight is the relative importance of this signal, 0-100.
	Weight int `json:"weight"`
	// Source is where this signal is most observable during discovery.
	Source SearchSource `json:"source"`
	// Rationale explains why the signal matters for this campaign.
	Rationale string `json:"rationale,omitempty"`
}

// SearchQuery is a single executable query with the intent behind it. The
// Discovery engine runs Query against Source; the remaining fields let it order
// and attribute results without additional reasoning.
type SearchQuery struct {
	Query    string       `json:"query"`
	Source   SearchSource `json:"source"`
	Category string       `json:"category,omitempty"`
	Intent   string       `json:"intent,omitempty"`
	Priority Priority     `json:"priority"`
}

// PrioritizationRule tells the Discovery/Qualification stages how to rank
// candidates. Weight is a 0-100 relative importance.
type PrioritizationRule struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Weight      int    `json:"weight"`
}

// HintDirection indicates whether a qualification hint raises or lowers fit.
type HintDirection string

const (
	HintPositive HintDirection = "positive"
	HintNegative HintDirection = "negative"
)

// QualificationHint is advisory guidance passed forward to the (separate)
// Qualification engine. The planner does not score leads; it only surfaces
// what should count for or against fit, and how strongly.
type QualificationHint struct {
	Attribute string        `json:"attribute"`
	Direction HintDirection `json:"direction"`
	Weight    int           `json:"weight"`
	Rationale string        `json:"rationale,omitempty"`
}

// PlanFilters carries the optional firmographic filters copied from the
// campaign's search filters.
type PlanFilters struct {
	RevenueRange  string `json:"revenue_range,omitempty"`
	FundingStage  string `json:"funding_stage,omitempty"`
	EmployeeCount string `json:"employee_count,omitempty"`
}

// LeadSearchPlan is the single, structured output of the AI Planner and the
// ONLY input the Discovery engine needs. Every field is either a direct
// projection of the inputs or a synthesized strategy artifact - none of it
// requires the downstream engine to reason further.
type LeadSearchPlan struct {
	// Provenance.
	PlanID       string    `json:"plan_id"`
	CampaignID   string    `json:"campaign_id,omitempty"`
	BusinessName string    `json:"business_name,omitempty"`
	Goal         string    `json:"goal,omitempty"`
	GeneratedAt  time.Time `json:"generated_at"`
	Generator    string    `json:"generator"` // "llm" | "deterministic"

	// WHERE to search.
	SearchRegions []string       `json:"search_regions,omitempty"`
	SearchSources []SearchSource `json:"search_sources"`

	// WHAT / WHO to target.
	TargetIndustries   []string         `json:"target_industries,omitempty"`
	TargetCompanySizes []string         `json:"target_company_sizes,omitempty"`
	DecisionMakerRoles []Role           `json:"decision_maker_roles,omitempty"`
	BuyingSignals      []WeightedSignal `json:"buying_signals,omitempty"`
	Filters            PlanFilters      `json:"filters,omitempty"`

	// HOW to search.
	SearchQueries []SearchQuery `json:"search_queries"`

	// Intent-signal seeds (populated at discovery time from the campaign, not by
	// the planner LLM). CompetitorURLs are competitor LinkedIn company pages whose
	// post engagers are high-intent leads; PainKeywords are the pain-point phrases
	// whose public posters are high-intent leads. Both drive the LinkedIn posts
	// provider (FindLinkedInSignals).
	CompetitorURLs []string `json:"competitor_urls,omitempty"`
	PainKeywords   []string `json:"pain_keywords,omitempty"`

	// What to exclude.
	ExcludedIndustries   []string `json:"excluded_industries,omitempty"`
	ExcludedCompanies    []string `json:"excluded_companies,omitempty"`
	ExcludedRegions      []string `json:"excluded_regions,omitempty"`
	ExcludedTechnologies []string `json:"excluded_technologies,omitempty"`
	ExcludedKeywords     []string `json:"excluded_keywords,omitempty"`

	// How to rank and qualify results.
	PrioritizationRules []PrioritizationRule `json:"prioritization_rules,omitempty"`
	QualificationHints  []QualificationHint  `json:"qualification_hints,omitempty"`

	// Budgets - hard caps for the Discovery engine.
	MaxCompanies int `json:"max_companies"`
	MaxContacts  int `json:"max_contacts"`

	// Human-readable strategy summary and any non-fatal issues.
	Strategy string   `json:"strategy,omitempty"`
	Warnings []string `json:"warnings,omitempty"`
}

// AllQueriesFor returns the query strings for a given source, preserving order.
func (p *LeadSearchPlan) AllQueriesFor(src SearchSource) []string {
	var out []string
	for _, q := range p.SearchQueries {
		if q.Source == src {
			out = append(out, q.Query)
		}
	}
	return out
}
