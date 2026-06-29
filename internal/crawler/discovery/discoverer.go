package discovery

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// PrioritizedURL is a URL paired with its pre-assigned crawl priority score.
type PrioritizedURL struct {
	URL      string
	Priority int
}

// Discoverer manages the complete URL lifecycle for a single crawl session:
//   - Parsing sitemaps and robots.txt to seed the initial URL set
//   - Normalizing, deduplicating, and filtering discovered links
//   - Assigning priority scores based on the active CrawlProfile
//   - Maintaining the visited set to prevent duplicate fetches
//
// Discoverer is not safe for concurrent use from multiple goroutines.
// The crawl loop in crawler.go is single-threaded with respect to URL management.
type Discoverer struct {
	cfg        config.CrawlConfig
	baseURL    *url.URL
	httpClient *http.Client
	logger     *slog.Logger

	// visited tracks all URLs that have been enqueued (not just fetched).
	// Keyed on normalized URL string.
	visited   map[string]struct{}
	visitedMu sync.Mutex

	// extraBlockedPaths accumulates Disallow entries from robots.txt.
	extraBlockedPaths []string
}

// New creates a new Discoverer for the given configuration.
func New(cfg config.CrawlConfig, logger *slog.Logger) (*Discoverer, error) {
	base, err := url.Parse(cfg.StartURL)
	if err != nil {
		return nil, err
	}
	base.Fragment = ""
	base.RawQuery = ""
	base.Path = "/"

	return &Discoverer{
		cfg:     cfg,
		baseURL: base,
		httpClient: &http.Client{
			Timeout: cfg.RequestTimeout,
		},
		logger:  logger,
		visited: make(map[string]struct{}, 256),
	}, nil
}

// SeedURLs returns the initial set of PrioritizedURLs to begin crawling.
// It:
//  1. Fetches and parses robots.txt to collect sitemap hints and disallow paths
//  2. Fetches and parses all candidate sitemaps
//  3. Adds the root URL as a fallback
func (d *Discoverer) SeedURLs(ctx context.Context) ([]PrioritizedURL, error) {
	// Step 1: robots.txt
	robotsURL := strings.TrimRight(d.cfg.StartURL, "/") + "/robots.txt"
	robots := d.fetchRobots(ctx, robotsURL)
	d.extraBlockedPaths = append(d.extraBlockedPaths, robots.DisallowedPaths...)

	// Step 2: sitemaps
	candidates := sitemapCandidates(d.cfg.StartURL, robots.SitemapURLs)
	var sitemapURLs []string
	for _, candidate := range candidates {
		urls, err := parseSitemap(ctx, candidate, d.baseURL.Host, d.httpClient)
		if err != nil {
			d.logger.Debug("sitemap not found or unparseable", "url", candidate, "error", err)
			continue
		}
		d.logger.Info("sitemap_discovered", "url", candidate, "page_count", len(urls))
		sitemapURLs = append(sitemapURLs, urls...)
	}

	// Step 3: build priority list
	var seeds []PrioritizedURL

	// Always include root URL at highest priority
	rootNorm, err := normalizeURL(d.cfg.StartURL, d.baseURL, d.cfg.BlockedQueryParams)
	if err == nil {
		seeds = append(seeds, PrioritizedURL{URL: rootNorm, Priority: 1500})
		d.markVisited(rootNorm)
	}

	// Add sitemap URLs
	for _, raw := range sitemapURLs {
		norm, err := d.normalizeAndFilter(raw)
		if err != nil || norm == "" {
			continue
		}
		pageTypeScore := assignPriority(mustParseURL(norm).Path, d.cfg.Profile)
		sourceScore := 200 // SourceSitemap
		finalPriority := pageTypeScore + sourceScore
		seeds = append(seeds, PrioritizedURL{URL: norm, Priority: finalPriority})
		d.markVisited(norm)
	}

	return seeds, nil
}

// ProcessLinks takes a slice of raw link href values extracted from a page and
// returns a slice of PrioritizedURLs that should be added to the crawl queue.
// Links are normalized, filtered, and deduplicated against the visited set.
func (d *Discoverer) ProcessLinks(sourceURL string, links []types.InternalLink, source types.CrawlSource, depth int) []PrioritizedURL {
	var result []PrioritizedURL
	for _, link := range links {
		if IsUtilityLabel(link.AnchorText) {
			continue
		}
		norm, err := d.normalizeAndFilter(link.TargetURL)
		if err != nil || norm == "" {
			continue
		}
		if d.isVisited(norm) {
			continue
		}
		d.markVisited(norm)

		pageTypeScore := AssignPriorityWithLabel(mustParseURL(norm).Path, link.AnchorText, d.cfg.Profile)

		sourceScore := 100 // default internal link
		switch source {
		case types.SourceHomepageNavigation:
			sourceScore = 500
		case types.SourceSitemap:
			sourceScore = 200
		case types.SourceInternalLink:
			sourceScore = 100
		case types.SourceCollection:
			sourceScore = 50
		}

		depthPenalty := depth * 10
		finalPriority := pageTypeScore + sourceScore - depthPenalty

		result = append(result, PrioritizedURL{URL: norm, Priority: finalPriority})
	}
	return result
}

// NormalizeURL returns the canonical form of rawURL resolved against the base.
func (d *Discoverer) NormalizeURL(rawURL string) (string, error) {
	return normalizeURL(rawURL, d.baseURL, d.cfg.BlockedQueryParams)
}

// IsVisited reports whether a normalized URL has already been queued.
func (d *Discoverer) IsVisited(normalizedURL string) bool {
	return d.isVisited(normalizedURL)
}

// MarkVisited records a URL as visited.
func (d *Discoverer) MarkVisited(normalizedURL string) {
	d.markVisited(normalizedURL)
}

// --- internal helpers ---

// normalizeAndFilter normalizes a raw URL and returns "" if it should be skipped.
func (d *Discoverer) normalizeAndFilter(raw string) (string, error) {
	if raw == "" || raw == "#" || strings.HasPrefix(raw, "mailto:") ||
		strings.HasPrefix(raw, "tel:") || strings.HasPrefix(raw, "javascript:") {
		return "", nil
	}

	norm, err := normalizeURL(raw, d.baseURL, d.cfg.BlockedQueryParams)
	if err != nil {
		return "", err
	}

	parsed, err := url.Parse(norm)
	if err != nil {
		return "", err
	}

	// Scheme guard: only http and https
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", nil
	}

	// Domain guard
	if !isSameDomain(parsed, d.baseURL) {
		return "", nil
	}

	// Extension filter
	if isBlockedExtension(parsed.Path, d.cfg.BlockedExtensions) {
		return "", nil
	}

	// Path filter
	blockedPaths := append(d.cfg.BlockedPathPrefixes, d.extraBlockedPaths...)
	if isBlockedPath(parsed.Path, blockedPaths) {
		return "", nil
	}

	// Utility path filter
	if IsUtilityPath(parsed.Path) {
		return "", nil
	}

	// Infinite pagination risk
	if isInfinitePaginationRisk(norm) {
		return "", nil
	}

	return norm, nil
}

func (d *Discoverer) isVisited(norm string) bool {
	d.visitedMu.Lock()
	defer d.visitedMu.Unlock()
	_, ok := d.visited[norm]
	return ok
}

func (d *Discoverer) markVisited(norm string) {
	d.visitedMu.Lock()
	defer d.visitedMu.Unlock()
	d.visited[norm] = struct{}{}
}

// fetchRobots fetches and parses robots.txt, returning an empty result on failure.
func (d *Discoverer) fetchRobots(ctx context.Context, robotsURL string) robotsResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, robotsURL, nil)
	if err != nil {
		return robotsResult{}
	}
	req.Header.Set("User-Agent", d.cfg.UserAgent)

	resp, err := d.httpClient.Do(req)
	if err != nil {
		return robotsResult{}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return robotsResult{}
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024)) // 512 KB max
	if err != nil {
		return robotsResult{}
	}

	result := parseRobotsTxtContent(string(data), d.cfg.UserAgent)
	d.logger.Debug("robots_txt_parsed",
		"url", robotsURL,
		"sitemaps", len(result.SitemapURLs),
		"disallowed_paths", len(result.DisallowedPaths))
	return result
}

// mustParseURL panics if the URL cannot be parsed. Only used with already-normalized URLs.
func mustParseURL(u string) *url.URL {
	parsed, err := url.Parse(u)
	if err != nil {
		panic("mustParseURL: " + err.Error())
	}
	return parsed
}
