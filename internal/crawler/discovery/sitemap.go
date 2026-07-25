package discovery

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// sitemapURLSet represents the standard <urlset> element in a sitemap.xml file.
type sitemapURLSet struct {
	XMLName xml.Name     `xml:"urlset"`
	URLs    []sitemapLoc `xml:"url"`
}

type sitemapLoc struct {
	Loc        string `xml:"loc"`
	LastMod    string `xml:"lastmod"`
	ChangeFreq string `xml:"changefreq"`
	Priority   string `xml:"priority"`
}

// sitemapIndex represents the <sitemapindex> element used to reference
// multiple child sitemaps.
type sitemapIndex struct {
	XMLName  xml.Name       `xml:"sitemapindex"`
	Sitemaps []sitemapEntry `xml:"sitemap"`
}

type sitemapEntry struct {
	Loc     string `xml:"loc"`
	LastMod string `xml:"lastmod"`
}

// parseSitemap fetches and parses a sitemap URL (either a sitemap.xml or a
// sitemap index). Returns a flat list of page URLs found across all sitemaps.
//
// It handles:
//   - Standard <urlset> sitemaps
//   - <sitemapindex> files (one level of nesting only, to avoid infinite recursion)
//   - Text sitemaps (one URL per line)
func parseSitemap(ctx context.Context, sitemapURL string, baseHost string, client *http.Client) ([]string, error) {
	body, err := fetchRaw(ctx, sitemapURL, client)
	if err != nil {
		return nil, fmt.Errorf("sitemap fetch %s: %w", sitemapURL, err)
	}
	defer body.Close()

	data, err := io.ReadAll(io.LimitReader(body, 5*1024*1024)) // 5 MB max for sitemaps
	if err != nil {
		return nil, fmt.Errorf("sitemap read %s: %w", sitemapURL, err)
	}

	// Try parsing as sitemap index first
	var idx sitemapIndex
	if err := xml.Unmarshal(data, &idx); err == nil && len(idx.Sitemaps) > 0 {
		return parseSitemapIndex(ctx, idx, baseHost, client)
	}

	// Try parsing as standard urlset
	var urlSet sitemapURLSet
	if err := xml.Unmarshal(data, &urlSet); err == nil && len(urlSet.URLs) > 0 {
		return extractSitemapURLs(urlSet.URLs, baseHost), nil
	}

	// Fall back to treating it as a text sitemap (one URL per line)
	return parseTextSitemap(string(data), baseHost), nil
}

// parseSitemapIndex processes a sitemapindex, fetching each child sitemap.
// Only one level of nesting is followed to prevent infinite recursion.
func parseSitemapIndex(ctx context.Context, idx sitemapIndex, baseHost string, client *http.Client) ([]string, error) {
	var all []string
	for _, entry := range idx.Sitemaps {
		if entry.Loc == "" {
			continue
		}
		urls, err := parseSitemapChild(ctx, entry.Loc, baseHost, client)
		if err != nil {
			// Non-fatal: log and continue with other sitemaps
			continue
		}
		all = append(all, urls...)
	}
	return all, nil
}

// parseSitemapChild fetches and parses a single child sitemap (no recursion).
func parseSitemapChild(ctx context.Context, sitemapURL string, baseHost string, client *http.Client) ([]string, error) {
	body, err := fetchRaw(ctx, sitemapURL, client)
	if err != nil {
		return nil, err
	}
	defer body.Close()

	data, err := io.ReadAll(io.LimitReader(body, 5*1024*1024))
	if err != nil {
		return nil, err
	}

	var urlSet sitemapURLSet
	if err := xml.Unmarshal(data, &urlSet); err != nil {
		return nil, err
	}
	return extractSitemapURLs(urlSet.URLs, baseHost), nil
}

// extractSitemapURLs filters sitemap entries to only include URLs on the
// expected host.
func extractSitemapURLs(entries []sitemapLoc, baseHost string) []string {
	var out []string
	for _, entry := range entries {
		if entry.Loc == "" {
			continue
		}
		parsed, err := url.Parse(entry.Loc)
		if err != nil {
			continue
		}
		if !strings.EqualFold(strings.TrimPrefix(parsed.Host, "www."),
			strings.TrimPrefix(baseHost, "www.")) {
			continue
		}
		out = append(out, entry.Loc)
	}
	return out
}

// parseTextSitemap handles sitemaps that are plain text (one URL per line).
func parseTextSitemap(content string, baseHost string) []string {
	var out []string
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parsed, err := url.Parse(line)
		if err != nil {
			continue
		}
		if !strings.EqualFold(strings.TrimPrefix(parsed.Host, "www."),
			strings.TrimPrefix(baseHost, "www.")) {
			continue
		}
		out = append(out, line)
	}
	return out
}

// fetchRaw performs a simple GET request and returns the response body.
// The caller is responsible for closing the body.
func fetchRaw(ctx context.Context, targetURL string, client *http.Client) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, fmt.Errorf("not found: %s", targetURL)
	}
	return resp.Body, nil
}

// sitemapCandidates returns the list of sitemap URLs to try for a given root URL.
// It checks the standard location and any extras referenced in robots.txt.
func sitemapCandidates(rootURL string, robotsSitemaps []string) []string {
	candidates := []string{
		strings.TrimRight(rootURL, "/") + "/sitemap.xml",
		strings.TrimRight(rootURL, "/") + "/sitemap_index.xml",
	}
	for _, s := range robotsSitemaps {
		if s != "" {
			candidates = append(candidates, s)
		}
	}
	return dedupStrings(candidates)
}

// defaultHTTPClient returns an http.Client with a conservative timeout for
// sitemap and robots.txt fetching.
func defaultHTTPClient(userAgent string) *http.Client {
	return &http.Client{
		Timeout: 10 * time.Second,
	}
}

// dedupStrings removes duplicate strings while preserving order.
func dedupStrings(in []string) []string {
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if _, ok := seen[s]; !ok {
			seen[s] = struct{}{}
			out = append(out, s)
		}
	}
	return out
}
