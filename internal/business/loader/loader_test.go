package loader

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

func TestLoader_Load(t *testing.T) {
	session := &types.CrawlSession{
		Results: []types.CrawlResult{
			{
				URL:        "https://example.com/failed",
				StatusCode: 500,
				Error:      &types.CrawlError{Type: types.ErrTypeHTTP, Message: "failed"},
			},
			{
				URL:        "https://example.com",
				StatusCode: 200,
				PageType:   types.PageTypeHomepage,
				Markdown:   "# Homepage\nWelcome to our company.",
				QualityMetrics: types.ContentQualityMetrics{
					WordCount:    100,
					HeadingCount: 1,
				},
				ImportanceScore: types.ImportanceScore{Score: 80},
			},
			{
				URL:        "https://example.com/pricing",
				StatusCode: 200,
				PageType:   types.PageTypePricing,
				Markdown:   "# Pricing\nCheck our rates.",
				QualityMetrics: types.ContentQualityMetrics{
					WordCount:    150,
					HeadingCount: 2,
				},
				ImportanceScore: types.ImportanceScore{Score: 100},
			},
		},
	}

	pages := Load(session)
	if len(pages) != 2 {
		t.Fatalf("expected 2 successful pages, got %d", len(pages))
	}

	// Verify pricing comes first (higher priority).
	if pages[0].Result.PageType != types.PageTypePricing {
		t.Errorf("expected highest ranked page to be pricing, got %s", pages[0].Result.PageType)
	}
}

func TestLoader_Batcher(t *testing.T) {
	pages := []RankedPage{
		{Result: types.CrawlResult{PageType: types.PageTypeHomepage}},
		{Result: types.CrawlResult{PageType: types.PageTypePricing}},
		{Result: types.CrawlResult{PageType: types.PageTypeFeatures}},
		{Result: types.CrawlResult{PageType: types.PageTypeBlog}},
		{Result: types.CrawlResult{PageType: types.PageTypeTerms}},
	}

	batches := CreateBatches(pages)
	if len(batches) != 4 {
		t.Fatalf("expected 4 batches, got %d", len(batches))
	}

	if batches[0].Label != "core" {
		t.Errorf("expected first batch to be core, got %s", batches[0].Label)
	}
	if len(batches[0].Pages) != 2 {
		t.Errorf("expected 2 pages in core batch, got %d", len(batches[0].Pages))
	}
}

func TestLoader_Budget(t *testing.T) {
	cb := NewContextBuilder(600) // Moderate budget to allow remaining > 500.

	pages := []RankedPage{
		{Result: types.CrawlResult{URL: "https://example.com/1", Markdown: "short"}, EstimatedTokens: 10},
		{Result: types.CrawlResult{URL: "https://example.com/2", Markdown: "medium"}, EstimatedTokens: 50},
		{Result: types.CrawlResult{URL: "https://example.com/3", Markdown: "too_large"}, EstimatedTokens: 1000},
	}

	selected := cb.SelectPages(pages)
	if len(selected) != 3 {
		t.Fatalf("expected selection containing the first two pages plus the chunked third page, got %d", len(selected))
	}

	chunks := cb.BuildChunks(selected)
	// Page 3 has 1000 tokens, should be chunked into pieces of size ~100 tokens (approx 400 chars).
	if len(chunks) < 3 {
		t.Errorf("expected multiple chunks due to page size, got %d", len(chunks))
	}
}
