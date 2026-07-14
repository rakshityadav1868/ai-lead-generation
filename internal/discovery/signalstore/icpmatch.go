package signalstore

import "strings"

// ICPCriteria is the cheap write-time filter input (no LLM).
type ICPCriteria struct {
	Titles      []string
	Seniorities []string
	Industries  []string
	Sizes       []string
}

// DefaultSalesBuyerTitles is a practical ICP for B2B sales / outbound tools.
// Broader than CRO-only so real GTM buyers match, but still not "anyone".
func DefaultSalesBuyerTitles() []string {
	return []string{
		// Classic economic / champion buyers
		"VP Sales", "VP of Sales", "Vice President of Sales",
		"Head of Sales", "Sales Director", "Director of Sales",
		"CRO", "Chief Revenue Officer", "Chief Commercial Officer",
		"VP Revenue", "Head of Revenue", "Head of Revenue Operations",
		"Revenue Operations Manager", "Sales Operations Manager", "RevOps",
		"Director of Revenue Operations", "Head of Growth", "VP Growth",
		"Director of Business Development", "Head of Business Development",
		// Mid-market GTM buyers who buy sales tools
		"Head of GTM", "VP GTM", "GTM Lead", "Director of GTM", "GTM",
		"Sales Manager", "Director of Demand Generation", "Demand Generation",
		"Head of Demand Generation", "Business Development",
		"Director of Sales Development", "Head of Sales Development",
		"SDR Manager", "BDR Manager",
	}
}

// IsLikelyNonBuyerTitle rejects sellers-of-services / pure content roles that
// engage on competitor posts but do not buy sales software.
func IsLikelyNonBuyerTitle(personTitle string) bool {
	low := strings.ToLower(strings.TrimSpace(personTitle))
	if low == "" {
		return true
	}
	noise := []string{
		"content marketer", "content creator", "personal branding",
		"sales consultant", "sales coach", "ceo coach", "gtm design agency",
		"leadgen agencies", "lead gen agencies", "apollo girl",
		"mental fitness", "meditation teacher", "overthinker",
		"freelance", "ghostwriter", "copywriter",
	}
	for _, n := range noise {
		if strings.Contains(low, n) {
			return true
		}
	}
	return false
}

// MatchICP applies synchronous rule-based ICP matching before a signal row is
// considered displayable. Empty criteria means "accept" (no filter configured).
// When titles/seniorities are configured, at least one must hit the person
// title/headline text; industries/sizes are soft checks against company fields.
//
// Empty person title never matches when title rules exist (prevents "everyone is ICP").
func MatchICP(personTitle, companyName, companyDomain string, c ICPCriteria) bool {
	title := strings.ToLower(strings.TrimSpace(personTitle))
	company := strings.ToLower(strings.TrimSpace(companyName + " " + companyDomain))

	hasTitleRules := len(c.Titles) > 0 || len(c.Seniorities) > 0
	if hasTitleRules {
		if title == "" {
			return false
		}
		if IsLikelyNonBuyerTitle(personTitle) {
			return false
		}
		// Expand common LinkedIn phrasing (VP ↔ Vice President) before matching.
		titleNorm := normalizeTitle(title)
		ok := false
		for _, t := range c.Titles {
			t = strings.ToLower(strings.TrimSpace(t))
			if t == "" {
				continue
			}
			tNorm := normalizeTitle(t)
			if titleContainsRule(title, t) || titleContainsRule(titleNorm, tNorm) ||
				titleTokensMatch(title, t) || titleTokensMatch(titleNorm, tNorm) {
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

// titleContainsRule is like Contains but requires short rules (len≤4) to hit as
// whole words so "CRO" does not match inside "across".
func titleContainsRule(title, rule string) bool {
	title = strings.ToLower(strings.TrimSpace(title))
	rule = strings.ToLower(strings.TrimSpace(rule))
	if rule == "" {
		return false
	}
	if len(rule) > 4 {
		return strings.Contains(title, rule)
	}
	// Word-boundary-ish: start/end or non-letter neighbors.
	for i := 0; i+len(rule) <= len(title); i++ {
		if title[i:i+len(rule)] != rule {
			continue
		}
		leftOK := i == 0 || !isWordChar(rune(title[i-1]))
		rightOK := i+len(rule) == len(title) || !isWordChar(rune(title[i+len(rule)]))
		if leftOK && rightOK {
			return true
		}
	}
	return false
}

func isWordChar(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
}

// normalizeTitle expands common abbreviations so ICP rules match LinkedIn phrasing.
func normalizeTitle(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	repl := []struct{ old, new string }{
		{"vice president", "vp"},
		{"vice-president", "vp"},
		{"svp", "vp"},
		{"evp", "vp"},
		{"avp", "vp"},
		{"associate vp", "vp"},
		{"assistant vp", "vp"},
		{"chief revenue officer", "cro"},
		{"chief commercial officer", "cco"},
		{"head of sales", "head sales"},
		{"director of sales", "sales director"},
		{"& mktg", " marketing"},
		{"& marketing", " marketing"},
	}
	for _, r := range repl {
		s = strings.ReplaceAll(s, r.old, r.new)
	}
	return s
}

// titleTokensMatch is true when every significant word in rule appears in title
// (order-independent), so "VP Sales" matches "VP of Sales".
// Requires at least two significant tokens (or one token len>=3) so single junk
// words cannot match everything.
func titleTokensMatch(title, rule string) bool {
	ruleParts := strings.FieldsFunc(rule, func(r rune) bool {
		return r == ' ' || r == '/' || r == '-' || r == ','
	})
	if len(ruleParts) == 0 {
		return false
	}
	checked := 0
	for _, p := range ruleParts {
		p = strings.TrimSpace(p)
		if p == "" || p == "of" || p == "the" || p == "and" {
			continue
		}
		checked++
		// Multi-token: allow substring for longer tokens; short tokens need boundaries.
		if len(p) <= 4 {
			if !titleContainsRule(title, p) {
				return false
			}
		} else if !strings.Contains(title, p) {
			return false
		}
	}
	if checked == 0 {
		return false
	}
	// One-token rules ("CRO", "CEO"): require word-boundary match (not "across").
	if checked == 1 {
		for _, p := range ruleParts {
			p = strings.TrimSpace(p)
			if p == "" || p == "of" || p == "the" || p == "and" {
				continue
			}
			return len(p) >= 3 && titleContainsRule(title, p)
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
