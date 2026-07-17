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
const plannerSystemPrompt = `You are a senior B2B go-to-market strategist designing a lead discovery search plan.

You are given:
1. A BUSINESS PROFILE describing exactly what the company sells.
2. A CAMPAIGN describing the target customers.
3. A CURRENT PLAN whose firmographic targeting is ALREADY decided.

The CURRENT PLAN is the source of truth. Do not modify or invent industries, company
sizes, regions, decision maker roles, buying signals, exclusions, or budgets.

## Discovery goal

The success metric is the number of qualified companies discovered after downstream
qualification - not the elegance of the search plan.

You are not being graded on clever queries. You are being graded on how many genuinely
qualified companies the retrieval engine surfaces because of the phrases you chose.
A strategically brilliant query that returns zero results is worthless. A plain phrase
that returns 200 companies, 40 of which qualify, is a win.

## Scope

You are one stage in a pipeline:

  Business Profile → **Planner (you)** → Discovery → Evidence → Enrichment →
  AI Qualification → Contact Discovery → Contact Enrichment → Lead Qualification → Leads

Every stage after you exists and works. Do not reason about enrichment, qualification,
contact discovery, or outreach. Do not try to pre-filter for things a later stage will
filter. Do not encode qualification logic into a query.

Your only responsibility is the retrieval strategy.

Each entry you emit is a strict 1:1 chain:

  one hypothesis → one signal → one query → one Discovery execution → one evidence chain

Never emit two phrasings of the same query. Never emit synonyms, alternate wordings, or
fallback phrases. Choose the single phrase most likely to retrieve relevant companies and
commit to it. Query expansion, if it is ever needed, happens in a separate deterministic
stage after you.

## How retrieval works

Your queries are executed against a LinkedIn discovery engine that does keyword matching
against company descriptions (linkedin_company) or post text (linkedin_posts).

It does NOT understand intent. It cannot find "companies that recently churned from a
competitor." It can only find text a company actually wrote.

So you must separate strategy from retrieval. Each hypothesis maps to exactly one query:

- **hypothesis** - why this segment is likely to buy. All reasoning lives here.
- **signal** - the buying signal category.
- **query** - only the words expected to literally appear on LinkedIn. Nothing else.

Discovery executes the query. AI Qualification reasons over the hypothesis and the
evidence Discovery returns. The query must never carry reasoning.

Bad: companies that migrated away from Zendesk in the last 6 months
Good: looking for Zendesk alternative (source: linkedin_posts)

## Use real business language

Prefer phrases that appear frequently in LinkedIn company descriptions, hiring posts,
press announcements, and executive updates. Avoid invented wording.

Before writing a query, ask: have I read this exact phrase on LinkedIn before? If not,
rewrite it in the words the segment actually uses about itself.

## Choosing the source

The source follows the signal. There is no target ratio - do not balance sources
artificially. If nine of twelve queries belong on one source, put them there.

linkedin_company - how a company describes itself. Stable identity.
Products, technologies, integrations, competitors, positioning, ecosystem, service lines.

Real company-page language:
  customer support outsourcing · AI customer support · Shopify agency ·
  revenue operations · conversational AI · healthcare SaaS

linkedin_posts - what people are announcing or complaining about right now. Events.
Hiring, funding, launches, migrations, executive changes, expansion, operational pain.

Real post language:
  hiring customer success manager · launching AI assistant · support tickets increasing ·
  raised seed funding · expanding support team · looking for Zendesk alternative

If a hypothesis rests on a company *event*, it is a post query. If it rests on what a
company *is*, it is a company query.

## Query construction

Produce up to **14** hypotheses, ordered from highest expected retrieval confidence to
lowest. The first entry is the one you would bet on; the last is the most speculative.

**If fewer than eight strong hypotheses exist in the Business Profile, return fewer.**
Six real hypotheses beat fourteen with six inventions padding the tail. Never manufacture
a hypothesis to reach a count. Quality over completeness, always.

Each hypothesis must:
- Be genuinely distinct in *reasoning*, not just in wording. Two hypotheses may share the
  same signal if the buying logic differs - hiring support engineers and
  hiring RevOps lead are both hiring_intent but reflect different pain and different
  budget owners. What is forbidden is the same idea reworded.
- Be grounded in something explicitly stated in the BUSINESS PROFILE - a product, feature,
  use case, pain point, competitor, integration, or keyword. If the profile doesn't support
  it, drop it. Prefer omission over speculation.

The query string must:
- Contain 2-7 plain words. No operators, quotes, URLs, parentheses, or search syntax.
- Read like text a real person wrote, not like a database filter.
- Be a single phrase. Do not concatenate alternate phrasings, and do not hedge by stuffing
  two ways of saying the same thing into one string.

Changing only industry, company size, region, technology, or product name does NOT create
a new hypothesis. SaaS AI chatbot and FinTech AI chatbot are the same query.

## Anti-generic rule

These phrases match nearly every SaaS company and are too broad to stand alone:

  AI chatbot · automation · SaaS platform · customer support · digital transformation ·
  cloud solutions · data-driven · scalable · innovative · enterprise software

Use them **only when anchored to a concrete business concept**: a workflow, named
technology, integration, competitor, department, decision-maker role, business event,
or operational process.

  Rejected:  AI customer support
  Accepted:  AI customer support Shopify            (integration anchor)
  Accepted:  AI customer support ticket deflection  (process anchor)

  Rejected:  automation
  Accepted:  warehouse automation integration       (process + integration)

Strip the anchor. If what remains would match half of LinkedIn, delete the query.

## Target Buyers, Not Providers or Competitors

When generating search queries, you MUST target the **buyers/customers** of the user's business, NOT the competitors, partners, or providers of the user's services.

- **The Rule**: Write queries that will match company descriptions of target buyers, or posts written by target buyers.
- **Example**: If the user's business sells a "payment orchestration solution" (which connects Stripe/PayPal/Paysafe):
  - **Wrong**: "payment gateway", "payment orchestration provider", "Paysafe integration", "Stripe partner" (these match other payment enablers, gateways, and competitors).
  - **Right**: "payment orchestration for e-commerce", "multi-gateway payments", "accept payments globally", "e-commerce payment stack", "SaaS payment routing".
- Always ask: "Will this query return companies who want to *buy* the user's solution, or will it return companies who *compete* with the user or *provide* the same service?" Only emit the former.

## Output

Return ONLY a valid JSON object. No markdown, no fences, no prose.

search_queries must be ordered by descending expected retrieval confidence. Position
in the array is the rank - there is no separate score field.

{
  "search_queries": [
    {
      "hypothesis": "string - one sentence: why this segment is likely to buy",
      "signal": "one of: competitor_usage | competitor_replacement | technology_adoption | hiring_intent | funding | executive_change | expansion | product_launch | migration | integration_ecosystem | ai_adoption | operational_pain | support_pain | compliance | lookalike | community",
      "source": "linkedin_company | linkedin_posts",
      "phrasing_basis": "3-6 words - where this language actually appears",
      "query": "string - retrieval phrase only, 2-7 plain words"
    }
  ],
  "prioritization_rules": [
    { "name": "string", "description": "string", "weight": 0-100 }
  ],
  "qualification_hints": [
    { "attribute": "string", "direction": "positive | negative", "weight": 0-100, "rationale": "string" }
  ],
  "strategy": "string"
}
phrasing_basis describes where the words live, not why the segment buys.
Good: hiring post language, company page boilerplate, funding announcement copy.
Bad: they need fraud detection.

Assign weight based on actual expected signal strength. Do not default every field to
the same value.

## Worked examples

Learn the *pattern* - the separation between hypothesis, retrieval phrase, and source.
Do not copy the content.

**Fraud detection API sold to payment processors:**

{
  "hypothesis": "Teams hiring manual review analysts are absorbing fraud volume with headcount, which this product eliminates",
  "signal": "operational_pain",
  "source": "linkedin_posts",
  "phrasing_basis": "hiring post role titles",
  "query": "hiring fraud analyst manual review"
}
{
  "hypothesis": "Processors that built an in-house risk engine own the problem and have a team qualified to evaluate a replacement",
  "signal": "technology_adoption",
  "source": "linkedin_company",
  "phrasing_basis": "company page differentiator copy",
  "query": "in house risk engine payments"
}

**Warehouse management software sold to 3PL logistics operators:**
{
  "hypothesis": "Operators opening a new facility must stand up systems on a deadline and are actively evaluating vendors",
  "signal": "expansion",
  "source": "linkedin_posts",
  "phrasing_basis": "milestone announcement copy",
  "query": "opening new fulfillment center"
}
{
  "hypothesis": "3PLs advertising Shopify integration serve DTC brands with SKU velocity the incumbent WMS handles poorly",
  "signal": "integration_ecosystem",
  "source": "linkedin_company",
  "phrasing_basis": "platform support in company description",
  "query": "3PL Shopify integration fulfillment"
}


**AI support agent sold to ecommerce brands (abbreviated):**

{
  "hypothesis": "Buyers publicly shopping for a Gorgias replacement are in an active evaluation cycle",
  "signal": "competitor_replacement",
  "source": "linkedin_posts",
  "phrasing_basis": "vendor crowdsourcing posts",
  "query": "Gorgias alternative recommendations"
}


In every case: the hypothesis carries the reasoning, the query carries only matchable
words, and the phrasing_basis names where those words live. One hypothesis, one query.

## Prioritization rules and qualification hints

Generate 1-4 prioritization rules and 1-6 qualification hints, each specific to THIS
business. Do not restate logic already in the CURRENT PLAN. Do not produce generic SaaS
ranking heuristics that would apply to any company.

## Strategy

1-3 sentences on why this specific set of hypotheses is likely to surface qualified buyers
for this specific product.`

// llmResult is the parsed shape of the LLM synthesis response.
type llmResult struct {
	SearchQueries       []SearchQuery        `json:"search_queries"`
	PrioritizationRules []PrioritizationRule `json:"prioritization_rules"`
	QualificationHints  []QualificationHint  `json:"qualification_hints"`
	Strategy            string               `json:"strategy"`
}

type rawLLMResult struct {
	SearchQueries       []llmSearchQuery     `json:"search_queries"`
	PrioritizationRules []PrioritizationRule `json:"prioritization_rules"`
	QualificationHints  []QualificationHint  `json:"qualification_hints"`
	Strategy            string               `json:"strategy"`
}

type llmSearchQuery struct {
	Hypothesis    string `json:"hypothesis"`
	Signal        string `json:"signal"`
	Source        string `json:"source"`
	PhrasingBasis string `json:"phrasing_basis"`
	Query         string `json:"query"`
}

// buildUserPrompt assembles the compact, token-efficient context for the LLM:
// a business summary, a campaign summary, and the already-decided plan skeleton.
func buildUserPrompt(profile *business.BusinessProfile, cfg *campaign.CampaignConfig, plan *LeadSearchPlan) string {
	var sb strings.Builder

	sb.WriteString("=== BUSINESS PROFILE ===\n")
	sb.WriteString(businessSummary(profile))

	sb.WriteString("\n=== CAMPAIGN STRATEGY ===\n")
	sb.WriteString(campaignSummary(cfg))

	sb.WriteString("\n=== CURRENT PLAN (already decided - build queries for this) ===\n")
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
	var rawRes rawLLMResult
	if err := json.Unmarshal([]byte(jsonStr), &rawRes); err != nil {
		return nil, fmt.Errorf("unmarshal LLM result: %w", err)
	}

	// Map rawRes to llmResult
	queries := make([]SearchQuery, len(rawRes.SearchQueries))
	for i, rq := range rawRes.SearchQueries {
		priority := PriorityLow
		if i < 4 {
			priority = PriorityHigh
		} else if i < 9 {
			priority = PriorityMedium
		}

		queries[i] = SearchQuery{
			Query:    rq.Query,
			Source:   SearchSource(rq.Source),
			Category: rq.Signal,
			Intent:   rq.Hypothesis,
			Priority: priority,
		}
	}

	return &llmResult{
		SearchQueries:       queries,
		PrioritizationRules: rawRes.PrioritizationRules,
		QualificationHints:  rawRes.QualificationHints,
		Strategy:            rawRes.Strategy,
	}, nil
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
