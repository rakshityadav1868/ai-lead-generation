package leads

// Matching helpers shared by the lead identity, person, and company-fit gate
// code in this package. They came from the Clay integration, where they
// originally lived, but none of them touch Clay: they are plain string matching
// over titles, regions, industries, and LinkedIn URLs.

import (
	"strings"
	"time"
)

func isVagueRegionName(low string) bool {
	switch low {
	case "global", "worldwide", "anywhere", "all", "world", "international":
		return true
	default:
		return false
	}
}

func isWithinDays(dateStr string, days int) bool {
	dateStr = strings.TrimSpace(dateStr)
	if dateStr == "" || days <= 0 {
		return true
	}
	// Accept YYYY-MM-DD or RFC3339 prefix.
	if len(dateStr) >= 10 {
		dateStr = dateStr[:10]
	}
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return true
	}
	return time.Since(t) <= time.Duration(days)*24*time.Hour
}

// linkedInPublicID extracts "jane-doe" from https://www.linkedin.com/in/jane-doe/...
func linkedInPublicID(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	u = strings.TrimSuffix(u, "/")
	low := strings.ToLower(u)
	// Normalize
	if i := strings.Index(low, "linkedin.com/in/"); i >= 0 {
		rest := u[i+len("linkedin.com/in/"):]
		// strip query/fragment
		if j := strings.IndexAny(rest, "?#"); j >= 0 {
			rest = rest[:j]
		}
		rest = strings.Trim(rest, "/")
		// first path segment only
		if j := strings.Index(rest, "/"); j >= 0 {
			rest = rest[:j]
		}
		// URL-decode minimal cases
		rest = strings.TrimSpace(rest)
		if rest == "" || strings.Contains(rest, " ") {
			return ""
		}
		return rest
	}
	return ""
}

// mapIndustryLabels converts free-form ICP industries into canonical sector
// used for company_industries_include (search recall).
//
// IMPORTANT: bare sector labels like "Financial Services" / "Professional Services"
// must NOT be sent to Clay as-is. Clay's "Financial Services" enum returns pure
// operators (loan servicers like Concord) AND fintech vendors. Scout is a B2B
// software buyer finder — search should pull software/tech cos; the company-fit
// gate then applies sector framing. Only explicit fintech/healthtech-style labels
// map into vertical Clay enums.
//
// Unknown labels are dropped (better than 400). Defaults to Software Development
// when the ICP clearly targets tech/SaaS but no enum matched.
func mapIndustryLabels(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	// Keyword → Clay allowed industry enum (from Public API fields catalog).
	keywordMap := []struct {
		keys []string
		clay string
	}{
		{[]string{"software development", "software"}, "Software Development"},
		{[]string{"saas", "b2b saas"}, "Software Development"},
		{[]string{"developer tools", "devtools", "dev tools"}, "Software Development"},
		{[]string{"ai infrastructure", "mlops", "machine learning", "artificial intelligence", "ai "}, "Technology, Information and Internet"},
		{[]string{"technology", "tech", "internet"}, "Technology, Information and Internet"},
		{[]string{"information technology", "it services", "it consulting"}, "Information Technology and Services"},
		{[]string{"data infrastructure", "data analytics", "analytics"}, "Data Infrastructure and Analytics"},
		{[]string{"computer and network security", "cybersecurity", "security software"}, "Computer and Network Security"},
		// Fintech product cos only — NOT bare "financial services" / "finance"
		// (those flood loan servicers / credit admins into Scout).
		{[]string{"fintech", "insurtech", "wealthtech", "regtech"}, "Financial Services"},
		{[]string{"marketing", "martech", "advertising"}, "Advertising Services"},
		{[]string{"enterprise software"}, "Software Development"},
		{[]string{"media"}, "Technology, Information and Media"},
		{[]string{"marketplace"}, "Internet Marketplace Platforms"},
		{[]string{"computer hardware"}, "Computer Hardware"},
		{[]string{"biotech", "biotechnology"}, "Biotechnology"},
		// Healthtech software — not hospital operators.
		{[]string{"healthtech", "health tech", "digital health"}, "Technology, Information and Internet"},
		{[]string{"edtech", "ed tech"}, "Technology, Information and Internet"},
		{[]string{"ecommerce", "e-commerce"}, "Internet Marketplace Platforms"},
	}

	// Exact Clay enums we commonly use (subset; full catalog is 457 values).
	knownExact := map[string]string{}
	for _, e := range []string{
		"Software Development",
		"Technology, Information and Internet",
		"Technology, Information and Media",
		"Information Technology and Services",
		"IT Services and IT Consulting",
		"IT System Custom Software Development",
		"Data Infrastructure and Analytics",
		"Data Security Software Products",
		"Computer and Network Security",
		"Internet Marketplace Platforms",
		"Computer Hardware",
		"Financial Services",
		"Advertising Services",
		"Biotechnology",
		"Hospitals and Health Care",
		"Education",
		"Retail",
	} {
		knownExact[strings.ToLower(e)] = e
	}

	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}

	// Pure operator Clay enums: never use as search filters unless the ICP
	// label was an explicit *tech* vertical (handled via keywordMap above).
	// Bare ICP "Financial Services" must not expand to Clay Financial Services.
	operatorOnlyClay := map[string]bool{
		"financial services":        true,
		"hospitals and health care": true,
		"education":                 true,
		"retail":                    true,
		"professional services":     true,
	}
	// ICP free-text that is sector framing only (not a Clay search industry).
	skipSearchLabels := map[string]bool{
		"financial services": true, "finance": true, "banking": true,
		"professional services": true, "healthcare": true, "health care": true,
		"hospital": true, "hospitals": true, "education": true, "retail": true,
		"manufacturing": true, "real estate": true, "insurance": true,
	}

	techHint := false
	for _, raw := range in {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		low := strings.ToLower(s)
		// Sector-framing labels stay on the ICP for the qualify gate, but are
		// not sent to Clay people search (Concord-class false positives).
		if skipSearchLabels[low] {
			techHint = true // still prefer software/tech default below
			continue
		}
		if exact, ok := knownExact[low]; ok {
			if operatorOnlyClay[strings.ToLower(exact)] {
				techHint = true
				continue
			}
			add(exact)
			if strings.Contains(exact, "Software") || strings.Contains(exact, "Technology") || strings.Contains(exact, "IT ") {
				techHint = true
			}
			continue
		}
		matched := false
		for _, m := range keywordMap {
			for _, k := range m.keys {
				if low == k || strings.Contains(low, k) || strings.Contains(k, low) {
					add(m.clay)
					matched = true
					if strings.Contains(m.clay, "Software") || strings.Contains(m.clay, "Technology") || strings.Contains(m.clay, "IT ") {
						techHint = true
					}
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			// Heuristic: SaaS-ish free text without exact enum.
			if strings.Contains(low, "saas") || strings.Contains(low, "software") ||
				strings.Contains(low, "developer") || strings.Contains(low, "ai") ||
				strings.Contains(low, "mlops") || strings.Contains(low, "cloud") {
				techHint = true
			}
		}
	}
	if len(out) == 0 && techHint {
		add("Software Development")
		add("Technology, Information and Internet")
		add("Technology, Information and Internet")
	}
	// Cap to a few industries - keeps search focused + credits lower.
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

func normalizeCountryName(r string) string {
	switch strings.ToLower(strings.TrimSpace(r)) {
	case "us", "usa":
		return "United States"
	case "uk", "gb":
		return "United Kingdom"
	default:
		return strings.TrimSpace(r)
	}
}

// titleMatchesICP requires the person title to relate to at least one ICP title.
// Specialized buyer ICPs (finance/billing/privacy…) reject bare Founder/CEO so
// discovery does not reuse a celebrity job-change pool across campaigns.
func titleMatchesICP(personTitle string, icpTitles []string) bool {
	pt := strings.ToLower(strings.TrimSpace(personTitle))
	if pt == "" {
		return false
	}
	// False CTO: Chief Talent Officer
	if strings.Contains(pt, "talent") && !icpHasKeyword(icpTitles, "talent") {
		return false
	}

	functional := functionalICPTitles(icpTitles)
	// Pure Founder/CEO only fails when ICP has specialized functional roles.
	// Sales ICPs that list "Founder" as a buyer still allow Founder matches.
	if isGenericExecutiveTitle(pt) && isSpecializedBuyerICP(functional) {
		return false
	}

	matchSet := icpTitles
	if isSpecializedBuyerICP(functional) {
		// Match against functional titles first; still allow explicit generic
		// only when person is not bare-exec (already rejected above).
		matchSet = functional
	}

	// Monetization ↔ revenue/billing synonym (Alguna-style ICPs).
	if strings.Contains(pt, "monetization") &&
		(icpHasKeyword(icpTitles, "revenue") || icpHasKeyword(icpTitles, "billing") ||
			icpHasKeyword(icpTitles, "monetization") || icpHasKeyword(icpTitles, "finance")) {
		return true
	}

	salesICP := isSalesHeavyICP(icpTitles)
	if salesICP {
		// Must look sales-ish
		salesHints := []string{"sales", "revenue", "sdr", "account executive", "business development",
			"growth", "cro", "commercial", "gtm", "go-to-market", "partnerships"}
		ok := false
		for _, h := range salesHints {
			if strings.Contains(pt, h) {
				ok = true
				break
			}
		}
		// Hard reject pure eng/CTO for sales ICP
		if strings.Contains(pt, "engineer") || strings.Contains(pt, "engineering") ||
			(strings.Contains(pt, "cto") && !strings.Contains(pt, "sales")) ||
			strings.Contains(pt, "software") {
			// allow if also sales e.g. "Sales Engineer"
			if !strings.Contains(pt, "sales") {
				return false
			}
		}
		if !ok {
			// still allow exact ICP title phrase match
			for _, t := range matchSet {
				tl := strings.ToLower(strings.TrimSpace(t))
				if tl != "" && (strings.Contains(pt, tl) || strings.Contains(tl, pt)) {
					return true
				}
			}
			return false
		}
	}

	for _, t := range matchSet {
		tl := strings.ToLower(strings.TrimSpace(t))
		if tl == "" {
			continue
		}
		if strings.Contains(pt, tl) || strings.Contains(tl, pt) {
			return true
		}
		// Common abbreviations
		if titleAbbrevMatch(pt, tl) {
			return true
		}
		// Token overlap: significant words — but not single generic "head"/"vp" alone.
		if titleTokenOverlap(pt, tl) {
			return true
		}
	}
	return false
}

// functionalICPTitles are non-generic buyer roles (CFO, Head of Billing, DPO…).
func functionalICPTitles(titles []string) []string {
	var out []string
	for _, t := range titles {
		low := strings.ToLower(strings.TrimSpace(t))
		if low == "" || isGenericExecutiveTitle(low) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func icpHasKeyword(titles []string, kw string) bool {
	kw = strings.ToLower(kw)
	for _, t := range titles {
		if strings.Contains(strings.ToLower(t), kw) {
			return true
		}
	}
	return false
}

func isGenericExecutiveTitle(low string) bool {
	low = strings.TrimSpace(low)
	if low == "" {
		return false
	}
	// Exact-ish generic exec labels (not "CEO of Sales" etc.).
	generics := []string{
		"ceo", "founder", "co-founder", "cofounder", "owner", "president",
		"founder & ceo", "founder and ceo", "co-founder & ceo", "co-founder and ceo",
		"chief executive officer", "managing director",
	}
	for _, g := range generics {
		if low == g {
			return true
		}
	}
	// Bare "Founder & CEO" style without a function word.
	if (strings.Contains(low, "founder") || strings.Contains(low, "ceo") || strings.Contains(low, "chief executive")) &&
		!strings.Contains(low, "sales") && !strings.Contains(low, "finance") &&
		!strings.Contains(low, "marketing") && !strings.Contains(low, "product") &&
		!strings.Contains(low, "technology") && !strings.Contains(low, "revenue") &&
		!strings.Contains(low, "billing") && !strings.Contains(low, "privacy") &&
		!strings.Contains(low, "compliance") && !strings.Contains(low, "engineering") {
		// Multi-word pure exec
		if strings.Count(low, " ") <= 3 {
			return true
		}
	}
	return false
}

func isSalesHeavyICP(titles []string) bool {
	sales, other := 0, 0
	for _, t := range titles {
		low := strings.ToLower(t)
		if strings.Contains(low, "sales") || strings.Contains(low, "sdr") ||
			strings.Contains(low, "account executive") || strings.Contains(low, "cro") ||
			strings.Contains(low, "revenue") || strings.Contains(low, "business development") {
			sales++
		} else if strings.Contains(low, "cto") || strings.Contains(low, "engineer") ||
			strings.Contains(low, "engineering") {
			other++
		}
	}
	return sales > 0 && sales >= other
}

// isSpecializedBuyerICP is true when functional titles target a domain other
// than generic sales/eng (finance, billing, privacy, compliance, legal…).
func isSpecializedBuyerICP(functional []string) bool {
	for _, t := range functional {
		low := strings.ToLower(t)
		if strings.Contains(low, "finance") || strings.Contains(low, "cfo") ||
			strings.Contains(low, "billing") || strings.Contains(low, "monetization") ||
			strings.Contains(low, "privacy") || strings.Contains(low, "compliance") ||
			strings.Contains(low, "dpo") || strings.Contains(low, "data protection") ||
			strings.Contains(low, "legal") || strings.Contains(low, "controller") ||
			strings.Contains(low, "accounting") || strings.Contains(low, "procurement") {
			return true
		}
	}
	return false
}

func titleAbbrevMatch(person, icp string) bool {
	// Map short ICP forms to phrases often used on LinkedIn.
	pairs := [][2]string{
		{"cto", "chief technology"},
		{"cto", "chief technical"},
		{"ceo", "chief executive"},
		{"cfo", "chief financial"},
		{"cmo", "chief marketing"},
		{"cro", "chief revenue"},
		{"coo", "chief operating"},
		{"vp", "vice president"},
		{"svp", "senior vice president"},
		{"evp", "executive vice president"},
	}
	for _, p := range pairs {
		if (icp == p[0] || strings.Contains(icp, p[0])) && strings.Contains(person, p[1]) {
			return true
		}
		if (person == p[0] || strings.Contains(person, p[0])) && strings.Contains(icp, p[1]) {
			return true
		}
	}
	return false
}

func titleTokenOverlap(person, icp string) bool {
	stop := map[string]bool{
		"of": true, "and": true, "the": true, "a": true, "&": true, "|": true,
		"at": true, "for": true, "in": true, "to": true,
	}
	ptoks := strings.FieldsFunc(person, func(r rune) bool {
		return r == ' ' || r == '/' || r == '|' || r == ',' || r == '-'
	})
	itoks := strings.FieldsFunc(icp, func(r rune) bool {
		return r == ' ' || r == '/' || r == '|' || r == ',' || r == '-'
	})
	iset := map[string]bool{}
	for _, t := range itoks {
		t = strings.ToLower(strings.TrimSpace(t))
		if len(t) < 3 || stop[t] {
			continue
		}
		iset[t] = true
	}
	if len(iset) == 0 {
		return false
	}
	hits := 0
	for _, t := range ptoks {
		t = strings.ToLower(strings.TrimSpace(t))
		if iset[t] {
			hits++
		}
	}
	// Need at least one strong function token — never pass on lone "head"/"vp"/"ceo".
	weakAlone := map[string]bool{
		"head": true, "vp": true, "svp": true, "evp": true, "chief": true,
		"director": true, "manager": true, "lead": true, "senior": true,
		"global": true, "group": true, "officer": true,
	}
	if len(iset) == 1 {
		for t := range iset {
			if weakAlone[t] {
				return false
			}
			return hits >= 1
		}
	}
	// Require 2+ content hits, or one strong family token (sales/finance/billing…).
	strong := hits >= 1 && (iset["sales"] || iset["finance"] || iset["billing"] ||
		iset["monetization"] || iset["privacy"] || iset["compliance"] ||
		iset["revenue"] || iset["cfo"] || iset["cro"] || iset["dpo"])
	return hits >= 2 || strong
}

// TitleMatchesICPForTest exposes titleMatchesICP for unit tests.
func TitleMatchesICPForTest(personTitle string, icpTitles []string) bool {
	return titleMatchesICP(personTitle, icpTitles)
}

// LinkedInPublicIDForTest exposes linkedInPublicID for unit tests.
func LinkedInPublicIDForTest(u string) string { return linkedInPublicID(u) }
