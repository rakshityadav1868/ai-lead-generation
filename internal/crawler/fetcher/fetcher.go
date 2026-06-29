package fetcher

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// PageCallback is called by the Fetcher for every successfully fetched page.
// It is invoked synchronously in the fetcher's crawl loop.
type PageCallback func(page types.RawPage)

// Fetcher is the interface that wraps the HTTP crawling layer.
// The concrete implementation uses Colly, but any HTTP client can be
// substituted (e.g., a Playwright-backed fetcher for JS-heavy sites)
// without changing any other package.
type Fetcher interface {
	// Crawl begins crawling from the provided seed URLs, calling onPage for
	// every successfully fetched page. New URLs discovered during crawling
	// should be added via AddURL rather than re-entering through seeds.
	//
	// Crawl blocks until all queued URLs are visited or the context is cancelled.
	Crawl(ctx context.Context, seeds []string, onPage PageCallback) error

	// AddURL adds a new URL to the crawl queue at the given priority.
	// URLs with higher priority values are visited before lower-priority ones.
	// Safe to call from within a PageCallback.
	AddURL(rawURL string, priority int) error

	// SetDepthFor registers the crawl depth for a URL so the fetcher can
	// propagate depth to RawPage.Depth for downstream packages.
	SetDepthFor(rawURL string, depth int)
}
