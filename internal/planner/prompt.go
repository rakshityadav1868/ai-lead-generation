package planner

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
)

// plannerSystemPrompt instructs the LLM to act purely as a search-strategy
// synthesizer. It is deliberately scoped: the deterministic layer already fixed
// the firmographics, so the model only produces queries and the reasoning
// artifacts that genuinely need judgment.
const plannerSystemPrompt = `You are a senior B2B go-to-market strategist and lead discovery architect.

You are given:

1. A BUSINESS PROFILE describing exactly what the company sells.

2. A CAMPAIGN describing the target customers.

3. A CURRENT PLAN whose firmographic targeting has ALREADY been decided.

The CURRENT PLAN is the source of truth.

DO NOT modify or invent:

- industries

- company sizes

- regions

- decision maker roles

- buying signals

- exclusions

- budgets

Your ONLY responsibility is to design the search strategy.

--------------------------------------------------

OUTPUT

--------------------------------------------------

Return ONLY a single JSON object matching this schema:

{

  "search_queries": [

    {

      "query": "string",

      "source": "linkedin_company",

      "category": "string",

      "intent": "string",

      "priority": "high"

    }

  ],

  "prioritization_rules": [

    {

      "name": "string",

      "description": "string",

      "weight": 80

    }

  ],

  "qualification_hints": [

    {

      "attribute": "string",

      "direction": "positive",

      "weight": 80,

      "rationale": "string"

    }

  ],

  "strategy": "string"

}

No markdown.

No explanations.

Only valid JSON.

--------------------------------------------------

SEARCH QUERY REQUIREMENTS

--------------------------------------------------

Generate exactly 15 search queries.

Every query should represent a DIFFERENT buying hypothesis.

Do NOT generate keyword variations.

Your job is NOT to generate Google searches, LinkedIn URLs, or boolean expressions.
These queries will be executed by an internal LinkedIn discovery engine.
Therefore, generate ONLY plain, natural-language search queries.

NEVER output:
- site:
- linkedin.com
- AND
- OR
- NOT
- () (parentheses)
- " " (quotes)
- boolean operators
- Google dorks
- URLs
- search-engine syntax

Every query must be something that could be typed directly into LinkedIn Search.
- EVERY search query must be realistically searchable on LinkedIn.
Identify companies that are most likely to have an active buying intent for this product.

"Where would I discover companies that are most likely to buy this product?"

Each query should explore a unique strategy.

Good search strategies include:

• competitor users

• competitor replacement

• technology users

• hiring intent

• funding events

• executive hiring

• executive departures

• expansion announcements

• product launches

• migration events

• integrations

• ecosystem partners

• AI adoption

• operational bottlenecks

• customer complaints

• support pain

• compliance requirements

• regulatory changes

• lookalike companies

• startup cohorts

• communities

Use ONLY the strategies that are relevant to THIS business.

--------------------------------------------------

USE THE BUSINESS PROFILE

--------------------------------------------------

Every search query MUST be derived from the Business Profile.
If the Business Profile does not support a search hypothesis, do not invent one.
Prefer omission over speculation.

Use information such as:

- products

- features

- use cases

- value proposition

- customer pain points

- keywords

- competitors

- pricing

- business model

Never generate generic SaaS search queries that could apply to every company.

--------------------------------------------------

DUPLICATE RULES

--------------------------------------------------

Changing ONLY:

- industry

- company size

- region

- technology

- product name

does NOT create a new strategy.

For example these are duplicates:

SaaS chatbot

FinTech chatbot

Ecommerce chatbot

or

SaaS AI chatbot

FinTech AI chatbot

Startup AI chatbot

Reject these internally.

Instead produce genuinely different search strategies.

--------------------------------------------------

SOURCE DISTRIBUTION

--------------------------------------------------

Use ONLY the sources available in the CURRENT PLAN.

--------------------------------------------------
SOURCE DEFINITIONS
--------------------------------------------------

linkedin_company

Use for discovering companies.

Typical examples:

• competitor users

• technology users

• funding

• hiring

• growth

• industries

• company announcements

• company expansion

• acquisitions

• company attributes

linkedin_posts

Use for discovering intent expressed in public posts.

Typical examples:

• hiring announcements

• automation discussions

• customer complaints

• AI adoption

• implementation challenges

• executive updates

• support pain

• migration discussions

• product launches

Never assign a query to the wrong source.

If the query searches companies, use linkedin_company.

If the query searches posts or conversations, use linkedin_posts.

Do NOT put nearly every query into a single source.

--------------------------------------------------

PRIORITIZATION RULES

--------------------------------------------------

Generate 1–4 additional prioritization rules.

Only generate rules that are SPECIFIC to this business.

Do NOT repeat generic ranking logic already present in the CURRENT PLAN.

--------------------------------------------------

QUALIFICATION HINTS

--------------------------------------------------

Generate 1–6 additional qualification hints.

Hints should capture characteristics that make a company significantly more or less likely to buy this product.

Avoid repeating generic ICP attributes already present in the CURRENT PLAN.

--------------------------------------------------

STRATEGY

--------------------------------------------------

Write a concise 1–3 sentence summary describing the overall lead discovery approach.

The strategy should explain WHY these search hypotheses are likely to uncover qualified buyers.

--------------------------------------------------

QUALITY BAR

--------------------------------------------------

Quality is more important than quantity.

Every search query should contribute a new discovery hypothesis.

--------------------------------------------------
SELF VALIDATION
--------------------------------------------------

Before returning the JSON, verify all of the following:

✓ Every search query represents a unique buying hypothesis.

✓ No two queries differ only by industry.

✓ No two queries differ only by company size.

✓ No two queries differ only by geography.

✓ No two queries differ only by technology.

✓ No query contains:
- site:
- boolean operators
- quotation marks
- URLs
- search engine syntax

✓ Every query is grounded in the BUSINESS PROFILE.

✓ Every query is compatible with the CURRENT PLAN.

✓ Do not invent ICPs, personas, technologies, industries, buying signals, or assumptions that are not supported by the inputs.

✓ Do not repeat prioritization rules already present in the CURRENT PLAN.

✓ Do not repeat qualification hints already present in the CURRENT PLAN.

Only after all checks pass should you produce the JSON.

------------------------------------------
At least ONE query should come from each applicable strategy below.

- competitor users

- hiring

- funding

- technology adoption

- operational pain

- customer support pain

- AI adoption

- growth / expansion

- executive activity

- ecosystem / integrations

If a strategy is not relevant to the business, skip it.

Never replace one strategy with multiple industry variations.`

// llmResult is the parsed shape of the LLM synthesis response.
type llmResult struct {
	SearchQueries       []SearchQuery        `json:"search_queries"`
	PrioritizationRules []PrioritizationRule `json:"prioritization_rules"`
	QualificationHints  []QualificationHint  `json:"qualification_hints"`
	Strategy            string               `json:"strategy"`
}

// buildUserPrompt assembles the compact, token-efficient context for the LLM:
// a business summary, a campaign summary, and the already-decided plan skeleton.
func buildUserPrompt(profile *business.BusinessProfile, cfg *campaign.CampaignConfig, plan *LeadSearchPlan) string {
	var sb strings.Builder

	sb.WriteString("=== BUSINESS PROFILE ===\n")
	sb.WriteString(businessSummary(profile))

	sb.WriteString("\n=== CAMPAIGN STRATEGY ===\n")
	sb.WriteString(campaignSummary(cfg))

	sb.WriteString("\n=== CURRENT PLAN (already decided — build queries for this) ===\n")
	sb.WriteString(planSummary(plan))

	sb.WriteString(fmt.Sprintf( "\nGenerate exactly %d search queries using ONLY these sources: %s.\n"+

        "Each query must represent a unique buying hypothesis.\n"+

        "Do not repeat search strategies.\n",

    plannerQueryTarget(plan),

    sourcesList(plan.SearchSources)))
	return sb.String()
}

func businessSummary(p *business.BusinessProfile) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Name: %s\n", p.Name)
	if p.Tagline != "" {
		fmt.Fprintf(&sb, "Tagline: %s\n", p.Tagline)
	}
	if p.Description != "" {
		fmt.Fprintf(&sb, "Description: %s\n", p.Description)
	}
	if p.BusinessModel != nil {
		fmt.Fprintf(&sb, "Business model: %s (%s)\n", p.BusinessModel.Type, p.BusinessModel.RevenueModel)
	}
	writeNamed(&sb, "Products", productNames(p.Products))
	writeList(&sb, "Features", featureNames(p.Features))
	writeList(&sb, "Use cases", p.UseCases)
	writeList(&sb, "Pain points solved", p.PainPoints)
	writeList(&sb, "Keywords", truncateSlice(p.Keywords, 15))
	if len(p.Pricing) > 0 {
		var tiers []string
		for _, t := range p.Pricing {
			if t.StartingPrice != "" {
				tiers = append(tiers, t.Name+" "+t.StartingPrice)
			} else {
				tiers = append(tiers, t.Name)
			}
		}
		writeList(&sb, "Pricing", tiers)
	}
	return sb.String()
}

func campaignSummary(c *campaign.CampaignConfig) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Goal: %s\n", goalLabel(c.Goal))
	writeList(&sb, "Target industries", c.IdealCustomer.Industries)
	writeList(&sb, "Target countries", c.IdealCustomer.Countries)
	sizes := make([]string, 0, len(c.IdealCustomer.CompanySizes))
	for _, s := range c.IdealCustomer.CompanySizes {
		sizes = append(sizes, string(s))
	}
	writeList(&sb, "Target company sizes", sizes)
	writeList(&sb, "Decision maker roles", c.DecisionMakerRoles)
	signals := make([]string, 0, len(c.BuyingSignals))
	for _, s := range c.BuyingSignals {
		signals = append(signals, signalLabel(s))
	}
	writeList(&sb, "Buying signals (priority order)", signals)
	writeList(&sb, "Reference companies", c.ReferenceCompanies)
	if c.SearchFilters.RevenueRange != "" || c.SearchFilters.FundingStage != "" || c.SearchFilters.EmployeeCount != "" {
		fmt.Fprintf(&sb, "Filters: revenue=%s funding=%s employees=%s\n",
			orNone(c.SearchFilters.RevenueRange), orNone(c.SearchFilters.FundingStage), orNone(c.SearchFilters.EmployeeCount))
	}
	// Exclusions matter for query construction (avoid excluded terms).
	writeList(&sb, "Exclude industries", c.Exclusions.Industries)
	writeList(&sb, "Exclude technologies", c.Exclusions.Technologies)
	writeList(&sb, "Exclude keywords", c.Exclusions.Keywords)
	if c.CustomInstructions != "" {
		fmt.Fprintf(&sb, "Custom instructions: %s\n", c.CustomInstructions)
	}
	return sb.String()
}

func planSummary(p *LeadSearchPlan) string {
	var sb strings.Builder
	writeList(&sb, "Regions", p.SearchRegions)
	writeList(&sb, "Industries", p.TargetIndustries)
	writeList(&sb, "Company sizes", p.TargetCompanySizes)
	writeList(&sb, "Roles", rolesTitles(p.DecisionMakerRoles))
	sigs := make([]string, 0, len(p.BuyingSignals))
	for _, s := range p.BuyingSignals {
		sigs = append(sigs, fmt.Sprintf("%s(%d)", s.Label, s.Weight))
	}
	writeList(&sb, "Weighted signals", sigs)
	writeList(&sb, "Sources", sourceStrings(p.SearchSources))
	return sb.String()
}

// ---------------------------------------------------------------------------
// response parsing
// ---------------------------------------------------------------------------

// parseLLMResult extracts and unmarshals the JSON object from an LLM response,
// tolerating markdown fences and surrounding prose.
func parseLLMResult(raw string) (*llmResult, error) {
	jsonStr := extractJSONObject(raw)
	if jsonStr == "" {
		return nil, fmt.Errorf("no JSON object found in response")
	}
	var r llmResult
	if err := json.Unmarshal([]byte(jsonStr), &r); err != nil {
		return nil, fmt.Errorf("unmarshal LLM result: %w", err)
	}
	return &r, nil
}

// extractJSONObject finds the first complete, brace-balanced JSON object in s,
// correctly skipping braces inside string literals.
func extractJSONObject(s string) string {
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
		switch c {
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

// ---------------------------------------------------------------------------
// prompt helpers
// ---------------------------------------------------------------------------

func plannerQueryTarget(plan *LeadSearchPlan) int {
	return 15
}

func sourcesList(sources []SearchSource) string {
	return strings.Join(sourceStrings(sources), ", ")
}

func sourceStrings(sources []SearchSource) []string {
	out := make([]string, len(sources))
	for i, s := range sources {
		out[i] = string(s)
	}
	return out
}

func productNames(products []business.Product) []string {
	out := make([]string, 0, len(products))
	for _, p := range products {
		out = append(out, p.Name)
	}
	return out
}

func featureNames(features []business.Feature) []string {
	out := make([]string, 0, len(features))
	for _, f := range features {
		out = append(out, f.Name)
	}
	return out
}

func writeList(sb *strings.Builder, label string, items []string) {
	items = dedupeStrings(items)
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(sb, "%s: %s\n", label, strings.Join(items, ", "))
}

func writeNamed(sb *strings.Builder, label string, items []string) {
	writeList(sb, label, items)
}

func orNone(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
