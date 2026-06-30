// Package loader handles loading, filtering, ranking, batching, and token
// budgeting of crawled pages before they enter the extraction pipeline.
package loader

import (
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// RankedPage wraps a CrawlResult with a computed priority rank and an
// estimated token cost for budget management.
type RankedPage struct {
	// Result is the original crawl result.
	Result types.CrawlResult
	// Rank is the computed priority (higher = process first).
	Rank int
	// EstimatedTokens is the approximate token count of the markdown content.
	EstimatedTokens int
}

// Load filters and sorts crawled pages from a CrawlSession. It removes failed
// pages and pages with no content, then ranks the remainder by importance.
func Load(session *types.CrawlSession) []RankedPage {
	if session == nil {
		return nil
	}

	// Filter to successful pages with content.
	var valid []types.CrawlResult
	for _, r := range session.Results {
		if r.Error != nil {
			continue
		}
		if r.Markdown == "" && r.CleanedHTML == "" {
			continue
		}
		valid = append(valid, r)
	}

	// Rank and estimate tokens.
	ranked := Rank(valid)
	return ranked
}

// PageContent returns the best available text content for a page, preferring
// Markdown over CleanedHTML.
func PageContent(page *RankedPage) string {
	if page.Result.Markdown != "" {
		return page.Result.Markdown
	}
	return page.Result.CleanedHTML
}
