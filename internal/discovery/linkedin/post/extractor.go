// Package post provides the post-company resolution pipeline.
// It extracts candidate company references from LinkedIn post HTML using a
// priority chain of extraction signals, and returns structured PostResolution
// results that the engine uses to fetch and parse the actual company pages.
package post

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// ---------------------------------------------------------------------------
// Output types
// ---------------------------------------------------------------------------

// CompanyCandidate is one potential company resolved from a LinkedIn post.
// Multiple candidates may be returned from a single post (e.g. a post that
// tags two companies). Candidates are ordered by Confidence descending.
type CompanyCandidate struct {
	// LinkedInURL is the canonical /company/<slug> URL.
	// Empty for mention-only candidates (Level 5–6) — those require a
	// LinkedIn search to resolve the URL before CompanyCollector can run.
	LinkedInURL string

	// CompanyName is the normalized company name.  Always present.
	CompanyName string

	Method     types.ResolutionMethod
	Confidence int // from types.ResolutionConfidence(Method)
}

// PostResolution is the complete output of resolving a single LinkedIn post.
type PostResolution struct {
	PostURL   string
	PostText  string
	Author    string
	AuthorURL string
	Published time.Time

	// BuyingSignals are intent-indicating phrases extracted from PostText.
	BuyingSignals []string

	// Candidates contains resolved company candidates, ordered by Confidence desc.
	// May be empty when no company signals are found.
	Candidates []CompanyCandidate

	// RejectedReason is set when Candidates is empty.
	RejectedReason string
}

// BuildPostEvidence converts this resolution into a PostEvidence record that
// can be attached to a CandidateCompany.  Call after the caller has confirmed
// a company URL and picked the winning candidate.
func (r *PostResolution) BuildPostEvidence(candidate CompanyCandidate) types.PostEvidence {
	h := sha256.Sum256([]byte(r.PostURL))
	return types.PostEvidence{
		ID:               fmt.Sprintf("%x", h[:8]),
		URL:              r.PostURL,
		Author:           r.Author,
		AuthorURL:        r.AuthorURL,
		Published:        r.Published,
		Text:             r.PostText,
		BuyingSignals:    r.BuyingSignals,
		Confidence:       candidate.Confidence,
		ResolutionMethod: candidate.Method,
	}
}

// ---------------------------------------------------------------------------
// Extractor
// ---------------------------------------------------------------------------

// Resolve runs the 7-level company resolution chain against the raw HTML of a
// LinkedIn post page.  It returns a PostResolution with zero or more
// CompanyCandidate entries ordered by confidence.
//
// Resolution priority:
//
//	Level 1 — Company URL anchor          (confidence 100)
//	Level 2 — Author company URL / URN    (confidence 100)
//	Level 3 — Organization URN            (confidence 95)
//	Level 4 — Tagged @company             (confidence 95)
//	Level 5 — Plain-text company mention  (confidence 70) → needs search
//	Level 6 — Website domain              (confidence 60) → needs search
//	Level 7 — Nothing → rejected
func Resolve(postURL, html string) *PostResolution {
	r := &PostResolution{
		PostURL:   postURL,
		Published: time.Now(),
	}

	// Extract basic post metadata first (used regardless of resolution level).
	r.Author, r.AuthorURL = extractAuthor(html)
	r.PostText = extractPostText(html)
	r.BuyingSignals = extractBuyingSignals(r.PostText)

	seen := make(map[string]bool) // dedup by LinkedInURL / CompanyName

	// -------------------------------------------------------------------------
	// Level 1 — Embedded /company/<slug> anchor hrefs
	// -------------------------------------------------------------------------
	for _, url := range extractCompanyAnchors(html) {
		norm := normalizeCompanyURL(url)
		if norm == "" || seen[norm] {
			continue
		}
		if !classifier.IsCompanyLike(classifier.ClassifyURL(norm)) {
			continue
		}
		seen[norm] = true
		r.Candidates = append(r.Candidates, CompanyCandidate{
			LinkedInURL: norm,
			CompanyName: slugToName(companySlugFromURL(norm)),
			Method:      types.ResolvedByCompanyURL,
			Confidence:  types.ResolutionConfidence(types.ResolvedByCompanyURL),
		})
	}

	// -------------------------------------------------------------------------
	// Level 2 — Author company URL from Voyager actorNavigationContext
	// -------------------------------------------------------------------------
	if authorURL := extractAuthorCompanyURL(html); authorURL != "" {
		norm := normalizeCompanyURL(authorURL)
		if norm != "" && !seen[norm] && classifier.IsCompanyLike(classifier.ClassifyURL(norm)) {
			seen[norm] = true
			r.Candidates = append(r.Candidates, CompanyCandidate{
				LinkedInURL: norm,
				CompanyName: slugToName(companySlugFromURL(norm)),
				Method:      types.ResolvedByAuthorCompany,
				Confidence:  types.ResolutionConfidence(types.ResolvedByAuthorCompany),
			})
		}
	}

	// -------------------------------------------------------------------------
	// Level 3 — Organization URN  urn:li:fsd_company:<id>
	// -------------------------------------------------------------------------
	for _, urnURL := range extractOrgURNURLs(html) {
		norm := normalizeCompanyURL(urnURL)
		if norm == "" || seen[norm] {
			continue
		}
		seen[norm] = true
		r.Candidates = append(r.Candidates, CompanyCandidate{
			LinkedInURL: norm,
			CompanyName: companySlugFromURL(norm), // slug; resolved properly after collect
			Method:      types.ResolvedByOrgURN,
			Confidence:  types.ResolutionConfidence(types.ResolvedByOrgURN),
		})
	}

	// -------------------------------------------------------------------------
	// Level 4 — Tagged @company mentions co-occurring with a company anchor
	// -------------------------------------------------------------------------
	for _, tagged := range extractTaggedCompanies(html) {
		norm := normalizeCompanyURL(tagged.URL)
		if norm == "" || seen[norm] {
			continue
		}
		if !classifier.IsCompanyLike(classifier.ClassifyURL(norm)) {
			continue
		}
		seen[norm] = true
		r.Candidates = append(r.Candidates, CompanyCandidate{
			LinkedInURL: norm,
			CompanyName: tagged.Name,
			Method:      types.ResolvedByTaggedCompany,
			Confidence:  types.ResolutionConfidence(types.ResolvedByTaggedCompany),
		})
	}

	// -------------------------------------------------------------------------
	// Level 5 — Plain-text company mention (requires search to resolve URL)
	// Only run if no higher-confidence candidates were found.
	// -------------------------------------------------------------------------
	if len(r.Candidates) == 0 {
		for _, mention := range extractCompanyMentions(r.PostText) {
			key := strings.ToLower(mention)
			if seen[key] {
				continue
			}
			seen[key] = true
			r.Candidates = append(r.Candidates, CompanyCandidate{
				LinkedInURL: "", // empty — engine must search to resolve
				CompanyName: mention,
				Method:      types.ResolvedByCompanyMention,
				Confidence:  types.ResolutionConfidence(types.ResolvedByCompanyMention),
			})
		}
	}

	// -------------------------------------------------------------------------
	// Level 6 — External website domain (requires search to resolve URL)
	// Only run if still no candidates.
	// -------------------------------------------------------------------------
	if len(r.Candidates) == 0 {
		for _, domain := range extractExternalDomains(html) {
			key := "domain:" + domain
			if seen[key] {
				continue
			}
			seen[key] = true
			r.Candidates = append(r.Candidates, CompanyCandidate{
				LinkedInURL: "", // empty — engine must search to resolve
				CompanyName: domain,
				Method:      types.ResolvedByWebsite,
				Confidence:  types.ResolutionConfidence(types.ResolvedByWebsite),
			})
		}
	}

	// -------------------------------------------------------------------------
	// Level 7 — Nothing
	// -------------------------------------------------------------------------
	if len(r.Candidates) == 0 {
		r.RejectedReason = "no company signals found in post"
	}

	return r
}

// HasDirectURL reports whether any candidate has a LinkedIn company URL
// (Levels 1–4). Candidates without URLs (Levels 5–6) require a search.
func (r *PostResolution) HasDirectURL() bool {
	for _, c := range r.Candidates {
		if c.LinkedInURL != "" {
			return true
		}
	}
	return false
}

// DirectCandidates returns candidates that have a LinkedIn company URL
// (no search needed).
func (r *PostResolution) DirectCandidates() []CompanyCandidate {
	var out []CompanyCandidate
	for _, c := range r.Candidates {
		if c.LinkedInURL != "" {
			out = append(out, c)
		}
	}
	return out
}

// SearchCandidates returns candidates that require a LinkedIn search to resolve
// (name-only / domain-only — Levels 5–6).
func (r *PostResolution) SearchCandidates() []CompanyCandidate {
	var out []CompanyCandidate
	for _, c := range r.Candidates {
		if c.LinkedInURL == "" {
			out = append(out, c)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Extraction helpers
// ---------------------------------------------------------------------------

var (
	// /company/<slug> anchors embedded in HTML.
	companyAnchorRe = regexp.MustCompile(`href="((?:https?://(?:www\.)?linkedin\.com)?/company/[^"/?#]+)"`)

	// Actor navigation context contains author's company page URL.
	actorNavRe = regexp.MustCompile(`"actorNavigationUrl"\s*:\s*"(https?://[^"]*linkedin\.com/company/[^"]+)"`)

	// Organization URNs embedded in Voyager JSON blobs.
	orgURNRe = regexp.MustCompile(`urn:li:(?:fsd_company|organization):(\d+)`)

	// Tagged company: @Name followed immediately by a company anchor.
	// Pattern: @CompanyName ... href="/company/<slug>
	taggedCompanyRe = regexp.MustCompile(`@([\w\s&.,'-]{2,60}?)\s*(?:on LinkedIn|,|\s)`)

	// Company mention anchors alongside @-tag text.
	taggedAnchorRe = regexp.MustCompile(`href="(/company/[^"/?#]+)"[^>]*>\s*(?:@)?([\w\s&.,'-]{2,60})</a>`)

	// External links in post.
	externalLinkRe = regexp.MustCompile(`href="(https?://[^"/?#]+[^"]*)"`)

	// Post text from meta description or article body.
	postTextRe = regexp.MustCompile(`<meta\s+name="description"\s+content="([^"]+)"`)

	// Author name from Voyager JSON.
	authorNameRe = regexp.MustCompile(`"actorName"\s*:\s*\{[^}]*"text"\s*:\s*"([^"]+)"`)

	// Author profile URL.
	authorURLRe = regexp.MustCompile(`"actorNavigationUrl"\s*:\s*"(https?://[^"]*linkedin\.com/in/[^"]+)"`)

	// Company suffixes for mention heuristic.
	companySuffixRe = regexp.MustCompile(`(?i)\b(Inc\.?|Ltd\.?|Corp\.?|LLC|LLP|GmbH|S\.A\.|Labs?|AI|Technologies|Tech|Solutions|Systems|Software|Group|Holdings|Ventures|Studio|Studios|Agency|Digital|Media|Services)\b`)
)

func extractCompanyAnchors(html string) []string {
	matches := companyAnchorRe.FindAllStringSubmatch(html, -1)
	var out []string
	for _, m := range matches {
		if len(m) > 1 {
			out = append(out, m[1])
		}
	}
	return out
}

func extractAuthorCompanyURL(html string) string {
	m := actorNavRe.FindStringSubmatch(html)
	if len(m) > 1 {
		return m[1]
	}
	return ""
}

func extractOrgURNURLs(html string) []string {
	matches := orgURNRe.FindAllStringSubmatch(html, -1)
	seen := map[string]bool{}
	var out []string
	for _, m := range matches {
		if len(m) > 1 && !seen[m[1]] {
			seen[m[1]] = true
			// Build a numeric company URL; the slug will be resolved when the
			// company page is collected.
			out = append(out, "https://www.linkedin.com/company/"+m[1])
		}
	}
	return out
}

type taggedCompany struct {
	Name string
	URL  string
}

func extractTaggedCompanies(html string) []taggedCompany {
	matches := taggedAnchorRe.FindAllStringSubmatch(html, -1)
	var out []taggedCompany
	for _, m := range matches {
		if len(m) > 2 {
			url := m[1]
			if !strings.HasPrefix(url, "http") {
				url = "https://www.linkedin.com" + url
			}
			name := strings.TrimSpace(m[2])
			if name != "" {
				out = append(out, taggedCompany{Name: name, URL: url})
			}
		}
	}
	return out
}

// extractCompanyMentions uses a lightweight heuristic to find plain-text
// company names: capitalized multi-word phrases that end in a known company
// suffix (Inc, Ltd, Labs, AI, etc.) or are short all-cap tokens.
func extractCompanyMentions(text string) []string {
	if text == "" {
		return nil
	}
	var mentions []string
	seen := map[string]bool{}

	// Strategy A: phrases ending in company suffix
	sentences := strings.FieldsFunc(text, func(r rune) bool {
		return r == '.' || r == '!' || r == '?' || r == '\n'
	})
	for _, sent := range sentences {
		words := strings.Fields(sent)
		for i, w := range words {
			if !companySuffixRe.MatchString(w) {
				continue
			}
			// Collect preceding capitalized words as the company name prefix.
			start := i
			for start > 0 {
				prev := words[start-1]
				if len(prev) == 0 {
					break
				}
				firstRune := []rune(prev)[0]
				if !unicode.IsUpper(firstRune) {
					break
				}
				start--
			}
			phrase := strings.Join(words[start:i+1], " ")
			phrase = strings.TrimSpace(phrase)
			if len(phrase) >= 3 && !seen[strings.ToLower(phrase)] {
				seen[strings.ToLower(phrase)] = true
				mentions = append(mentions, phrase)
			}
		}
	}

	// Strategy B: all-cap short tokens that look like brand names (e.g. IBM, AWS)
	allCapRe := regexp.MustCompile(`\b([A-Z]{2,8})\b`)
	for _, m := range allCapRe.FindAllStringSubmatch(text, -1) {
		if len(m) > 1 && !seen[strings.ToLower(m[1])] {
			// Skip common all-cap words that are not companies
			skip := map[string]bool{
				"AI": true, "ML": true, "API": true, "SDK": true, "URL": true,
				"CEO": true, "CTO": true, "CFO": true, "COO": true,
				"US": true, "UK": true, "EU": true, "UN": true,
			}
			if !skip[m[1]] {
				seen[strings.ToLower(m[1])] = true
				mentions = append(mentions, m[1])
			}
		}
	}

	return mentions
}

func extractExternalDomains(html string) []string {
	matches := externalLinkRe.FindAllStringSubmatch(html, -1)
	seen := map[string]bool{}
	var out []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		domain := extractDomain(m[1])
		if domain == "" || seen[domain] || isBoringDomain(domain) {
			continue
		}
		seen[domain] = true
		out = append(out, domain)
	}
	return out
}

func extractPostText(html string) string {
	m := postTextRe.FindStringSubmatch(html)
	if len(m) > 1 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func extractAuthor(html string) (name, authorURL string) {
	if m := authorNameRe.FindStringSubmatch(html); len(m) > 1 {
		name = m[1]
	}
	if m := authorURLRe.FindStringSubmatch(html); len(m) > 1 {
		authorURL = m[1]
	}
	// Fallback: try <title> parsing
	if name == "" {
		titleRe := regexp.MustCompile(`<title>([^<]+)</title>`)
		if m := titleRe.FindStringSubmatch(html); len(m) > 1 {
			t := m[1]
			// "(3) John Doe on LinkedIn: ..." → "John Doe"
			if idx := strings.Index(t, " on LinkedIn:"); idx >= 0 {
				t = t[:idx]
			}
			// Strip leading "(3) "
			badgeRe := regexp.MustCompile(`^\(\d+\)\s*`)
			t = badgeRe.ReplaceAllString(t, "")
			name = strings.TrimSpace(t)
		}
	}
	return name, authorURL
}

// extractBuyingSignals scans post text for intent phrases.
var buyingSignalPhrases = []string{
	"switching from", "migrating from", "replacing", "moving away from",
	"looking for alternative", "considering", "evaluating", "deploying",
	"integrating", "built with", "using", "just launched", "hiring",
	"raised", "series a", "series b", "seed round", "closed funding",
}

func extractBuyingSignals(text string) []string {
	lower := strings.ToLower(text)
	var signals []string
	seen := map[string]bool{}
	for _, phrase := range buyingSignalPhrases {
		idx := strings.Index(lower, phrase)
		if idx < 0 || seen[phrase] {
			continue
		}
		seen[phrase] = true
		end := idx + len(phrase) + 40
		if end > len(text) {
			end = len(text)
		}
		signals = append(signals, strings.TrimSpace(text[idx:end]))
	}
	return signals
}

// ---------------------------------------------------------------------------
// URL utilities
// ---------------------------------------------------------------------------

func normalizeCompanyURL(raw string) string {
	if raw == "" {
		return ""
	}
	// Ensure absolute URL.
	if strings.HasPrefix(raw, "/") {
		raw = "https://www.linkedin.com" + raw
	}
	// Strip query and fragment.
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	// Strip trailing slash.
	raw = strings.TrimRight(raw, "/")
	// Ensure canonical host.
	raw = strings.ReplaceAll(raw, "://linkedin.com/", "://www.linkedin.com/")
	return raw
}

func companySlugFromURL(url string) string {
	// /company/<slug>  or  /company/<id>
	const marker = "/company/"
	idx := strings.LastIndex(url, marker)
	if idx < 0 {
		return ""
	}
	slug := url[idx+len(marker):]
	if i := strings.IndexAny(slug, "/?#"); i >= 0 {
		slug = slug[:i]
	}
	return slug
}

// slugToName converts a URL slug like "acme-inc" to "Acme Inc".
func slugToName(slug string) string {
	if slug == "" {
		return ""
	}
	words := strings.Split(strings.ReplaceAll(slug, "-", " "), " ")
	for i, w := range words {
		if len(w) == 0 {
			continue
		}
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}

func extractDomain(rawURL string) string {
	s := rawURL
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.Index(s, "/"); i >= 0 {
		s = s[:i]
	}
	s = strings.TrimPrefix(s, "www.")
	return strings.ToLower(s)
}

func isBoringDomain(domain string) bool {
	if domain == "linkedin.com" || strings.HasSuffix(domain, ".linkedin.com") {
		return true
	}
	boring := map[string]bool{
		"twitter.com": true, "x.com": true, "facebook.com": true,
		"instagram.com": true, "youtube.com": true, "tiktok.com": true,
		"github.com": true, "medium.com": true, "substack.com": true,
		"bit.ly": true, "t.co": true, "lnkd.in": true,
	}
	return boring[domain]
}
