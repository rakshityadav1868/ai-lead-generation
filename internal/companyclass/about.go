package companyclass

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// MinAboutRunes is the minimum usable About text for LLM classification.
// Real marketing taglines are often 50–80 chars (og:description). Below this we
// refuse domain-name guessing and store "not classified".
const MinAboutRunes = 50

// MinAboutWords rejects very short token bags that are not prose.
const MinAboutWords = 6

// aboutHTTPTimeout is the per-request deadline for homepage / LinkedIn fetches.
// JS-heavy and slow SaaS sites routinely exceed 6s.
const aboutHTTPTimeout = 14 * time.Second

// aboutMaxAttempts is how many times we retry a single URL on transient failure.
const aboutMaxAttempts = 2

// permanentAboutCache stores successful About text by company_id for the
// process lifetime. DB-backed registry (raw_description) is the cross-process
// permanent store; this avoids re-scraping within a run and across runs in the
// same process.
var permanentAboutCache sync.Map // company_id → about string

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
	// LinkedIn company About section (public HTML / SSR fragments).
	reLIAbout = regexp.MustCompile(`(?is)(?:data-test-id=["']about-us["'][^>]*>|class=["'][^"']*about-us[^"']*["'][^>]*>|"description"\s*:\s*")([^"<]{40,800})`)
	// DuckDuckGo / lite SERP snippets.
	reDDGSnippet = regexp.MustCompile(`(?is)class=["'][^"']*result__snippet[^"']*["'][^>]*>([^<]{30,300})`)
	reYahooAbs   = regexp.MustCompile(`(?is)class=["'][^"']*(?:fc-falcon|compText|s-desc)[^"']*["'][^>]*>([^<]{30,300})`)
)

// FetchAboutFromDomain best-effort loads homepage about text for a domain.
// Used only when Clay/LinkedIn about is empty. Never invents text from the domain string alone.
// Resolves link shorteners (plm.to, bit.ly, hubs.ly, …) to the real host before scrape.
func FetchAboutFromDomain(ctx context.Context, domain string) string {
	domain = ResolveScrapableDomain(ctx, domain)
	if domain == "" || strings.Contains(domain, "linkedin.com") {
		return ""
	}
	return fetchAboutFromResolvedDomain(ctx, domain)
}

func fetchAboutFromResolvedDomain(ctx context.Context, domain string) string {
	client := aboutHTTPClient()
	paths := []string{"/", "/about", "/about-us", "/company"}
	hosts := []string{domain, "www." + domain}
	var bestPartial string
	for _, host := range hosts {
		for _, scheme := range []string{"https", "http"} {
			for _, path := range paths {
				about := fetchURLAbout(ctx, client, scheme+"://"+host+path)
				if HasUsableAbout(about) {
					if utf8.RuneCountInString(about) >= 80 {
						return about
					}
					if bestPartial == "" || utf8.RuneCountInString(about) > utf8.RuneCountInString(bestPartial) {
						bestPartial = about
					}
					continue
				}
				if n := utf8.RuneCountInString(about); n >= 40 && n > utf8.RuneCountInString(bestPartial) {
					bestPartial = about
				}
			}
		}
	}
	return bestPartial
}

func aboutHTTPClient() *http.Client {
	return &http.Client{
		Timeout: aboutHTTPTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 8 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
}

// fetchURLAbout GETs a URL (with retry) and extracts About from HTML.
func fetchURLAbout(ctx context.Context, client *http.Client, rawURL string) string {
	if client == nil {
		client = aboutHTTPClient()
	}
	var best string
	for attempt := 0; attempt < aboutMaxAttempts; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return best
			case <-time.After(time.Duration(attempt) * 400 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
		req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 250_000))
		resp.Body.Close()
		if resp.StatusCode >= 400 {
			continue
		}
		about := extractAboutFromHTML(string(body))
		if HasUsableAbout(about) {
			return about
		}
		if utf8.RuneCountInString(about) > utf8.RuneCountInString(best) {
			best = about
		}
	}
	return best
}

// ResolveScrapableDomain returns a real company host for homepage scrape.
// Follows link-shortener redirects (plm.to, bit.ly, hubs.ly, …) to the final host.
// Empty when no usable non-junk domain can be resolved.
func ResolveScrapableDomain(ctx context.Context, raw string) string {
	if d := NormalizeDomain(raw); d != "" {
		return d
	}
	host := hostFromRaw(raw)
	if host == "" {
		return ""
	}
	// Shortener / tracker → follow redirects to the real company site.
	if IsJunkDomain(host) || looksLikeShortenerHost(host) {
		if final := followRedirectHost(ctx, raw); final != "" {
			return final
		}
		return ""
	}
	return host
}

// hostFromRaw extracts hostname without rejecting junk domains.
func hostFromRaw(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

// looksLikeShortenerHost catches link shorteners not in the static junk map
// (e.g. plm.to, custom brand shorteners with short TLD-like hosts).
func looksLikeShortenerHost(host string) bool {
	host = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "www.")
	if host == "" || IsJunkDomain(host) {
		return IsJunkDomain(host)
	}
	// Known brand / marketing shorteners.
	switch host {
	case "plm.to", "hubs.ly", "lnkd.in", "bit.ly", "t.co", "goo.gl",
		"ow.ly", "buff.ly", "rebrand.ly", "cutt.ly", "rb.gy", "tinyurl.com":
		return true
	}
	// Very short host labels often used as vanity shorteners (xx.to, ab.ly).
	parts := strings.Split(host, ".")
	if len(parts) == 2 && len(parts[0]) <= 4 && len(parts[1]) <= 3 {
		// Exclude common real company TLDs with short names (openai.com is 6).
		if parts[1] == "to" || parts[1] == "ly" || parts[1] == "gl" || parts[1] == "gd" {
			return true
		}
	}
	return false
}

// followRedirectHost issues a GET and returns the final non-junk host.
func followRedirectHost(ctx context.Context, raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	client := &http.Client{
		Timeout: aboutHTTPTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ScoutAbout/1.0)")
	req.Header.Set("Accept", "text/html,*/*")
	resp, err := client.Do(req)
	if err != nil {
		// Some shorteners block GET body but still redirect; try HEAD.
		req2, err2 := http.NewRequestWithContext(ctx, http.MethodHead, raw, nil)
		if err2 != nil {
			return ""
		}
		req2.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ScoutAbout/1.0)")
		resp, err = client.Do(req2)
		if err != nil {
			return ""
		}
	}
	defer resp.Body.Close()
	final := ""
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String()
	}
	if loc := resp.Header.Get("Location"); final == "" && loc != "" {
		final = loc
	}
	if d := NormalizeDomain(final); d != "" {
		return d
	}
	// Last-resort: parse host even if intermediate is still junk.
	if h := hostFromRaw(final); h != "" && !IsJunkDomain(h) && !looksLikeShortenerHost(h) {
		return h
	}
	return ""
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

	// LinkedIn-style About fragments.
	if m := reLIAbout.FindStringSubmatch(html); len(m) > 1 {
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

// FetchAboutFromLinkedInCompany best-effort scrapes a LinkedIn company page About.
// Used when the company has no website / domain scrape failed.
func FetchAboutFromLinkedInCompany(ctx context.Context, companyLinkedInURL string) string {
	raw := strings.TrimSpace(companyLinkedInURL)
	if raw == "" || !strings.Contains(strings.ToLower(raw), "linkedin.com/company/") {
		return ""
	}
	// Prefer public /about path; fall back to main company page.
	base := strings.TrimRight(raw, "/")
	// Drop query/fragment noise.
	if i := strings.IndexAny(base, "?#"); i >= 0 {
		base = base[:i]
	}
	urls := []string{base + "/about/", base + "/about", base}
	client := aboutHTTPClient()
	var best string
	for _, u := range urls {
		about := fetchURLAbout(ctx, client, u)
		if HasUsableAbout(about) {
			return about
		}
		if utf8.RuneCountInString(about) > utf8.RuneCountInString(best) {
			best = about
		}
	}
	return best
}

// FetchAboutFromSearchSnippet searches "<company> what they do" and concatenates
// SERP snippets when homepage / LinkedIn return empty (JS-only / blocked sites).
func FetchAboutFromSearchSnippet(ctx context.Context, companyName, domain string) string {
	name := strings.TrimSpace(companyName)
	if name == "" && domain == "" {
		return ""
	}
	queries := make([]string, 0, 3)
	if name != "" {
		queries = append(queries, `"`+name+`" what they do`)
		queries = append(queries, name+" company about")
	}
	if domain != "" {
		queries = append(queries, domain+" company")
	}
	var parts []string
	seen := map[string]bool{}
	for _, q := range queries {
		snips := searchSnippets(ctx, q, 4)
		for _, s := range snips {
			s = cleanAbout(s)
			if s == "" || looksLikeCSSOrJunkAbout(s) {
				continue
			}
			key := strings.ToLower(s)
			if seen[key] {
				continue
			}
			seen[key] = true
			parts = append(parts, s)
			if utf8.RuneCountInString(strings.Join(parts, " ")) >= 200 {
				break
			}
		}
		if HasUsableAbout(strings.Join(parts, " ")) {
			break
		}
	}
	joined := cleanAbout(strings.Join(parts, " "))
	if utf8.RuneCountInString(joined) > MaxDescriptionRunes {
		joined = string([]rune(joined)[:MaxDescriptionRunes])
	}
	if HasUsableAbout(joined) {
		return joined
	}
	if utf8.RuneCountInString(joined) >= 40 {
		return joined
	}
	return ""
}

func searchSnippets(ctx context.Context, query string, max int) []string {
	if max <= 0 {
		max = 3
	}
	// DuckDuckGo HTML (no JS).
	if snips := fetchSERPSnippets(ctx, "https://html.duckduckgo.com/html/?q="+url.QueryEscape(query), reDDGSnippet, max); len(snips) > 0 {
		return snips
	}
	// Yahoo fallback.
	return fetchSERPSnippets(ctx, "https://search.yahoo.com/search?p="+url.QueryEscape(query), reYahooAbs, max)
}

func fetchSERPSnippets(ctx context.Context, endpoint string, re *regexp.Regexp, max int) []string {
	client := aboutHTTPClient()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 400_000))
	matches := re.FindAllStringSubmatch(string(body), max*2)
	var out []string
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		s := cleanAbout(m[1])
		if s == "" {
			continue
		}
		out = append(out, s)
		if len(out) >= max {
			break
		}
	}
	return out
}

// CachedAbout returns a permanently cached About for company_id, if any.
func CachedAbout(companyID string) (string, bool) {
	id := strings.TrimSpace(companyID)
	if id == "" {
		return "", false
	}
	v, ok := permanentAboutCache.Load(id)
	if !ok {
		return "", false
	}
	s, _ := v.(string)
	s = strings.TrimSpace(s)
	if !HasUsableAbout(s) {
		return "", false
	}
	return s, true
}

// StoreCachedAbout permanently remembers a successful About for company_id
// (process memory). Callers should also persist to company_registry.
func StoreCachedAbout(companyID, about string) {
	id := strings.TrimSpace(companyID)
	about = strings.TrimSpace(about)
	if id == "" || !HasUsableAbout(about) {
		return
	}
	permanentAboutCache.Store(id, about)
}

// SeedCachedAbouts bulk-loads About texts (e.g. from company_registry) into
// the process cache. Empty / unusable values are skipped.
func SeedCachedAbouts(m map[string]string) {
	for id, about := range m {
		StoreCachedAbout(id, about)
	}
}

// EnrichAbout fills Input.Description from domain homepage, LinkedIn company
// About, or a search-snippet fallback when empty/thin. Successful results are
// stored in the permanent company_id cache.
func EnrichAbout(ctx context.Context, in *Input) {
	if in == nil {
		return
	}
	// Already rich enough that a homepage fetch is unlikely to help.
	if utf8.RuneCountInString(strings.TrimSpace(in.Description)) >= 400 {
		if in.CompanyID != "" && HasUsableAbout(in.Description) {
			StoreCachedAbout(in.CompanyID, in.Description)
		}
		return
	}

	// Permanent cache hit — never re-scrape.
	if in.CompanyID != "" {
		if cached, ok := CachedAbout(in.CompanyID); ok {
			cur := strings.TrimSpace(in.Description)
			if !HasUsableAbout(cur) || utf8.RuneCountInString(cached) > utf8.RuneCountInString(cur)+40 {
				in.Description = cached
			}
			return
		}
	}

	// Prefer domain field; fall back to source URL host.
	dom := in.Domain
	if dom == "" {
		dom = hostFromRaw(in.SourceURL)
		if strings.Contains(dom, "linkedin.com") {
			dom = ""
		}
	}
	// Resolve shorteners before scrape.
	resolved := ResolveScrapableDomain(ctx, firstNonEmpty(in.Domain, hostFromRaw(in.SourceURL)))
	if resolved != "" {
		dom = resolved
	}

	about := ""
	if dom != "" {
		about = fetchAboutFromResolvedDomain(ctx, dom)
	}

	// No website / empty scrape → LinkedIn company About section.
	if !HasUsableAbout(about) {
		li := strings.TrimSpace(in.SourceURL)
		if strings.Contains(strings.ToLower(li), "linkedin.com/company/") {
			if liAbout := FetchAboutFromLinkedInCompany(ctx, li); HasUsableAbout(liAbout) ||
				utf8.RuneCountInString(liAbout) > utf8.RuneCountInString(about) {
				about = liAbout
			}
		}
	}

	// JS-only / blocked / empty homepage → search snippet fallback.
	if !HasUsableAbout(about) {
		if snip := FetchAboutFromSearchSnippet(ctx, in.Name, firstNonEmpty(dom, in.Domain)); snip != "" {
			if !HasUsableAbout(about) || utf8.RuneCountInString(snip) > utf8.RuneCountInString(about)+20 {
				about = snip
			}
		}
	}

	if about == "" {
		return
	}
	cur := strings.TrimSpace(in.Description)
	// Upgrade empty, unusable, or clearly shorter descriptions.
	if !HasUsableAbout(cur) || utf8.RuneCountInString(about) > utf8.RuneCountInString(cur)+40 {
		in.Description = about
	}
	if in.CompanyID != "" && HasUsableAbout(in.Description) {
		StoreCachedAbout(in.CompanyID, in.Description)
	}
	// Prefer storing resolved domain for future registry upserts.
	if resolved != "" && (in.Domain == "" || IsJunkDomain(hostFromRaw(in.Domain))) {
		in.Domain = resolved
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
