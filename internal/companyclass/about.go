package companyclass

import (
	"context"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// MinAboutRunes is the minimum usable About text for LLM classification.
// Real marketing taglines are often 50–80 chars (og:description). Below this we
// refuse domain-name guessing and store "not classified".
const MinAboutRunes = 50

// MinAboutWords rejects very short token bags that are not prose.
const MinAboutWords = 6

// HasUsableAbout reports whether description is rich enough to classify buyers.
func HasUsableAbout(desc string) bool {
	d := strings.TrimSpace(desc)
	if d == "" {
		return false
	}
	// Reject pure domain-ish fluff.
	low := strings.ToLower(d)
	if strings.HasPrefix(low, "http") && utf8.RuneCountInString(d) < 80 {
		return false
	}
	// Reject CSS / HubSpot tracking page scrapes (Kula → hubs.ly failure mode).
	if looksLikeCSSOrJunkAbout(d) {
		return false
	}
	n := utf8.RuneCountInString(d)
	if n < MinAboutRunes {
		return false
	}
	// Short taglines need real multi-word prose, not "Acme AI Labs".
	if n < 80 && len(strings.Fields(d)) < MinAboutWords {
		return false
	}
	return true
}

// looksLikeCSSOrJunkAbout detects stylesheet / tracking-page text mistaken for About.
func looksLikeCSSOrJunkAbout(s string) bool {
	low := strings.ToLower(s)
	cssHits := 0
	for _, needle := range []string{
		"{", "}", ".hs-", "box-sizing", "margin:", "padding:",
		"@media", "font-family:", "text-decoration:", "a.cta_button",
		"-moz-box-sizing", "hs-breadcrumb", "hs-screen-reader",
	} {
		if strings.Contains(low, needle) {
			cssHits++
		}
	}
	return cssHits >= 2
}

var (
	reMetaDesc  = regexp.MustCompile(`(?is)<meta[^>]+(?:name|property)\s*=\s*["'](?:description|og:description|twitter:description)["'][^>]*content\s*=\s*["']([^"']+)["']`)
	reMetaDesc2 = regexp.MustCompile(`(?is)<meta[^>]+content\s*=\s*["']([^"']+)["'][^>]*(?:name|property)\s*=\s*["'](?:description|og:description|twitter:description)["']`)
	reTitle     = regexp.MustCompile(`(?is)<title[^>]*>([^<]+)</title>`)
	reScript    = regexp.MustCompile(`(?is)<script[^>]*>.*?</script>`)
	reStyle     = regexp.MustCompile(`(?is)<style[^>]*>.*?</style>`)
	reTags      = regexp.MustCompile(`(?s)<[^>]+>`)
	reWS        = regexp.MustCompile(`\s+`)
)

// FetchAboutFromDomain best-effort loads homepage about text for a domain.
// Used only when Clay/LinkedIn about is empty. Never invents text from the domain string alone.
func FetchAboutFromDomain(ctx context.Context, domain string) string {
	domain = NormalizeDomain(domain)
	if domain == "" || strings.Contains(domain, "linkedin.com") {
		return ""
	}
	client := &http.Client{
		Timeout: 6 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	paths := []string{"/", "/about", "/about-us", "/company"}
	hosts := []string{domain, "www." + domain}
	var bestPartial string
	for _, host := range hosts {
		for _, scheme := range []string{"https", "http"} {
			for _, path := range paths {
				url := scheme + "://" + host + path
				req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
				if err != nil {
					continue
				}
				req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
				req.Header.Set("Accept", "text/html,application/xhtml+xml")
				resp, err := client.Do(req)
				if err != nil {
					continue
				}
				body, _ := io.ReadAll(io.LimitReader(resp.Body, 200_000))
				resp.Body.Close()
				if resp.StatusCode >= 400 {
					continue
				}
				about := extractAboutFromHTML(string(body))
				if HasUsableAbout(about) {
					// Prefer richer body over thin meta when both usable.
					if utf8.RuneCountInString(about) >= 80 {
						return about
					}
					if bestPartial == "" || utf8.RuneCountInString(about) > utf8.RuneCountInString(bestPartial) {
						bestPartial = about
					}
					continue
				}
				// Accept slightly shorter prose (40+) as last resort for this URL.
				if n := utf8.RuneCountInString(about); n >= 40 && n > utf8.RuneCountInString(bestPartial) {
					bestPartial = about
				}
			}
		}
	}
	return bestPartial
}

func extractAboutFromHTML(html string) string {
	if html == "" {
		return ""
	}
	var candidates []string

	// Meta descriptions (often the cleanest short About).
	if m := reMetaDesc.FindStringSubmatch(html); len(m) > 1 {
		if s := cleanAbout(m[1]); s != "" {
			candidates = append(candidates, s)
		}
	}
	if m := reMetaDesc2.FindStringSubmatch(html); len(m) > 1 {
		if s := cleanAbout(m[1]); s != "" {
			candidates = append(candidates, s)
		}
	}

	// Body text — do NOT return short meta early; Squarespace/etc. often ship
	// a 60–80 char og:description while the page has a full product blurb.
	stripped := reScript.ReplaceAllString(html, " ")
	stripped = reStyle.ReplaceAllString(stripped, " ")
	text := cleanAbout(reTags.ReplaceAllString(stripped, " "))
	if text != "" {
		text = pickProseWindow(text, MaxDescriptionRunes)
		if text != "" {
			candidates = append(candidates, text)
		}
	}

	if m := reTitle.FindStringSubmatch(html); len(m) > 1 {
		if s := cleanAbout(m[1]); s != "" {
			candidates = append(candidates, s)
		}
	}

	return bestAbout(candidates)
}

// bestAbout picks the richest real About among candidates.
// Prefers usable length, then longer product-like prose over thin titles.
func bestAbout(cands []string) string {
	best := ""
	bestScore := -1
	for _, c := range cands {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		n := utf8.RuneCountInString(c)
		if n < 20 {
			continue
		}
		score := n
		if HasUsableAbout(c) {
			score += 10_000
		}
		// Reward sentence-like product copy.
		if strings.Contains(c, ". ") || strings.Contains(c, "—") || strings.Contains(c, " - ") {
			score += 300
		}
		words := strings.Fields(c)
		score += len(words)
		// Light penalty for nav-heavy prefixes.
		low := strings.ToLower(c)
		for _, junk := range []string{"skip to content", "open menu", "close menu", "cookie"} {
			if strings.Contains(low, junk) {
				score -= 80
			}
		}
		if score > bestScore {
			bestScore = score
			best = c
		}
	}
	return best
}

// pickProseWindow trims to maxRunes, preferring a slice that starts near
// product-language rather than pure nav chrome.
func pickProseWindow(text string, maxRunes int) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return text
	}

	low := strings.ToLower(text)
	markers := []string{
		" is an ", " is a ", " we help ", " we build ", " platform ",
		" software ", " solution", " delivers ", " empower", " specialize",
		" ai-powered", " b2b ", " for businesses", " for enterprises",
	}
	start := 0
	for _, m := range markers {
		i := strings.Index(low, m)
		if i < 0 {
			continue
		}
		// Walk back up to ~100 runes for a cleaner sentence start.
		rs := []rune(text[:i])
		back := 0
		if len(rs) > 100 {
			back = len(rs) - 100
		}
		for j := len(rs) - 1; j >= back; j-- {
			if rs[j] == '.' || rs[j] == '!' || rs[j] == '?' {
				back = j + 1
				break
			}
		}
		for back < len(rs) && (rs[back] == ' ' || rs[back] == '\t') {
			back++
		}
		start = back
		break
	}

	end := start + maxRunes
	if end > len(runes) {
		end = len(runes)
		if end-start < maxRunes/2 && start > 0 {
			// Marker was late; fall back to head of page.
			start = 0
			end = maxRunes
			if end > len(runes) {
				end = len(runes)
			}
		}
	}
	return strings.TrimSpace(string(runes[start:end]))
}

var reLooseTag = regexp.MustCompile(`<[^>]*>?`)

func cleanAbout(s string) string {
	s = strings.TrimSpace(s)
	// Drop any leftover/truncated HTML tags (body may be cut mid-tag by LimitReader).
	s = reLooseTag.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = strings.ReplaceAll(s, "&#39;", "'")
	s = reWS.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// EnrichAbout fills Input.Description from domain homepage when empty/thin.
func EnrichAbout(ctx context.Context, in *Input) {
	if in == nil {
		return
	}
	// Already rich enough that a homepage fetch is unlikely to help.
	if utf8.RuneCountInString(strings.TrimSpace(in.Description)) >= 400 {
		return
	}
	// Prefer domain field; fall back to source URL host.
	dom := in.Domain
	if dom == "" {
		dom = NormalizeDomain(in.SourceURL)
	}
	about := FetchAboutFromDomain(ctx, dom)
	if about == "" {
		return
	}
	cur := strings.TrimSpace(in.Description)
	// Upgrade empty, unusable, or clearly shorter descriptions.
	if !HasUsableAbout(cur) || utf8.RuneCountInString(about) > utf8.RuneCountInString(cur)+40 {
		in.Description = about
	}
}
