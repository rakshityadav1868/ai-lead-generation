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
// Below this we refuse domain-name guessing and store "not classified".
const MinAboutRunes = 80

// HasUsableAbout reports whether description is rich enough to classify buyers.
func HasUsableAbout(desc string) bool {
	d := strings.TrimSpace(desc)
	if d == "" {
		return false
	}
	// Reject pure domain-ish fluff.
	low := strings.ToLower(d)
	if strings.HasPrefix(low, "http") && utf8.RuneCountInString(d) < MinAboutRunes {
		return false
	}
	return utf8.RuneCountInString(d) >= MinAboutRunes
}

var (
	reMetaDesc = regexp.MustCompile(`(?is)<meta[^>]+(?:name|property)\s*=\s*["'](?:description|og:description|twitter:description)["'][^>]*content\s*=\s*["']([^"']+)["']`)
	reMetaDesc2 = regexp.MustCompile(`(?is)<meta[^>]+content\s*=\s*["']([^"']+)["'][^>]*(?:name|property)\s*=\s*["'](?:description|og:description|twitter:description)["']`)
	reTitle    = regexp.MustCompile(`(?is)<title[^>]*>([^<]+)</title>`)
	reTags     = regexp.MustCompile(`(?s)<[^>]+>`)
	reWS       = regexp.MustCompile(`\s+`)
)

// FetchAboutFromDomain best-effort loads homepage meta description for a domain.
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
				if about := extractAboutFromHTML(string(body)); HasUsableAbout(about) {
					return about
				}
				// Accept slightly shorter meta (40+) if full MinAbout not met.
				if about := extractAboutFromHTML(string(body)); utf8.RuneCountInString(about) >= 40 {
					return about
				}
			}
		}
	}
	return ""
}

func extractAboutFromHTML(html string) string {
	if html == "" {
		return ""
	}
	// Prefer meta descriptions (closest to "About" without full crawl).
	if m := reMetaDesc.FindStringSubmatch(html); len(m) > 1 {
		if s := cleanAbout(m[1]); HasUsableAbout(s) {
			return s
		}
		if s := cleanAbout(m[1]); s != "" {
			// shorter meta still better than nothing if >= 40 runes for partial
			if utf8.RuneCountInString(s) >= 40 {
				return s
			}
		}
	}
	if m := reMetaDesc2.FindStringSubmatch(html); len(m) > 1 {
		if s := cleanAbout(m[1]); utf8.RuneCountInString(s) >= 40 {
			return s
		}
	}
	// Fall back: strip tags, take first substantial paragraph-like chunk.
	text := reTags.ReplaceAllString(html, " ")
	text = cleanAbout(text)
	if text == "" {
		return ""
	}
	// Prefer a chunk after title-looking noise.
	if utf8.RuneCountInString(text) > MaxDescriptionRunes {
		runes := []rune(text)
		text = string(runes[:MaxDescriptionRunes])
	}
	if utf8.RuneCountInString(text) >= 40 {
		return text
	}
	if m := reTitle.FindStringSubmatch(html); len(m) > 1 {
		return cleanAbout(m[1])
	}
	return ""
}

func cleanAbout(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = strings.ReplaceAll(s, "&#39;", "'")
	s = reWS.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// EnrichAbout fills Input.Description from domain homepage when empty.
func EnrichAbout(ctx context.Context, in *Input) {
	if in == nil || HasUsableAbout(in.Description) {
		return
	}
	// Prefer domain field; fall back to source URL host.
	dom := in.Domain
	if dom == "" {
		dom = NormalizeDomain(in.SourceURL)
	}
	if about := FetchAboutFromDomain(ctx, dom); about != "" {
		in.Description = about
	}
}
