package planner

import (
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
)

// finalize normalizes the assembled plan into a deterministic, executable
// form: it sanitizes queries (valid source/priority, dedupe, drop excluded
// terms), enforces the per-source and total query caps, clamps rule/hint
// weights, dedupes rules/hints, and applies budget defaults.
func (p *Planner) finalize(plan *LeadSearchPlan, cfg *campaign.CampaignConfig) {
	allowed := sourceAllowSet(plan.SearchSources)
	plan.SearchQueries = sanitizeQueries(plan.SearchQueries, allowed, plan.ExcludedKeywords, p.cfg.MaxQueriesPerSource, p.cfg.MaxQueries)

	// If sanitizing emptied the queries (e.g. LLM returned only invalid ones),
	// backfill deterministically so the plan stays executable.
	if len(plan.SearchQueries) == 0 {
		plan.SearchQueries = sanitizeQueries(fallbackQueries(plan, cfg), allowed, plan.ExcludedKeywords, p.cfg.MaxQueriesPerSource, p.cfg.MaxQueries)
		if plan.Generator == "llm" {
			plan.Warnings = append(plan.Warnings, "LLM produced no usable queries; backfilled deterministically")
		}
	}

	plan.PrioritizationRules = normalizeRules(plan.PrioritizationRules)
	plan.QualificationHints = normalizeHints(plan.QualificationHints)

	if plan.Strategy == "" {
		plan.Strategy = baseStrategy(plan)
	}
	if plan.MaxCompanies <= 0 {
		plan.MaxCompanies = p.cfg.MaxCompanies
	}
	if plan.MaxContacts <= 0 {
		plan.MaxContacts = p.cfg.MaxContacts
	}
}

// validatePlan asserts the plan is executable by the Discovery engine.
func validatePlan(plan *LeadSearchPlan) error {
	if plan.BusinessName == "" {
		return fmt.Errorf("plan has no business name")
	}
	if len(plan.SearchSources) == 0 {
		return fmt.Errorf("plan has no search sources")
	}
	if len(plan.SearchQueries) == 0 {
		return fmt.Errorf("plan has no search queries")
	}
	if plan.MaxCompanies <= 0 || plan.MaxContacts <= 0 {
		return fmt.Errorf("plan has non-positive budgets")
	}
	return nil
}

// sanitizeQueries validates source and priority, drops empties, queries that
// contain an excluded keyword, and case-insensitive duplicates, then enforces
// the per-source and total caps while preserving input order.
func sanitizeQueries(in []SearchQuery, allowed map[SearchSource]bool, excludedKeywords []string, perSourceCap, totalCap int) []SearchQuery {
	seen := make(map[string]bool)
	perSource := make(map[SearchSource]int)
	excluded := lowerSet(excludedKeywords)

	var out []SearchQuery
	for _, q := range in {
		q.Query = cleanQueryText(q.Query)
		if q.Query == "" || len(q.Query) > 120 {
			continue
		}
		if !allowed[q.Source] {
			// Default an invalid/missing source to the primary company source
			// if that is allowed; otherwise skip.
			if allowed[SourceLinkedInCompany] {
				q.Source = SourceLinkedInCompany
			} else {
				continue
			}
		}
		q.Priority = normalizePriority(q.Priority)
		if containsExcluded(q.Query, excluded) {
			continue
		}

		key := strings.ToLower(string(q.Source) + "|" + q.Query)
		if seen[key] {
			continue
		}
		if perSource[q.Source] >= perSourceCap {
			continue
		}
		if len(out) >= totalCap {
			break
		}
		seen[key] = true
		perSource[q.Source]++
		out = append(out, q)
	}
	return out
}

func normalizeRules(in []PrioritizationRule) []PrioritizationRule {
	seen := make(map[string]bool)
	var out []PrioritizationRule
	for _, r := range in {
		r.Name = strings.TrimSpace(r.Name)
		if r.Name == "" {
			continue
		}
		key := strings.ToLower(r.Name)
		if seen[key] {
			continue
		}
		seen[key] = true
		r.Weight = clamp(r.Weight, 0, 100)
		out = append(out, r)
	}
	return out
}

func normalizeHints(in []QualificationHint) []QualificationHint {
	seen := make(map[string]bool)
	var out []QualificationHint
	for _, h := range in {
		h.Attribute = strings.TrimSpace(h.Attribute)
		if h.Attribute == "" {
			continue
		}
		h.Direction = normalizeDirection(h.Direction)
		key := strings.ToLower(h.Attribute) + "|" + string(h.Direction)
		if seen[key] {
			continue
		}
		seen[key] = true
		h.Weight = clamp(h.Weight, 0, 100)
		out = append(out, h)
	}
	return out
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func sourceAllowSet(sources []SearchSource) map[SearchSource]bool {
	m := make(map[SearchSource]bool, len(sources))
	for _, s := range sources {
		m[s] = true
	}
	return m
}

func normalizePriority(p Priority) Priority {
	switch Priority(strings.ToLower(string(p))) {
	case PriorityHigh:
		return PriorityHigh
	case PriorityLow:
		return PriorityLow
	default:
		return PriorityMedium
	}
}

func normalizeDirection(d HintDirection) HintDirection {
	if HintDirection(strings.ToLower(string(d))) == HintNegative {
		return HintNegative
	}
	return HintPositive
}

func lowerSet(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" {
			m[s] = true
		}
	}
	return m
}

// containsExcluded reports whether the query contains any excluded keyword as a
// whole-word (space-delimited) token, so "consulting" excludes it but
// "consult" as a substring of another word does not falsely match.
func containsExcluded(query string, excluded map[string]bool) bool {
	if len(excluded) == 0 {
		return false
	}
	for _, tok := range strings.Fields(strings.ToLower(query)) {
		tok = strings.Trim(tok, ".,;:!?\"'()")
		if excluded[tok] {
			return true
		}
	}
	return false
}

// cleanQueryText removes search-engine specific syntax and operators from the query,
// leaving only a clean natural-language search query.
func cleanQueryText(s string) string {
	words := strings.Fields(s)
	var filtered []string
	for _, w := range words {
		lowerW := strings.ToLower(w)
		// Skip site:, URLs, and domain names/linkedin domains
		if strings.HasPrefix(lowerW, "site:") || strings.Contains(lowerW, "linkedin.com") || strings.Contains(lowerW, "http://") || strings.Contains(lowerW, "https://") {
			continue
		}
		// Skip boolean operators (AND, OR, NOT)
		if lowerW == "and" || lowerW == "or" || lowerW == "not" {
			continue
		}
		// Strip quotes, parentheses, and other search-engine operators
		w = strings.ReplaceAll(w, "\"", "")
		w = strings.ReplaceAll(w, "(", "")
		w = strings.ReplaceAll(w, ")", "")
		w = strings.TrimSpace(w)
		if w != "" {
			filtered = append(filtered, w)
		}
	}
	return strings.Join(filtered, " ")
}
