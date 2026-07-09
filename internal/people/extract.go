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
}

// extractPeopleFromPage scans one fetched page's markdown for decision makers.
// It pairs a name line with an adjacent title line (either "Name — Title",
// "Name, Title", or a name followed by a title on the next non-empty line) and
// keeps the person when the title looks like a role (either a target ICP role or
// a generic decision-maker keyword). This is a heuristic — deterministic and
// AI-free by design.
func extractPeopleFromPage(page *gather.FetchedPage, roles []string) []scrapedPerson {
	if page == nil || strings.TrimSpace(page.Markdown) == "" {
		return nil
	}
	lines := splitCleanLines(page.Markdown)
	var out []scrapedPerson
	seen := make(map[string]bool)

	emit := func(name, title, matched string) {
		name = strings.TrimSpace(name)
		title = cleanTitle(title)
		if name == "" || title == "" {
			return
		}
		if !looksLikeName(name) {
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
		// Inline "Name — Title" / "Name, Title" / "Name | Title".
		if name, title, ok := splitNameTitle(line); ok {
			emit(name, title, line)
			continue
		}
		// Name on its own line, title on the following non-empty line.
		if looksLikeName(line) && i+1 < len(lines) {
			next := strings.TrimSpace(lines[i+1])
			if hasRoleKeyword(next) || roleMatch(next, roles) {
				emit(line, next, line+" — "+next)
			}
		}
	}
	return out
}

// scrapedPerson is a raw name/title pair recovered from a page, pre-dedup.
// Matched is the verbatim line(s) that produced the match — the raw evidence
// text attached to the person.
type scrapedPerson struct {
	Name    string
	Title   string
	Matched string
}

var nameTitleSep = regexp.MustCompile(`\s*[—\-–|,:]\s+`)

// splitNameTitle splits an inline "Name <sep> Title" line, returning ok only
// when the left side parses as a name.
func splitNameTitle(line string) (name, title string, ok bool) {
	line = strings.TrimSpace(line)
	loc := nameTitleSep.FindStringIndex(line)
	if loc == nil {
		return "", "", false
	}
	left := strings.TrimSpace(line[:loc[0]])
	right := strings.TrimSpace(line[loc[1]:])
	if !looksLikeName(left) || right == "" {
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
}

func looksLikeName(s string) bool {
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

// splitCleanLines splits markdown into trimmed, markdown-marker-stripped,
// non-empty lines.
func splitCleanLines(md string) []string {
	raw := strings.Split(md, "\n")
	out := make([]string, 0, len(raw))
	for _, l := range raw {
		l = strings.TrimSpace(l)
		l = strings.TrimLeft(l, "#>*-• \t")
		l = strings.TrimSpace(l)
		if l != "" {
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
