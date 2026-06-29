package discovery

import (
	"testing"
)

func TestParseRobotsTxtContent(t *testing.T) {
	content := `# Robots.txt example
User-agent: *
Disallow: /blackhole/
Disallow: /checkout/
Disallow: /wp-admin/
Sitemap: https://example.com/sitemap.xml
Sitemap: https://example.com/sitemap-news.xml

User-agent: SpecificBot
Disallow: /private/
`

	result := parseRobotsTxtContent(content, "AILeadGenBot/1.0")
	if len(result.SitemapURLs) != 2 {
		t.Errorf("expected 2 sitemap URLs, got %d", len(result.SitemapURLs))
	}
	if result.SitemapURLs[0] != "https://example.com/sitemap.xml" {
		t.Errorf("unexpected sitemap: %s", result.SitemapURLs[0])
	}
	if len(result.DisallowedPaths) != 3 {
		t.Errorf("expected 3 disallowed paths, got %d: %v", len(result.DisallowedPaths), result.DisallowedPaths)
	}

	resultSpecific := parseRobotsTxtContent(content, "SpecificBot/1.0")
	if len(resultSpecific.DisallowedPaths) != 4 {
		t.Errorf("expected 4 disallowed paths for SpecificBot, got %d", len(resultSpecific.DisallowedPaths))
	}
}
