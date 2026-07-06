package contacts

import (
	"context"
	"net/url"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// peoplePathKeywords mark website paths likely to name people.
var peoplePathKeywords = []string{
	"team", "about", "leadership", "people", "founders", "management", "company", "who-we-are",
}

// wellKnownPeoplePaths are probed when the homepage exposes no matching links.
var wellKnownPeoplePaths = []string{
	"/about", "/about-us", "/team", "/our-team", "/leadership", "/company",
}

// gatherPages fetches the homepage plus up to maxPages people-bearing pages
// from the company's own website (Tier-1 evidence). It is deterministic given
// identical fetch results: candidate order is homepage-link order, then
// well-known paths.
func gatherPages(ctx context.Context, fetcher gather.Fetcher, website string, maxPages int) []*gather.FetchedPage {
	if strings.TrimSpace(website) == "" || maxPages <= 0 {
		return nil
	}

	var pages []*gather.FetchedPage
	seen := make(map[string]bool)

	home, err := fetcher.Fetch(ctx, website)
	if err == nil && home != nil {
		pages = append(pages, home)
		seen[normalizeURL(home.URL)] = true
	}

	var candidates []string
	if home != nil {
		for _, link := range home.Links {
			if isPeoplePath(link) {
				candidates = append(candidates, link)
			}
		}
	}
	for _, p := range wellKnownPeoplePaths {
		if joined := joinPath(website, p); joined != "" {
			candidates = append(candidates, joined)
		}
	}

	for _, c := range candidates {
		if len(pages) >= maxPages {
			break
		}
		key := normalizeURL(c)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		page, err := fetcher.Fetch(ctx, c)
		if err != nil || page == nil || strings.TrimSpace(page.Markdown) == "" {
			continue
		}
		// The redirect target may collapse onto an already-fetched page.
		if finalKey := normalizeURL(page.URL); finalKey != key {
			if seen[finalKey] {
				continue
			}
			seen[finalKey] = true
		}
		pages = append(pages, page)
	}
	return pages
}

func isPeoplePath(link string) bool {
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	path := strings.ToLower(strings.Trim(u.Path, "/"))
	if path == "" {
		return false
	}
	for _, kw := range peoplePathKeywords {
		if strings.Contains(path, kw) {
			return true
		}
	}
	return false
}

func joinPath(website, p string) string {
	w := strings.TrimSpace(website)
	if w == "" {
		return ""
	}
	if !strings.HasPrefix(w, "http://") && !strings.HasPrefix(w, "https://") {
		w = "https://" + w
	}
	u, err := url.Parse(w)
	if err != nil {
		return ""
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + p
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func normalizeURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return strings.ToLower(strings.TrimSpace(raw))
	}
	u.Fragment = ""
	u.RawQuery = ""
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	path := strings.TrimSuffix(u.Path, "/")
	return host + path
}
