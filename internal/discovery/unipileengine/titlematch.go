package unipileengine

import (
	"regexp"
	"strings"
)

// matchesTargetTitle reports whether a candidate's title is a genuine functional
// match for the target titles. It mirrors Omentir's guard: seniority words alone
// (Head / VP / Director / Manager / Lead) must NEVER match across functions —
// "Marketing Manager" is not "Head of Sales" — so matching requires at least one
// FUNCTION/DOMAIN token in common. Pure leadership titles (CEO / Founder / Owner
// / President / CxO) are always allowed through, because a founder owns every
// function.
// MatchesTargetTitle is matchesTargetTitle exported for the scorer, which lives
// in the parity sub-package and must apply the same rule the engine filters by.
// Both must agree, or the scorer would LLM-score people the engine already
// dropped (or vice versa).
func MatchesTargetTitle(candidateTitle string, targetTitles []string) bool {
	return matchesTargetTitle(candidateTitle, targetTitles)
}

func matchesTargetTitle(candidateTitle string, targetTitles []string) bool {
	cand := functionTokens(candidateTitle)
	if len(cand) == 0 {
		// No function words at all — allow only if it's a leadership title.
		return hasLeadership(candidateTitle)
	}
	if hasLeadership(candidateTitle) {
		return true
	}
	// Build the set of target function domains.
	want := map[string]struct{}{}
	for _, t := range targetTitles {
		for _, tok := range functionTokens(t) {
			want[domainOf(tok)] = struct{}{}
		}
	}
	if len(want) == 0 {
		// Target list carried no function words (only seniority) — fall back to
		// allowing any candidate so we don't over-filter a vague ICP.
		return true
	}
	for _, tok := range cand {
		if _, ok := want[domainOf(tok)]; ok {
			return true
		}
	}
	return false
}

var tokenSplit = regexp.MustCompile(`[^a-z0-9]+`)

// stopAndSeniority are words that carry no FUNCTION meaning: connectors plus
// seniority/level words. They are stripped before matching so seniority can
// never be the thing two titles agree on.
var stopAndSeniority = map[string]struct{}{
	"of": {}, "the": {}, "and": {}, "for": {}, "to": {}, "at": {}, "in": {}, "a": {}, "an": {},
	"head": {}, "vp": {}, "vice": {}, "svp": {}, "evp": {}, "avp": {},
	"director": {}, "dir": {}, "manager": {}, "mgr": {}, "management": {},
	"lead": {}, "leader": {}, "leadership": {}, "senior": {}, "sr": {}, "junior": {}, "jr": {},
	"chief": {}, "global": {}, "regional": {}, "group": {}, "principal": {}, "staff": {},
	"associate": {}, "assistant": {}, "deputy": {},
}

// leadershipRe matches pure leadership/ownership titles that own every function.
var leadershipRe = regexp.MustCompile(`(?i)\b(ceo|cfo|coo|cto|cmo|cro|cpo|ciso|cio|founder|co-?founder|owner|co-?owner|president|proprietor|managing partner|managing director)\b`)

func hasLeadership(title string) bool {
	return leadershipRe.MatchString(title)
}

// functionTokens lowercases, splits, and drops stop/seniority words, returning
// the function-carrying tokens of a title.
func functionTokens(title string) []string {
	title = strings.ToLower(strings.TrimSpace(title))
	if title == "" {
		return nil
	}
	var out []string
	for _, tok := range tokenSplit.Split(title, -1) {
		if tok == "" {
			continue
		}
		if _, skip := stopAndSeniority[tok]; skip {
			continue
		}
		out = append(out, tok)
	}
	return out
}

// synonymDomain groups tokens that mean the same function so "revenue",
// "sales", and "gtm" all resolve to one domain and cross-match.
var synonymDomain = func() map[string]string {
	groups := map[string][]string{
		"sales":       {"sales", "selling", "revenue", "gtm", "account", "accounts", "quota", "ae", "sdr", "bdr", "business", "development", "bizdev"},
		"marketing":   {"marketing", "growth", "demand", "gen", "generation", "brand", "content", "seo", "sem", "acquisition", "lifecycle", "crm", "campaigns"},
		"engineering": {"engineering", "engineer", "software", "developer", "development", "dev", "programmer", "coding", "backend", "frontend", "fullstack", "platform", "infrastructure", "devops", "sre", "technical", "architect"},
		"product":     {"product", "pm", "roadmap"},
		"data":        {"data", "analytics", "analyst", "science", "scientist", "ml", "ai", "machine", "learning", "bi", "insights"},
		"finance":     {"finance", "financial", "accounting", "accountant", "controller", "treasury", "fp&a", "fpa", "bookkeeping"},
		"operations":  {"operations", "ops", "operational", "revops", "salesops", "marketingops"},
		"people":      {"people", "hr", "talent", "recruiting", "recruiter", "recruitment", "human", "resources", "staffing"},
		"customer":    {"customer", "success", "cs", "support", "experience", "cx", "account-management", "retention"},
		"design":      {"design", "designer", "ux", "ui", "creative", "product-design"},
		"security":    {"security", "infosec", "cyber", "cybersecurity", "risk", "compliance", "grc"},
		"it":          {"it", "helpdesk", "systems", "sysadmin", "network", "networking"},
		"legal":       {"legal", "counsel", "attorney", "lawyer", "paralegal"},
		"procurement": {"procurement", "purchasing", "sourcing", "supply", "vendor"},
	}
	m := map[string]string{}
	for domain, toks := range groups {
		for _, t := range toks {
			m[t] = domain
		}
	}
	return m
}()

// domainOf maps a token to its function domain, or the token itself when it is
// not a known synonym (so unrecognized-but-identical tokens still match).
func domainOf(tok string) string {
	if d, ok := synonymDomain[tok]; ok {
		return d
	}
	return tok
}
