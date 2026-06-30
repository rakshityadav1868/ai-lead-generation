// Package collector downloads and converts external web pages found via search
// results into Evidence records ready for the processor and research modules.
package collector

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/cleaner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/markdown"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/evidence"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/search"
)

const (
	fetchTimeout = 20 * time.Second
	maxBodyBytes = 1 * 1024 * 1024 // 1 MB per page
	maxMarkdown  = 8000             // chars — keeps LLM prompts manageable
	fetchUA      = "Mozilla/5.0 (compatible; MarketResearchBot/1.0)"
)

type robotsCacheEntry struct {
	disallowed []string
}

// Collector fetches external pages and converts them to Evidence records.
type Collector struct {
	httpClient   *http.Client
	cleaner      cleaner.Cleaner
	mdConverter  markdown.Converter
	targetDomain string
	maxPages     int

	robotsCache map[string]robotsCacheEntry
	robotsMu    sync.Mutex
}

// New creates a Collector. targetDomain is the company's own domain (never fetched).
func New(targetDomain string, maxPages int) (*Collector, error) {
	mdConv, err := markdown.New()
	if err != nil {
		return nil, fmt.Errorf("collector: init markdown converter: %w", err)
	}
	return &Collector{
		httpClient:   &http.Client{Timeout: fetchTimeout},
		cleaner:      cleaner.New(),
		mdConverter:  mdConv,
		targetDomain: evidence.ExtractDomain(targetDomain),
		maxPages:     maxPages,
		robotsCache:  make(map[string]robotsCacheEntry),
	}, nil
}

// SearchClient defines the interface for searching web pages, implemented by search.Client.
type SearchClient interface {
	Search(query string) ([]search.Result, error)
}

// Collect runs each search query, downloads the results, and returns Evidence
// records up to the maxPages budget.
// fetched = pages successfully downloaded; skipped = domain-blocked + errors.
func (c *Collector) Collect(
	ctx context.Context,
	searchClient SearchClient,
	queries []string,
	resultsPerQuery int,
) (pages []evidence.Evidence, fetched int, skipped int) {
	budget := c.maxPages
	visitedURLs := make(map[string]bool)
	skipReasons := map[string]int{
		"target company domain":    0,
		"duplicate URL":            0,
		"robots restriction":       0,
		"fetch failure":            0,
		"timeout":                  0,
		"unsupported content type": 0,
		"blacklist":                0,
		"redirect loop":            0,
	}

	totalURLsReturned := 0

	for _, query := range queries {
		if budget <= 0 {
			break
		}

		// 1. Log generated search query
		fmt.Printf("\nSearch Query: %q\n", query)
		fmt.Printf("↓\n")

		results, err := searchClient.Search(query)
		if err != nil {
			fmt.Printf("  Error running search: %v\n", err)
			skipped += resultsPerQuery
			continue
		}

		// 2. Log every URL returned
		fmt.Printf("URLs returned (%d):\n", len(results))
		for i, r := range results {
			fmt.Printf("  %d. %s\n", i+1, r.URL)
		}
		totalURLsReturned += len(results)

		cap := resultsPerQuery
		if cap > len(results) {
			cap = len(results)
		}

		fmt.Printf("\nProcessing URLs:\n")
		for _, r := range results[:cap] {
			if budget <= 0 {
				break
			}

			normURL := evidence.NormalizeURL(r.URL)

			// Check target company domain
			if c.isTargetDomain(r.URL) {
				fmt.Printf("  • %s -> REJECTED (Reason: target company domain)\n", r.URL)
				skipReasons["target company domain"]++
				skipped++
				continue
			}

			// Check duplicate URL
			if visitedURLs[normURL] {
				fmt.Printf("  • %s -> REJECTED (Reason: duplicate URL)\n", r.URL)
				skipReasons["duplicate URL"]++
				skipped++
				continue
			}
			visitedURLs[normURL] = true

			// Check blacklist
			if c.isBlacklisted(r.URL) {
				fmt.Printf("  • %s -> REJECTED (Reason: blacklist)\n", r.URL)
				skipReasons["blacklist"]++
				skipped++
				continue
			}

			// Check robots restriction
			if !c.isAllowedByRobots(ctx, r.URL) {
				fmt.Printf("  • %s -> REJECTED (Reason: robots restriction)\n", r.URL)
				skipReasons["robots restriction"]++
				skipped++
				continue
			}

			// 9. Ensure collector always attempts to fetch accepted URLs.
			fmt.Printf("  • %s -> ACCEPTED (Attempting to download...)\n", r.URL)

			ev, err := c.fetch(r.URL, r.Title, r.Snippet)
			if err != nil {
				reason := classifyFetchError(err)
				fmt.Printf("    -> REJECTED (Reason: %s | Error: %v)\n", reason, err)
				skipReasons[reason]++
				skipped++
				continue
			}

			pages = append(pages, *ev)
			fetched++
			budget--
			fmt.Printf("    -> DOWNLOADED SUCCESSFULLY (Title: %q, Length: %d chars)\n", ev.Title, len(ev.Markdown))

			// Add a short delay between requests to avoid rate limits
			time.Sleep(500 * time.Millisecond)
		}
	}

	// 4. Print diagnostic if every URL was skipped/rejected
	if fetched == 0 && totalURLsReturned > 0 {
		fmt.Printf("\n======================================================\n")
		fmt.Printf("DIAGNOSTIC: All search result URLs were skipped/rejected.\n")
		fmt.Printf("Summary of skip/rejection reasons:\n")
		for reason, count := range skipReasons {
			if count > 0 {
				fmt.Printf("  - %s: %d\n", reason, count)
			}
		}
		fmt.Printf("Please check your target domain configurations or network restrictions.\n")
		fmt.Printf("======================================================\n\n")
	}

	return pages, fetched, skipped
}

// fetch downloads a single URL and converts it to an Evidence record.
func (c *Collector) fetch(rawURL, title, snippet string) (*evidence.Evidence, error) {
	req, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("collector: build request for %s: %w", rawURL, err)
	}
	req.Header.Set("User-Agent", fetchUA)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.5")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("collector: fetch %s: %w", rawURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("collector: HTTP %d for %s", resp.StatusCode, rawURL)
	}

	ct := resp.Header.Get("Content-Type")
	if !strings.Contains(ct, "text/html") && !strings.Contains(ct, "text/plain") {
		return nil, fmt.Errorf("collector: non-HTML content-type %q for %s", ct, rawURL)
	}

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, fmt.Errorf("collector: read body %s: %w", rawURL, err)
	}

	// Clean HTML → Markdown.
	cleanResult, err := c.cleaner.Clean(string(bodyBytes))
	if err != nil {
		return nil, fmt.Errorf("collector: clean %s: %w", rawURL, err)
	}
	md, err := c.mdConverter.Convert(cleanResult.CleanedHTML)
	if err != nil {
		return nil, fmt.Errorf("collector: markdown convert %s: %w", rawURL, err)
	}

	// Cap markdown length.
	if len(md) > maxMarkdown {
		md = md[:maxMarkdown] + "\n\n[... content truncated ...]"
	}

	// Fallback title from first H1 in markdown.
	if title == "" {
		title = extractTitle(md)
	}

	domain := evidence.ExtractDomain(rawURL)

	return &evidence.Evidence{
		URL:         rawURL,
		Domain:      domain,
		Title:       title,
		Markdown:    md,
		Snippet:     snippet,
		SourceType:  evidence.InferSourceType(rawURL),
		RetrievedAt: time.Now().UTC(),
	}, nil
}

// isTargetDomain returns true if the URL belongs to the company's own domain.
func (c *Collector) isTargetDomain(rawURL string) bool {
	if c.targetDomain == "" {
		return false
	}
	return evidence.ExtractDomain(rawURL) == c.targetDomain
}

func (c *Collector) isBlacklisted(rawURL string) bool {
	domain := evidence.ExtractDomain(rawURL)
	blacklist := map[string]bool{
		"facebook.com":  true,
		"twitter.com":   true,
		"x.com":         true,
		"instagram.com": true,
		"youtube.com":   true,
		"pinterest.com": true,
		"tiktok.com":    true,
		"tumblr.com":    true,
	}
	return blacklist[domain]
}

func (c *Collector) isAllowedByRobots(ctx context.Context, targetURL string) bool {
	u, err := url.Parse(targetURL)
	if err != nil {
		return true
	}
	domain := strings.ToLower(u.Host)

	c.robotsMu.Lock()
	entry, exists := c.robotsCache[domain]
	c.robotsMu.Unlock()

	if exists {
		return c.matchesRobotsRules(u.Path, entry.disallowed)
	}

	// Fetch robots.txt with a short timeout.
	robotsURL := fmt.Sprintf("%s://%s/robots.txt", u.Scheme, u.Host)
	req, err := http.NewRequestWithContext(ctx, "GET", robotsURL, nil)
	if err != nil {
		return true
	}
	req.Header.Set("User-Agent", fetchUA)

	ctxLimit, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req = req.WithContext(ctxLimit)

	resp, err := c.httpClient.Do(req)
	var disallowed []string
	if err == nil {
		defer resp.Body.Close()
		if resp.StatusCode == 200 {
			bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
			lines := strings.Split(string(bodyBytes), "\n")
			currentAgentApplies := false
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "#") {
					continue
				}
				if strings.HasPrefix(strings.ToLower(line), "user-agent:") {
					agent := strings.ToLower(strings.TrimSpace(line[len("user-agent:"):]))
					currentAgentApplies = agent == "*" || strings.Contains(strings.ToLower(fetchUA), agent)
				} else if currentAgentApplies && strings.HasPrefix(strings.ToLower(line), "disallow:") {
					path := strings.TrimSpace(line[len("disallow:"):])
					if path != "" {
						disallowed = append(disallowed, path)
					}
				}
			}
		}
	}

	c.robotsMu.Lock()
	c.robotsCache[domain] = robotsCacheEntry{disallowed: disallowed}
	c.robotsMu.Unlock()

	return c.matchesRobotsRules(u.Path, disallowed)
}

func (c *Collector) matchesRobotsRules(path string, disallowed []string) bool {
	for _, prefix := range disallowed {
		if prefix == "/" || strings.HasPrefix(path, prefix) {
			return false
		}
	}
	return true
}

func classifyFetchError(err error) string {
	errStr := err.Error()
	if strings.Contains(errStr, "timeout") || strings.Contains(errStr, "deadline exceeded") {
		return "timeout"
	}
	if strings.Contains(errStr, "stopped after 10 redirects") {
		return "redirect loop"
	}
	return "fetch failure"
}

// extractTitle finds the first H1 heading in markdown as a fallback title.
func extractTitle(md string) string {
	for _, line := range strings.Split(md, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "# ") {
			return strings.TrimPrefix(line, "# ")
		}
	}
	return ""
}
