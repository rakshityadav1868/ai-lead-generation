package store

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
)

// SaveLeadSearchPlan persists a planner output for a campaign, upserting on
// (campaign_id, plan_key) so re-running the planner refreshes the stored plan.
func (s *Store) SaveLeadSearchPlan(ctx context.Context, campaignID string, plan *planner.LeadSearchPlan) (string, error) {
	rawBytes, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("store: marshal plan: %w", err)
	}
	raw := string(rawBytes)

	sources := make([]string, 0, len(plan.SearchSources))
	for _, src := range plan.SearchSources {
		sources = append(sources, string(src))
	}
	rolesBytes, _ := json.Marshal(plan.DecisionMakerRoles)
	roles := string(rolesBytes)
	if roles == "null" {
		roles = "[]"
	}
	signalsBytes, _ := json.Marshal(plan.BuyingSignals)
	signals := string(signalsBytes)
	if signals == "null" {
		signals = "[]"
	}
	queriesBytes, _ := json.Marshal(plan.SearchQueries)
	queries := string(queriesBytes)
	if queries == "null" {
		queries = "[]"
	}
	rulesBytes, _ := json.Marshal(plan.PrioritizationRules)
	rules := string(rulesBytes)
	if rules == "null" {
		rules = "[]"
	}
	hintsBytes, _ := json.Marshal(plan.QualificationHints)
	hints := string(hintsBytes)
	if hints == "null" {
		hints = "[]"
	}
	filtersBytes, _ := json.Marshal(plan.Filters)
	filters := string(filtersBytes)
	if filters == "null" {
		filters = "{}"
	}
	exclusionsBytes, _ := json.Marshal(map[string][]string{
		"industries":   plan.ExcludedIndustries,
		"companies":    plan.ExcludedCompanies,
		"regions":      plan.ExcludedRegions,
		"technologies": plan.ExcludedTechnologies,
		"keywords":     plan.ExcludedKeywords,
	})
	exclusions := string(exclusionsBytes)
	if exclusions == "null" {
		exclusions = "{}"
	}

	planKey := plan.PlanID
	if planKey == "" {
		planKey = newUUID()
	}

	var id string
	err = s.pool.QueryRow(ctx, `
		insert into lead_search_plans (
			campaign_id, plan_key, business_name, goal, generator, strategy,
			search_regions, search_sources, target_industries, target_company_sizes,
			decision_maker_roles, buying_signals, search_queries,
			prioritization_rules, qualification_hints, filters, exclusions,
			max_companies, max_contacts, warnings, raw
		) values (
			$1, $2, $3, $4, $5, $6,
			$7, $8, $9, $10,
			$11, $12, $13,
			$14, $15, $16, $17,
			$18, $19, $20, $21
		)
		on conflict (campaign_id, plan_key) do update set
			business_name        = excluded.business_name,
			goal                 = excluded.goal,
			generator            = excluded.generator,
			strategy             = excluded.strategy,
			search_regions       = excluded.search_regions,
			search_sources       = excluded.search_sources,
			target_industries    = excluded.target_industries,
			target_company_sizes = excluded.target_company_sizes,
			decision_maker_roles = excluded.decision_maker_roles,
			buying_signals       = excluded.buying_signals,
			search_queries       = excluded.search_queries,
			prioritization_rules = excluded.prioritization_rules,
			qualification_hints  = excluded.qualification_hints,
			filters              = excluded.filters,
			exclusions           = excluded.exclusions,
			max_companies        = excluded.max_companies,
			max_contacts         = excluded.max_contacts,
			warnings             = excluded.warnings,
			raw                  = excluded.raw
		returning id`,
		campaignID, planKey, plan.BusinessName, plan.Goal, plan.Generator, plan.Strategy,
		textArray(plan.SearchRegions), sources, textArray(plan.TargetIndustries), textArray(plan.TargetCompanySizes),
		roles, signals, queries,
		rules, hints, filters, exclusions,
		plan.MaxCompanies, plan.MaxContacts, textArray(plan.Warnings), raw,
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("store: upsert lead search plan: %w", err)
	}
	return id, nil
}
