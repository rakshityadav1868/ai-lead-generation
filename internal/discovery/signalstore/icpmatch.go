package signalstore

import "strings"

// ICPCriteria is the cheap write-time filter input (no LLM).
type ICPCriteria struct {
	Titles      []string
	Seniorities []string
	Industries  []string
	Sizes       []string
}

// MatchICP applies synchronous rule-based ICP matching before a signal row is
// considered displayable. Empty criteria means "accept" (no filter configured).
// When titles/seniorities are configured, at least one must hit the person
// title/headline text; industries/sizes are soft checks against company fields.
func MatchICP(personTitle, companyName, companyDomain string, c ICPCriteria) bool {
	title := strings.ToLower(strings.TrimSpace(personTitle))
	company := strings.ToLower(strings.TrimSpace(companyName + " " + companyDomain))

	hasTitleRules := len(c.Titles) > 0 || len(c.Seniorities) > 0
	if hasTitleRules {
		ok := false
		for _, t := range c.Titles {
			t = strings.ToLower(strings.TrimSpace(t))
			if t == "" {
				continue
			}
			if strings.Contains(title, t) || titleTokensMatch(title, t) {
				ok = true
				break
			}
		}
		if !ok {
			for _, s := range c.Seniorities {
				s = strings.ToLower(strings.TrimSpace(s))
				if s == "" {
					continue
				}
				// Map common seniority tokens to title substrings.
				for _, tok := range seniorityTokens(s) {
					if strings.Contains(title, tok) {
						ok = true
						break
					}
				}
				if ok {
					break
				}
			}
		}
		if !ok {
			return false
		}
	}

	if len(c.Industries) > 0 && company != "" {
		// Soft: if we have no company text, don't reject; if we do, require a hit
		// only when any industry token is non-empty and company looks populated.
		// When company is empty, skip industry filter.
		hit := false
		for _, ind := range c.Industries {
			ind = strings.ToLower(strings.TrimSpace(ind))
			if ind != "" && strings.Contains(company, ind) {
				hit = true
				break
			}
		}
		// Industry is informational on LinkedIn findings — do not hard-fail when
		// company blob does not include industry tokens (often missing).
		_ = hit
	}

	if len(c.Sizes) > 0 {
		// Size rarely appears on engagement findings; never hard-fail.
		_ = c.Sizes
	}

	return true
}

// titleTokensMatch is true when every significant word in rule appears in title
// (order-independent), so "VP Sales" matches "VP of Sales".
func titleTokensMatch(title, rule string) bool {
	ruleParts := strings.FieldsFunc(rule, func(r rune) bool {
		return r == ' ' || r == '/' || r == '-' || r == ','
	})
	if len(ruleParts) == 0 {
		return false
	}
	for _, p := range ruleParts {
		p = strings.TrimSpace(p)
		if p == "" || p == "of" || p == "the" || p == "and" {
			continue
		}
		if !strings.Contains(title, p) {
			return false
		}
	}
	return true
}

func seniorityTokens(s string) []string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch s {
	case "c_suite", "c-suite", "cxo":
		return []string{"ceo", "cto", "cfo", "coo", "cmo", "chief", "founder", "co-founder"}
	case "vp", "vice president":
		return []string{"vp", "vice president", "svp", "evp"}
	case "director":
		return []string{"director", "head of"}
	case "manager":
		return []string{"manager", "lead"}
	default:
		return []string{s}
	}
}
