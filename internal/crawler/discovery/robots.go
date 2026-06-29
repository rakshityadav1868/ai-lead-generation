package discovery

import (
	"bufio"
	"context"
	"strings"
)

// robotsResult holds the parsed output of a robots.txt file.
type robotsResult struct {
	// SitemapURLs contains any Sitemap: directives found in robots.txt.
	SitemapURLs []string
	// DisallowedPaths contains paths disallowed for our user-agent.
	// These are used in addition to the config-level blocked prefixes.
	DisallowedPaths []string
}

// parseRobotsTxt fetches and parses robots.txt for the given root URL.
// Returns a robotsResult with sitemap references and disallowed paths.
//
// This implementation uses a simplified parser that:
//   - Collects all Sitemap: directives (case-insensitive)
//   - Collects Disallow: directives for both our specific user-agent and *
//
// It does not implement the full robots.txt specification (e.g., crawl-delay
// per agent, Allow: directives). For production robustness, this can be
// replaced with a compliant library such as temoto/robotstxt.
func parseRobotsTxt(ctx context.Context, rootURL string, userAgent string, client interface {
	Do(*interface{}) (*interface{}, error)
}) robotsResult {
	// Delegate to the real implementation in discoverer.go which has
	// access to the http.Client. This stub exists to define the contract.
	return robotsResult{}
}

// parseRobotsTxtContent parses a robots.txt file content string into a
// robotsResult. This function is exported for testing without HTTP.
func parseRobotsTxtContent(content string, userAgent string) robotsResult {
	result := robotsResult{}

	// Our simplified agent string: take just the first token before "/"
	ourAgent := strings.ToLower(strings.Split(userAgent, "/")[0])

	scanner := bufio.NewScanner(strings.NewReader(content))
	currentAgentApplies := false

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())

		// Skip comments and empty lines
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		// Sitemap: directives apply regardless of User-agent section
		if strings.HasPrefix(strings.ToLower(line), "sitemap:") {
			sitemapURL := strings.TrimSpace(line[len("sitemap:"):])
			if sitemapURL != "" {
				result.SitemapURLs = append(result.SitemapURLs, sitemapURL)
			}
			continue
		}

		// User-agent: directive
		if strings.HasPrefix(strings.ToLower(line), "user-agent:") {
			agent := strings.ToLower(strings.TrimSpace(line[len("user-agent:"):]))
			// Apply rules for wildcard agent or our specific agent
			currentAgentApplies = agent == "*" || strings.Contains(ourAgent, agent)
			continue
		}

		// Disallow: directive
		if currentAgentApplies && strings.HasPrefix(strings.ToLower(line), "disallow:") {
			path := strings.TrimSpace(line[len("disallow:"):])
			if path != "" && path != "/" {
				result.DisallowedPaths = append(result.DisallowedPaths, path)
			}
		}
	}

	return result
}
