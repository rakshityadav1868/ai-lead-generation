// Package loader handles loading, filtering, ranking, batching, and token
// budgeting of crawled pages before they enter the extraction pipeline.
package loader

import (
	"strings"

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
	// CachedCleanedMarkdown stores the cleaned page content to avoid repeated cleanups.
	CachedCleanedMarkdown string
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
	if page.CachedCleanedMarkdown != "" {
		return page.CachedCleanedMarkdown
	}
	var raw string
	if page.Result.Markdown != "" {
		raw = page.Result.Markdown
	} else {
		raw = page.Result.CleanedHTML
	}
	page.CachedCleanedMarkdown = cleanMarkdown(raw)
	return page.CachedCleanedMarkdown
}

func cleanMarkdown(md string) string {
	lines := strings.Split(md, "\n")
	var cleaned []string

	seenLines := make(map[string]bool)
	tableRowCount := 0
	inTable := false

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			cleaned = append(cleaned, "")
			continue
		}

		// 1. Skip duplicate lines/paragraphs to avoid duplicate content (only for long lines)
		if len(trimmed) > 15 {
			lower := strings.ToLower(trimmed)
			if seenLines[lower] {
				continue
			}
			seenLines[lower] = true
		}

		// 2. Filter cookie banners / consent popups & copyright footers
		lowerTrimmed := strings.ToLower(trimmed)
		if strings.Contains(lowerTrimmed, "cookie policy") ||
			strings.Contains(lowerTrimmed, "we use cookies") ||
			strings.Contains(lowerTrimmed, "accept cookies") ||
			strings.Contains(lowerTrimmed, "privacy preference center") ||
			strings.Contains(lowerTrimmed, "consent settings") ||
			strings.Contains(lowerTrimmed, "all rights reserved") ||
			strings.Contains(lowerTrimmed, "copyright ©") {
			continue
		}

		// 3. Skip header/footer navigation lists.
		// A line containing 4+ links is usually a menu/footer navigation.
		if strings.Count(trimmed, "](") >= 4 {
			continue
		}

		// 4. Trim long tables
		if strings.Count(trimmed, "|") >= 3 {
			if !inTable {
				inTable = true
				tableRowCount = 0
			}
			tableRowCount++
			if tableRowCount > 8 {
				continue
			}
		} else {
			inTable = false
		}

		cleaned = append(cleaned, line)
	}

	result := strings.Join(cleaned, "\n")
	for strings.Contains(result, "\n\n\n") {
		result = strings.ReplaceAll(result, "\n\n\n", "\n\n")
	}

	return strings.TrimSpace(result)
}

// FilterPages filters RankedPages by target PageTypes.
// If no pages match the targetTypes, it falls back to pages containing the homepage.
// If no homepage is present, it falls back to the original list of pages (highest-ranked).
func FilterPages(pages []RankedPage, targetTypes []types.PageType) []RankedPage {
	if len(targetTypes) == 0 {
		return pages
	}
	targetSet := make(map[types.PageType]bool, len(targetTypes))
	for _, t := range targetTypes {
		targetSet[t] = true
	}
	var result []RankedPage
	for _, p := range pages {
		if targetSet[p.Result.PageType] {
			result = append(result, p)
		}
	}
	// Fallback 1: Homepage
	if len(result) == 0 {
		for _, p := range pages {
			if p.Result.PageType == types.PageTypeHomepage {
				result = append(result, p)
				break
			}
		}
	}
	// Fallback 2: highest-ranked pages (if result is still empty, return all input pages)
	if len(result) == 0 {
		return pages
	}
	return result
}
