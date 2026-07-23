package people

import (
	"regexp"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// This file holds the deterministic, no-AI text parsing used by the HTTP
// sources (name/title extraction) and by enrichment (keyword mention buckets).

// nameLine matches a plausible "First Last" (optionally "First Middle Last")
// person name at the start of a line: two or three capitalized tokens.
var nameLine = regexp.MustCompile(`^([A-Z][a-z]+(?:['-][A-Za-z]+)?)(\s+[A-Z][a-z.]+){1,2}$`)

// locationPattern matches a "City, Region" or "City, Country" fragment.
var locationPattern = regexp.MustCompile(`[A-Z][A-Za-z.\-]+(?: [A-Z][A-Za-z.\-]+)?,\s?[A-Z][A-Za-z.\-]+`)

// roleKeywords are the generic decision-maker role tokens we recognise in a
// title line even when the ICP role list is narrow. Kept broad so a team page
// listing "Chief Technology Officer" is caught.
var roleKeywords = []string{
	"founder", "co-founder", "cofounder", "ceo", "cto", "coo", "cfo", "cpo",
	"chief", "president", "vp", "vice president", "head of", "director",
	"lead", "manager", "principal", "partner", "owner", "engineer",
	"devrel", "developer relations", "platform", "payments", "infrastructure",
	"solutions", "sales engineer", "product manager", "pm", "technical lead", "tech lead",
}

// extractPeopleFromPage scans one fetched page's markdown for decision makers.
// It pairs a name line with an adjacent title line (either "Name - Title",
// "Name, Title", or a name followed by a title on the next non-empty line) and
// keeps the person when the title looks like a role (either a target ICP role or
// a generic decision-maker keyword). This is a heuristic - deterministic and
// AI-free by design.
func extractPeopleFromPage(page *gather.FetchedPage, roles []string, companyName string) []scrapedPerson {
	if page == nil || strings.TrimSpace(page.Markdown) == "" {
		return nil
	}
	lines := splitCleanLines(page.Markdown)
	var out []scrapedPerson
	seen := make(map[string]bool)

	emit := func(name, title, matched string) {
		name = strings.TrimSpace(name)
		title = normalizeTitle(title)
		if name == "" || title == "" {
			return
		}
		if !looksLikeTitle(title) {
			return
		}
		if !looksLikeName(name, companyName) {
			return
		}
		if !roleMatch(title, roles) && !hasRoleKeyword(title) {
			return
		}
		key := strings.ToLower(name)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, scrapedPerson{Name: name, Title: title, Matched: strings.TrimSpace(matched)})
	}

	for i, line := range lines {
		// Inline "Name - Title" / "Name, Title" / "Name | Title".
		if name, title, ok := splitNameTitle(line, companyName); ok {
			emit(name, title, line)
			continue
		}
		// Name on its own line, title on the following non-empty line.
		if looksLikeName(line, companyName) && i+1 < len(lines) {
			next := strings.TrimSpace(lines[i+1])
			if hasRoleKeyword(next) || roleMatch(next, roles) {
				emit(line, next, line+" - "+next)
			}
		}
	}
	return out
}

// scrapedPerson is a raw name/title pair recovered from a page, pre-dedup.
// Matched is the verbatim line(s) that produced the match - the raw evidence
// text attached to the person.
type scrapedPerson struct {
	Name    string
	Title   string
	Matched string
}

// nameTitleSep matches the separator between a name and a title on a single line
// ("Jane Doe - CEO", "Jane Doe — CEO", "Jane Doe | CEO", "Jane Doe, CEO",
// "Jane Doe: CEO"). The separator must have trailing whitespace, so a hyphen
// inside a token ("Co-Founder") is never treated as a separator. NOTE: the
// hyphen is placed first so it is a literal, not a range endpoint — the previous
// form `[-\--|,:]` accidentally defined the range 0x2D–0x7C (matching almost
// every letter/digit), which split names at the wrong character.
var nameTitleSep = regexp.MustCompile(`\s*[-–—|,:]\s+`)

// splitNameTitle splits an inline "Name <sep> Title" line, returning ok only
// when the left side parses as a name.
func splitNameTitle(line string, companyName string) (name, title string, ok bool) {
	line = strings.TrimSpace(line)
	loc := nameTitleSep.FindStringIndex(line)
	if loc == nil {
		return "", "", false
	}
	left := strings.TrimSpace(line[:loc[0]])
	right := strings.TrimSpace(line[loc[1]:])
	if !looksLikeName(left, companyName) || right == "" {
		return "", "", false
	}
	if !looksLikeTitle(right) {
		return "", "", false
	}
	return left, right, true
}

// nonNameWords are tokens that appear in headings/nav/marketing lines which
// otherwise look like capitalized name tokens ("Our Team", "Meet Us", "About
// Company"). A candidate containing any of these is rejected.
var nonNameWords = map[string]bool{
	"our": true, "the": true, "meet": true, "about": true, "we": true,
	"join": true, "contact": true, "home": true, "blog": true, "team": true,
	"careers": true, "company": true, "privacy": true, "terms": true,
	"read": true, "learn": true, "view": true, "all": true, "more": true,
	"us": true, "leadership": true, "people": true, "who": true, "our-team": true,
	"founders": true, "management": true, "get": true, "see": true, "why": true,
	"services": true, "products": true, "solutions": true, "platform": true,
	"resources": true, "community": true, "pricing": true, "login": true,
	"signup": true, "contact-us": true, "get-started": true, "request-demo": true,
	"book-demo": true, "whitepaper": true, "case-study": true, "documentation": true,
	"api-status": true, "help-center": true, "support": true, "faq": true,
	"jobs": true, "hiring": true, "job-board": true, "legal": true, "security": true,
	"status": true, "news": true, "press": true, "events": true, "partners": true,
	"customers": true, "enterprise": true, "sales": true,
	
	// Add generic non-human / corporate / tech tokens
	"engineering": true, "payments": true, "technologies": true, "software": true,
	"systems": true, "inc": true, "corp": true, "ltd": true,
	"limited": true, "checkout": true, "billing": true, "embedded": true,
	"global": true, "international": true, "strategic": true, "digital": true,
	"creative": true, "branding": true, "marketing": true, "cloud": true,
	"network": true, "database": true, "mobile": true, "web": true,
	"development": true, "design": true, "product": true, "integration": true,
	
	// Add well-known company/tech/product names
	"stripe": true, "github": true, "heroku": true, "meta": true, "google": true,
	"microsoft": true, "apple": true, "amazon": true, "netflix": true, "linkedin": true,
	"twitter": true, "yahoo": true, "slack": true, "zoom": true, "framer": true,
	"canva": true, "figma": true, "clerk": true, "bluesnap": true, "credee": true,
	"evervault": true, "cloudflare": true,
}

// isCompanyAccidentallyExtracted prevents company names from being parsed as human names.
func isCompanyAccidentallyExtracted(name, companyName string) bool {
	if companyName == "" {
		return false
	}
	n := strings.ToLower(strings.TrimSpace(name))
	c := strings.ToLower(strings.TrimSpace(companyName))
	
	if n == c {
		return true
	}
	if strings.Contains(n, c) || strings.Contains(c, n) {
		return true
	}
	
	suffixes := []string{" corp", " corporation", " inc", " incorporated", " co", " company", " ltd", " limited", " saas", " software", " technologies", " tech"}
	for _, suffix := range suffixes {
		cClean := strings.TrimSuffix(c, suffix)
		if cClean != c && cClean != "" {
			if strings.Contains(n, cClean) || strings.Contains(cClean, n) {
				return true
			}
		}
	}
	return false
}

func looksLikeName(s string, companyName string) bool {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 60 {
		return false
	}
	if !nameLine.MatchString(s) {
		return false
	}
	for _, tok := range strings.Fields(s) {
		if nonNameWords[strings.ToLower(tok)] {
			return false
		}
	}
	if isCompanyAccidentallyExtracted(s, companyName) {
		return false
	}
	return true
}

func looksLikeTitle(t string) bool {
	t = strings.TrimSpace(t)
	if t == "" || len(t) > 60 {
		return false
	}
	words := strings.Fields(t)
	if len(words) > 6 {
		return false
	}
	lower := strings.ToLower(t)
	for _, verb := range []string{"embedding", "accepting", "building", "helping", "serving", "managing", "developing", "creating", "designing", "scaling", "providing"} {
		if strings.HasPrefix(lower, verb) {
			return false
		}
	}
	return true
}

func hasRoleKeyword(title string) bool {
	t := strings.ToLower(title)
	for _, kw := range roleKeywords {
		if strings.Contains(t, kw) {
			return true
		}
	}
	return false
}

// cleanTitle trims markdown noise and truncates over-long title captures.
func cleanTitle(t string) string {
	t = strings.TrimSpace(strings.Trim(t, "*_#>`"))
	if idx := strings.IndexAny(t, ".\n"); idx > 0 {
		t = t[:idx]
	}
	if len(t) > 80 {
		t = strings.TrimSpace(t[:80])
	}
	return t
}

// normalizeTitle maps various raw titles to standard forms.
func normalizeTitle(t string) string {
	t = cleanTitle(t)
	lower := strings.ToLower(t)
	
	if strings.Contains(lower, "chief executive officer") || lower == "ceo" {
		return "CEO"
	}
	if strings.Contains(lower, "chief technology officer") || lower == "cto" {
		return "CTO"
	}
	if strings.Contains(lower, "chief operating officer") || lower == "coo" {
		return "COO"
	}
	if strings.Contains(lower, "chief product officer") || lower == "cpo" {
		return "CPO"
	}
	if strings.Contains(lower, "vp") || strings.Contains(lower, "vice president") {
		if strings.Contains(lower, "engineering") {
			return "VP Engineering"
		}
		if strings.Contains(lower, "product") {
			return "VP Product"
		}
		if strings.Contains(lower, "technology") {
			return "VP Technology"
		}
	}
	if strings.Contains(lower, "head of") {
		if strings.Contains(lower, "engineering") {
			return "Head of Engineering"
		}
		if strings.Contains(lower, "platform") {
			return "Head of Platform"
		}
		if strings.Contains(lower, "payments") {
			return "Head of Payments"
		}
	}
	if strings.Contains(lower, "engineering director") || strings.Contains(lower, "director of engineering") {
		return "Engineering Director"
	}
	if strings.Contains(lower, "technical lead") || strings.Contains(lower, "tech lead") {
		return "Technical Lead"
	}
	if strings.Contains(lower, "founding engineer") {
		return "Founding Engineer"
	}
	if strings.Contains(lower, "principal engineer") {
		return "Principal Engineer"
	}
	if strings.Contains(lower, "staff engineer") {
		return "Staff Engineer"
	}
	if strings.Contains(lower, "payments lead") {
		return "Payments Lead"
	}
	if strings.Contains(lower, "infrastructure lead") {
		return "Infrastructure Lead"
	}
	if strings.Contains(lower, "platform lead") {
		return "Platform Lead"
	}
	if strings.Contains(lower, "developer relations") || strings.Contains(lower, "devrel") {
		return "Developer Relations"
	}
	if strings.Contains(lower, "solutions engineer") {
		return "Solutions Engineer"
	}
	if strings.Contains(lower, "sales engineer") {
		return "Sales Engineer"
	}
	if strings.Contains(lower, "product manager") || lower == "pm" {
		return "Product Manager"
	}
	if strings.Contains(lower, "engineering manager") {
		return "Engineering Manager"
	}
	if strings.Contains(lower, "co-founder") || strings.Contains(lower, "cofounder") {
		if strings.Contains(lower, "ceo") {
			return "Co-Founder & CEO"
		}
		if strings.Contains(lower, "cto") {
			return "Co-Founder & CTO"
		}
		return "Co-Founder"
	}
	if strings.Contains(lower, "founder") {
		if strings.Contains(lower, "ceo") {
			return "Founder & CEO"
		}
		if strings.Contains(lower, "cto") {
			return "Founder & CTO"
		}
		return "Founder"
	}

	return t
}

// isNavOrFooterLine returns true if a line contains elements typical of page menus or legal footers.
func isNavOrFooterLine(l string) bool {
	l = strings.ToLower(l)
	if strings.Contains(l, "©") || strings.Contains(l, "copyright") || strings.Contains(l, "all rights reserved") {
		return true
	}
	keywords := []string{
		"privacy policy", "terms of service", "terms of use", "cookie policy", 
		"cookie preferences", "sign in", "sign up", "log in", "log out", 
		"login", "signup", "contact us", "help center", "status page", 
		"careers", "about us", "press", "legal", "terms & conditions",
		"faq", "support", "security",
	}
	for _, kw := range keywords {
		if strings.Contains(l, kw) {
			if len(l) < 50 {
				return true
			}
		}
	}
	if strings.Contains(l, " | ") || strings.Contains(l, " • ") || strings.Contains(l, " / ") {
		navCount := 0
		navWords := []string{"home", "product", "features", "pricing", "about", "blog", "careers", "contact", "docs", "api"}
		for _, w := range navWords {
			if strings.Contains(l, w) {
				navCount++
			}
		}
		if navCount >= 2 && len(l) < 80 {
			return true
		}
	}
	return false
}

// splitCleanLines splits markdown into trimmed, markdown-marker-stripped,
// non-empty lines, filtering out navigation and footer lines.
func splitCleanLines(md string) []string {
	raw := strings.Split(md, "\n")
	out := make([]string, 0, len(raw))
	for _, l := range raw {
		l = strings.TrimSpace(l)
		l = strings.TrimLeft(l, "#>*-• \t")
		l = strings.TrimSpace(l)
		if l != "" && !isNavOrFooterLine(l) {
			out = append(out, l)
		}
	}
	return out
}

// --- Keyword mention buckets (Phase 4 enrichment, deterministic) ---

var (
	paymentTerms = []string{
		"payment", "payments", "checkout", "billing", "invoicing", "pci",
		"psp", "gateway", "transaction", "settlement", "card", "acquiring",
		"chargeback", "stripe", "adyen", "braintree", "paypal", "wallet",
	}
	technologyTerms = []string{
		"golang", "go ", "python", "java", "javascript", "typescript", "react",
		"node", "kubernetes", "docker", "aws", "gcp", "azure", "microservices",
		"api", "graphql", "postgres", "kafka", "terraform", "rust",
	}
	expansionTerms = []string{
		"expand", "expansion", "new market", "international", "launch",
		"scaling", "scale", "global", "growth", "entering", "roll out",
	}
	hiringTerms = []string{
		"hiring", "we're hiring", "were hiring", "join us", "open role",
		"open position", "careers", "recruiting", "now hiring", "join our team",
	}
)

// extractMentions returns the distinct terms from `terms` that appear in text,
// preserving the order of `terms` for deterministic output.
func extractMentions(text string, terms []string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	lower := strings.ToLower(text)
	var out []string
	seen := make(map[string]bool)
	for _, term := range terms {
		if seen[term] {
			continue
		}
		if strings.Contains(lower, term) {
			seen[term] = true
			out = append(out, strings.TrimSpace(term))
		}
	}
	return out
}
