package expansion

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

const expansionSystemPrompt = `You are a Senior B2B GTM SDR Lead and Query Expansion Engine.
Your primary objective is to expand the planner's initial search queries into a globally optimized, highly diverse set of search queries.

CRITICAL RULES:
1. MAXIMIZE DISCOVERY DIVERSITY & ICP ANGLES (BROAD QUERIES ONLY):
   - Each expanded query MUST target a genuinely different angle of the Ideal Customer Profile (ICP) instead of repeating the same search intent.
   - Broaden queries rather than narrowing them. DO NOT add unnecessary/restrictive words that reduce LinkedIn search results (such as employee counts, company locations, or generic descriptors like "startup with 1-50 employees").
   - DO NOT generate minor wording variations, syntactic permutations, or word-reordered versions of the same query (e.g., do NOT generate "Shopify startup", "Shopify startup hiring", or "Hiring Shopify startup" as they return nearly identical LinkedIn search results).
   - Preference must always be given to introducing new discovery dimensions and semantic angles. For example, if expanding a parent query like "Shopify startup":
     * DO NOT generate: "Shopify startup hiring", "Shopify company startup", "Hiring Shopify startup", or "Shopify store with 1-50 employees".
     * DO generate diverse and broad semantic angles:
       - Alternative platforms/ecosystems: "WooCommerce", "BigCommerce", "Magento"
       - Vertical/Business model definitions: "DTC brand", "Online Retail", "Ecommerce startup", "Online retailer"
       - Technology/scale variations: "Shopify", "Shopify Plus", "headless commerce"
   - Expand across the full dimension space where relevant: Platform variants (e.g. WooCommerce, BigCommerce, Magento), Industry/Vertical terminology, Technology stack variants, Competitors, Alternative wording, Buying-triggers, and Pain points.
2. COMPANY VS POST QUERY SEPARATION:
   - company_queries MUST ONLY contain queries designed to search LinkedIn Companies/Organizations (targeting company scale, technologies, certifications, and industries).
   - post_queries MUST ONLY contain queries designed to search LinkedIn Posts/Content (targeting competitor comparisons, migrations, hiring announcements, and pain points).
3. ORTHOGONAL DISCOVERY ANGLES: Generate orthogonal discovery angles rather than simple synonyms or wording adjustments.
4. PRESERVE LINEAGE: For every expanded query, you MUST provide:
   - "query": The new expanded search query string. Do NOT alter the parent query string, just generate a new clean query.
   - "parent_query": The exact original query this was expanded from.
   - "expansion_type": The type of expansion (e.g., "Competitor", "Alternative", "Migration", "Pain Point", "Hiring", "Job Title", "Category", "Technology", "Funding", "Region", "Community").
   - "reason": A concise reason explaining why this expanded query is relevant to the original query and the GTM strategy.
   - "planner_category": The category of the parent query.
   - "priority": The priority of the expanded query. Preserve or adjust the original query's priority ("High" | "Medium" | "Low").
   - "confidence": Your confidence in this query (integer 0-100).
5. ELIMINATE DUPLICATE INTENT: Ensure there is no repeated intent or near-duplicate queries in the output. Keep search terms clean and distinct.

Your output MUST be a single, valid JSON object matching the following JSON schema:
{
  "company_queries": [
    {
      "query": "string expanded query",
      "parent_query": "string parent query",
      "expansion_type": "string",
      "reason": "string",
      "planner_category": "string",
      "priority": "High | Medium | Low",
      "confidence": 90
    }
  ],
  "post_queries": [
    {
      "query": "string expanded query",
      "parent_query": "string parent query",
      "expansion_type": "string",
      "reason": "string",
      "planner_category": "string",
      "priority": "High | Medium | Low",
      "confidence": 95
    }
  ]
}

DO NOT wrap output in markdown code blocks. Return raw JSON text only.`

type Engine struct {
	provider                  llm.Provider
	maxTotalCompanyQueries    int
	maxTotalPostQueries       int
	minConfidenceThreshold    int
	maxDiversityConcentration float64
}

type llmExpansionResponse struct {
	CompanyQueries []types.QueryStrategy `json:"company_queries"`
	PostQueries    []types.QueryStrategy `json:"post_queries"`
}

func NewEngine(
	provider llm.Provider,
	maxTotalCompanyQueries int,
	maxTotalPostQueries int,
	minConfidenceThreshold int,
	maxDiversityConcentration float64,
) *Engine {
	if maxTotalCompanyQueries <= 0 {
		maxTotalCompanyQueries = 80
	}
	if maxTotalPostQueries <= 0 {
		maxTotalPostQueries = 60
	}
	if minConfidenceThreshold <= 0 {
		minConfidenceThreshold = 70
	}
	if maxDiversityConcentration <= 0 {
		maxDiversityConcentration = 0.35
	}
	return &Engine{
		provider:                  provider,
		maxTotalCompanyQueries:    maxTotalCompanyQueries,
		maxTotalPostQueries:       maxTotalPostQueries,
		minConfidenceThreshold:    minConfidenceThreshold,
		maxDiversityConcentration: maxDiversityConcentration,
	}
}

// Expand runs the query expansion workflow using a single global LLM call, with up to one retry if the diversity validation fails.
func (e *Engine) Expand(ctx context.Context, plan *types.PlannerStrategy) (*types.PlannerStrategy, *types.PipelineMetrics, error) {
	metrics := &types.PipelineMetrics{}
	metrics.PlannerQueries = len(plan.CompanyQueries) + len(plan.PostQueries)

	// Fallback to original plan in case of failures
	fallback := func() (*types.PlannerStrategy, *types.PipelineMetrics, error) {
		// Populate original lineage
		for i := range plan.CompanyQueries {
			plan.CompanyQueries[i].ParentQuery = plan.CompanyQueries[i].Query
			plan.CompanyQueries[i].ExpansionType = "original"
			plan.CompanyQueries[i].PlannerCategory = plan.CompanyQueries[i].Category
		}
		for i := range plan.PostQueries {
			plan.PostQueries[i].ParentQuery = plan.PostQueries[i].Query
			plan.PostQueries[i].ExpansionType = "original"
			plan.PostQueries[i].PlannerCategory = plan.PostQueries[i].Category
		}
		metrics.ExpandedQueries = metrics.PlannerQueries
		metrics.RemovedDuplicates = 0
		if metrics.PlannerQueries > 0 {
			metrics.ExpansionRatio = 1.0
		}
		metrics.UniqueDiscoveryCategories = e.countUniqueCategories(append(plan.CompanyQueries, plan.PostQueries...))
		metrics.CoverageDiversityScore = float64(metrics.UniqueDiscoveryCategories) / float64(metrics.PlannerQueries)
		metrics.AverageConfidence = e.averageConfidence(append(plan.CompanyQueries, plan.PostQueries...))
		return plan, metrics, nil
	}

	if metrics.PlannerQueries == 0 {
		return fallback()
	}

	// Calculate unique original categories for diversity validation
	originalCategories := make(map[string]bool)
	for _, q := range append(plan.CompanyQueries, plan.PostQueries...) {
		if q.Category != "" {
			originalCategories[strings.ToLower(q.Category)] = true
		}
	}
	originalCategoriesCount := len(originalCategories)

	// Prepare LLM request context
	planJSONBytes, err := json.Marshal(plan)
	if err != nil {
		return fallback()
	}
	userPrompt := fmt.Sprintf("Business GTM Context and Planner Strategy:\n%s\n\nGenerate expanded queries based on the planner queries present in the strategy.", string(planJSONBytes))

	var rawResponse string
	var parsed llmExpansionResponse

	// Single LLM call with up to 1 retry on diversity failure
	for attempt := 1; attempt <= 2; attempt++ {
		currentPrompt := userPrompt
		if attempt == 2 {
			currentPrompt += "\n\nWARNING: The previous output failed the diversity check. Please generate a more diverse, orthogonal set of search queries covering different semantic angles of the ICP (e.g. alternative platforms, different business models, related technologies) instead of just rewording, swapping word order, or adding/removing generic terms to generate variations of the same search intent."
		}

		resp, err := e.provider.Complete(ctx, llm.CompletionRequest{
			SystemPrompt: expansionSystemPrompt,
			UserPrompt:   currentPrompt,
			// Recall-first expansion produces dozens of queries per type with
			// full lineage; the legacy 8k budget truncated large outputs.
			MaxTokens:   16000,
			Temperature: 0.2,
		})
		if err != nil {
			if attempt == 2 {
				return fallback()
			}
			continue
		}

		content := strings.TrimSpace(resp.Content)
		content = strings.TrimPrefix(content, "```json")
		content = strings.TrimPrefix(content, "```")
		content = strings.TrimSuffix(content, "```")
		content = strings.TrimSpace(content)
		rawResponse = content

		if err := json.Unmarshal([]byte(rawResponse), &parsed); err != nil {
			if attempt == 2 {
				return fallback()
			}
			continue
		}

		// Run Diversity Check
		allExpanded := append(parsed.CompanyQueries, parsed.PostQueries...)
		isDiverse, _ := e.checkDiversity(allExpanded, originalCategoriesCount)
		if isDiverse {
			break
		}

		// If attempt is 1, loop will retry with the diversity warning
		if attempt == 2 {
			// Out of retries, proceed with what we have
			break
		}
	}

	// 1. Manually inject original queries as "original" if they were not returned
	parsed.CompanyQueries = e.injectOriginals(plan.CompanyQueries, parsed.CompanyQueries)
	parsed.PostQueries = e.injectOriginals(plan.PostQueries, parsed.PostQueries)

	// 2. Perform internal semantic deduplication
	dedupedCompanies, compRemoved := e.deduplicateQueries(parsed.CompanyQueries)
	dedupedPosts, postRemoved := e.deduplicateQueries(parsed.PostQueries)

	metrics.RemovedDuplicates = compRemoved + postRemoved

	// 3. Filter by MinConfidenceThreshold
	filteredCompanies := e.filterConfidence(dedupedCompanies)
	filteredPosts := e.filterConfidence(dedupedPosts)

	// 4. Sort and Limit/Cap to Search Budget
	finalCompanies := e.sortAndLimit(filteredCompanies, e.maxTotalCompanyQueries)
	finalPosts := e.sortAndLimit(filteredPosts, e.maxTotalPostQueries)

	// Populate expanded plan
	expandedPlan := *plan
	expandedPlan.CompanyQueries = finalCompanies
	expandedPlan.PostQueries = finalPosts

	// Compute Expansion Metrics
	allFinal := append(finalCompanies, finalPosts...)
	metrics.ExpandedQueries = len(allFinal)
	if metrics.PlannerQueries > 0 {
		metrics.ExpansionRatio = float64(metrics.ExpandedQueries) / float64(metrics.PlannerQueries)
	}
	metrics.UniqueDiscoveryCategories = e.countUniqueCategories(allFinal)
	if metrics.ExpandedQueries > 0 {
		metrics.CoverageDiversityScore = float64(metrics.UniqueDiscoveryCategories) / float64(metrics.ExpandedQueries)
	}
	metrics.AverageConfidence = e.averageConfidence(allFinal)

	return &expandedPlan, metrics, nil
}

// checkDiversity counts query frequencies across categories/types to ensure coverage is diverse.
func (e *Engine) checkDiversity(queries []types.QueryStrategy, originalCategoriesCount int) (bool, string) {
	if len(queries) <= 10 || originalCategoriesCount <= 1 {
		return true, ""
	}

	catCounts := make(map[string]int)
	typeCounts := make(map[string]int)

	for _, q := range queries {
		cat := strings.ToLower(strings.TrimSpace(q.PlannerCategory))
		if cat != "" {
			catCounts[cat]++
		}
		t := strings.ToLower(strings.TrimSpace(q.ExpansionType))
		if t != "" {
			typeCounts[t]++
		}
	}

	total := len(queries)
	for cat, count := range catCounts {
		ratio := float64(count) / float64(total)
		if ratio > e.maxDiversityConcentration {
			return false, fmt.Sprintf("category %q dominated with %.1f%% of queries (%d/%d)", cat, ratio*100, count, total)
		}
	}
	for t, count := range typeCounts {
		ratio := float64(count) / float64(total)
		if ratio > e.maxDiversityConcentration {
			return false, fmt.Sprintf("expansion type %q dominated with %.1f%% of queries (%d/%d)", t, ratio*100, count, total)
		}
	}
	return true, ""
}

// semanticNormalizeKey generates an internal semantic key for exact comparison without changing search strings
func semanticNormalizeKey(query string) string {
	query = strings.ToLower(query)
	
	// Normalize common full phrases to snake_case before splitting
	query = strings.ReplaceAll(query, "sales development representative", "sales_development_representative")
	query = strings.ReplaceAll(query, "artificial intelligence", "artificial_intelligence")
	query = strings.ReplaceAll(query, "machine learning", "machine_learning")
	query = strings.ReplaceAll(query, "go to market", "go_to_market")
	query = strings.ReplaceAll(query, "business to business", "business_to_business")
	query = strings.ReplaceAll(query, "account executive", "account_executive")
	query = strings.ReplaceAll(query, "vice president", "vice_president")

	var sb strings.Builder
	for _, r := range query {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == ' ' || r == '_' {
			sb.WriteRune(r)
		}
	}
	words := strings.Fields(sb.String())
	for i, w := range words {
		// Normalize abbreviations
		switch w {
		case "sdr":
			words[i] = "sales_development_representative"
		case "ai":
			words[i] = "artificial_intelligence"
		case "ml":
			words[i] = "machine_learning"
		case "gtm":
			words[i] = "go_to_market"
		case "b2b":
			words[i] = "business_to_business"
		case "ae":
			words[i] = "account_executive"
		case "vp":
			words[i] = "vice_president"
		case "hiring":
			words[i] = "hire"
		case "migrating":
			words[i] = "migrate"
		case "replacing":
			words[i] = "replace"
		case "switching":
			words[i] = "switch"
		}

		// Naive singularization (skip snake_case terms that contain underscores to avoid mangling them)
		w = words[i]
		if !strings.Contains(w, "_") {
			if strings.HasSuffix(w, "ies") {
				words[i] = strings.TrimSuffix(w, "ies") + "y"
			} else if strings.HasSuffix(w, "s") && !strings.HasSuffix(w, "ss") {
				words[i] = strings.TrimSuffix(w, "s")
			}
		}
	}
	return strings.Join(words, " ")
}

func (e *Engine) injectOriginals(originals []types.QueryStrategy, expanded []types.QueryStrategy) []types.QueryStrategy {
	for _, orig := range originals {
		found := false
		origKey := semanticNormalizeKey(orig.Query)
		for _, exp := range expanded {
			if semanticNormalizeKey(exp.Query) == origKey {
				found = true
				break
			}
		}
		if !found {
			newQ := orig
			newQ.ParentQuery = orig.Query
			newQ.ExpansionType = "original"
			newQ.PlannerCategory = orig.Category
			expanded = append(expanded, newQ)
		}
	}
	return expanded
}

func (e *Engine) deduplicateQueries(queries []types.QueryStrategy) ([]types.QueryStrategy, int) {
	seen := make(map[string]types.QueryStrategy)
	removed := 0

	for _, q := range queries {
		key := semanticNormalizeKey(q.Query)
		if key == "" {
			continue
		}

		existing, exists := seen[key]
		if !exists {
			seen[key] = q
			continue
		}

		removed++
		// Keep query with higher priority/confidence
		if priorityVal(q.Priority) > priorityVal(existing.Priority) {
			seen[key] = q
		} else if priorityVal(q.Priority) == priorityVal(existing.Priority) {
			if q.Confidence > existing.Confidence {
				seen[key] = q
			}
		}
	}

	var results []types.QueryStrategy
	for _, q := range seen {
		results = append(results, q)
	}
	return results, removed
}

func (e *Engine) filterConfidence(queries []types.QueryStrategy) []types.QueryStrategy {
	var filtered []types.QueryStrategy
	for _, q := range queries {
		// Keep all "original" planner queries regardless of confidence threshold, filter expanded ones
		if q.ExpansionType == "original" || q.Confidence >= e.minConfidenceThreshold {
			filtered = append(filtered, q)
		}
	}
	return filtered
}

func (e *Engine) sortAndLimit(queries []types.QueryStrategy, limit int) []types.QueryStrategy {
	sort.Slice(queries, func(i, j int) bool {
		pi := priorityVal(queries[i].Priority)
		pj := priorityVal(queries[j].Priority)
		if pi != pj {
			return pi > pj
		}
		if queries[i].Confidence != queries[j].Confidence {
			return queries[i].Confidence > queries[j].Confidence
		}
		isOrigI := queries[i].ExpansionType == "original"
		isOrigJ := queries[j].ExpansionType == "original"
		if isOrigI != isOrigJ {
			return isOrigI
		}
		return queries[i].Query < queries[j].Query
	})

	if len(queries) > limit {
		return queries[:limit]
	}
	return queries
}

func (e *Engine) countUniqueCategories(queries []types.QueryStrategy) int {
	cats := make(map[string]bool)
	for _, q := range queries {
		c := strings.ToLower(strings.TrimSpace(q.PlannerCategory))
		if c != "" {
			cats[c] = true
		}
	}
	return len(cats)
}

func (e *Engine) averageConfidence(queries []types.QueryStrategy) float64 {
	if len(queries) == 0 {
		return 0
	}
	sum := 0
	for _, q := range queries {
		sum += q.Confidence
	}
	return float64(sum) / float64(len(queries))
}

func priorityVal(p string) int {
	switch strings.ToLower(p) {
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	default:
		return 0
	}
}
