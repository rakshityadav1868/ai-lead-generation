package signalstore

import (
	"regexp"
	"strings"
	"unicode"
)

// UI / LinkedIn chrome that the Voyager JSON walker often mistakes for people.
var junkNameExact = map[string]struct{}{
	"available positions": {},
	"open positions":      {},
	"open roles":          {},
	"job openings":        {},
	"expansion rate":      {},
	"growth rate":         {},
	"see all":             {},
	"show more":           {},
	"view all":            {},
	"followers":           {},
	"connections":         {},
	"employees":           {},
	"about":               {},
	"overview":            {},
	"home":                {},
	"posts":               {},
	"jobs":                {},
	"people":              {},
	"life":                {},
	"insights":            {},
	"products":            {},
	"partnerships":        {}, // alone as a "name"
	"metadata":            {},
	"start-up":            {},
	"startup":             {},
	"unknown":             {},
	"linkedin member":     {},
	"member":              {},
}

var junkNameContains = []string{
	"available position",
	"open position",
	"expansion rate",
	"growth rate",
	"job opening",
	"see all",
	"show more",
	"view profile",
	"table of contents",
	"directory",
	"followers",
	"employees on linkedin",
	"people also",
	"similar pages",
	"affiliated pages",
	"page ·",
	"company ·",
}

var nonPersonTitleAsName = []string{
	"technical lead", // when used alone as name without real person
	"partnerships",
	"engineering",
	"sales",
	"marketing",
	"product",
}

// humanNameRe: 2-4 tokens, letters/hyphen/apostrophe only (allows "Mary-Jane O'Brien").
var humanNameRe = regexp.MustCompile(`^[\p{L}][\p{L}'.-]{0,40}(?:\s+[\p{L}][\p{L}'.-]{0,40}){1,3}$`)

// IsPlausiblePersonName rejects LinkedIn UI labels and non-human strings that
// the JSON walker sometimes treats as "name".
func IsPlausiblePersonName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	// Strip zero-width / fancy spaces
	name = strings.Map(func(r rune) rune {
		if r == '\u200b' || r == '\u200c' || r == '\u200d' || r == '\ufeff' {
			return -1
		}
		return r
	}, name)

	low := strings.ToLower(name)
	if _, ok := junkNameExact[low]; ok {
		return false
	}
	for _, j := range junkNameContains {
		if strings.Contains(low, j) {
			return false
		}
	}
	// Pure numbers / rates
	if strings.ContainsAny(name, "%$€#@|/\\{}[]<>") {
		return false
	}
	// Too short / too long
	if len(name) < 3 || len(name) > 80 {
		return false
	}
	// Single-token "names" that are roles/labels
	parts := strings.Fields(name)
	if len(parts) < 2 {
		// Allow single rare mononyms only if looks like a real given name (letters only, not a role word)
		if len(parts) == 1 {
			p := strings.ToLower(parts[0])
			for _, role := range nonPersonTitleAsName {
				if p == role {
					return false
				}
			}
			// Single word: require capitalized letter-name, not Title Case multi-word UI
			if !isCapitalizedWord(parts[0]) || len(parts[0]) < 3 {
				return false
			}
			// Still reject common non-names
			if p == "available" || p == "positions" || p == "expansion" || p == "rate" {
				return false
			}
			// Prefer rejecting single-token unless very name-like - most real LinkedIn
			// people have first+last. Drop single-token to cut false positives.
			return false
		}
		return false
	}
	if len(parts) > 5 {
		return false
	}
	if !humanNameRe.MatchString(name) {
		return false
	}
	// Each part should start with a letter
	for _, p := range parts {
		r := []rune(p)
		if len(r) == 0 || !unicode.IsLetter(r[0]) {
			return false
		}
	}
	// "Available Positions" style: both words title-case common nouns
	if looksLikeUILabel(parts) {
		return false
	}
	return true
}

// IsPlausiblePersonProfile requires a real /in/ vanity, not company URL as person.
func IsPlausiblePersonProfile(linkedinURL, publicID string) bool {
	u := strings.ToLower(strings.TrimSpace(linkedinURL))
	pub := strings.TrimSpace(publicID)
	if pub == "" && strings.Contains(u, "/in/") {
		if i := strings.Index(u, "/in/"); i >= 0 {
			pub = u[i+4:]
			if j := strings.IndexAny(pub, "/?#"); j >= 0 {
				pub = pub[:j]
			}
		}
	}
	pub = strings.Trim(pub, "/")
	if pub == "" {
		return false
	}
	// Company pages mistaken as people
	if strings.Contains(u, "/company/") || strings.Contains(u, "/school/") {
		return false
	}
	if !strings.Contains(u, "/in/") && pub == "" {
		return false
	}
	// Junk vanities
	low := strings.ToLower(pub)
	for _, j := range []string{"available", "positions", "expansion", "unknown", "company", "jobs", "feed"} {
		if low == j || strings.HasPrefix(low, j+"-") {
			return false
		}
	}
	// Vanity should have at least one letter
	hasLetter := false
	for _, r := range pub {
		if unicode.IsLetter(r) {
			hasLetter = true
			break
		}
	}
	return hasLetter && len(pub) >= 2
}

// BlockedLeadVanities are known peer-company employees that must never promote
// (title often omits employer brand). Keys are lowercase /in/ slug fragments.
var BlockedLeadVanities = map[string]string{
	"gtmabhisingh": "Factors.ai (peer product - not a buyer)",
}

// IsBlockedPeerLeadURL is true for hard-blocked competitor/peer employees.
func IsBlockedPeerLeadURL(linkedinURL string) (bool, string) {
	u := strings.ToLower(strings.TrimSpace(linkedinURL))
	if i := strings.Index(u, "/in/"); i >= 0 {
		slug := u[i+4:]
		if j := strings.IndexAny(slug, "/?#"); j >= 0 {
			slug = slug[:j]
		}
		slug = strings.Trim(slug, "/")
		if reason, ok := BlockedLeadVanities[slug]; ok {
			return true, reason
		}
	}
	return false, ""
}

// IsPlausibleWarmLead combines name + profile checks.
func IsPlausibleWarmLead(name, title, linkedinURL, publicID string) bool {
	if !IsPlausiblePersonName(name) {
		return false
	}
	if blocked, _ := IsBlockedPeerLeadURL(linkedinURL); blocked {
		return false
	}
	if !IsPlausiblePersonProfile(linkedinURL, publicID) {
		return false
	}
	// Name should not equal a job-title-only string without personhood
	if strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(title)) {
		// "Technical Lead" as both name and title → reject
		if !strings.Contains(name, " ") || looksLikeJobTitleOnly(name) {
			return false
		}
	}
	if looksLikeJobTitleOnly(name) {
		return false
	}
	return true
}

func isCapitalizedWord(s string) bool {
	r := []rune(s)
	if len(r) == 0 {
		return false
	}
	return unicode.IsUpper(r[0]) || unicode.IsLetter(r[0])
}

func looksLikeUILabel(parts []string) bool {
	// Two Title Case common-noun words: "Available Positions", "Expansion Rate"
	if len(parts) != 2 {
		return false
	}
	uiWords := map[string]struct{}{
		"available": {}, "positions": {}, "position": {}, "open": {}, "roles": {},
		"expansion": {}, "rate": {}, "growth": {}, "see": {}, "all": {}, "more": {},
		"view": {}, "show": {}, "jobs": {}, "people": {}, "about": {}, "home": {},
		"posts": {}, "insights": {}, "products": {}, "life": {}, "followers": {},
		"employees": {}, "connections": {}, "members": {}, "partnerships": {},
		"technical": {}, "lead": {}, // alone as pair "Technical Lead" is a title not a person
	}
	a, b := strings.ToLower(parts[0]), strings.ToLower(parts[1])
	_, okA := uiWords[a]
	_, okB := uiWords[b]
	return okA && okB
}

func looksLikeJobTitleOnly(name string) bool {
	low := strings.ToLower(strings.TrimSpace(name))
	titles := []string{
		"technical lead", "engineering manager", "product manager", "account executive",
		"sales manager", "ceo", "cto", "cfo", "coo", "founder", "co-founder",
		"partnerships", "available positions", "expansion rate",
	}
	for _, t := range titles {
		if low == t {
			return true
		}
	}
	return false
}
