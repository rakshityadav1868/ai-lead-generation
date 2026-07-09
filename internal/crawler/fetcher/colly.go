package fetcher

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/chromedp"
	"github.com/gocolly/colly/v2"
	"github.com/gocolly/colly/v2/extensions"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/discovery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// CollyFetcher is the production Fetcher implementation, backed by Colly.
// It handles HTTP fetching, retry logic, rate limiting, redirect following,
// and body size enforcement.
type CollyFetcher struct {
	cfg       config.CrawlConfig
	collector *colly.Collector
	logger    *slog.Logger

	// depthMap tracks the crawl depth of each URL so we can populate
	// RawPage.Depth correctly.
	depthMap   map[string]int
	depthMapMu sync.RWMutex
}

// NewCollyFetcher creates a configured CollyFetcher ready to crawl.
func NewCollyFetcher(cfg config.CrawlConfig, logger *slog.Logger) (*CollyFetcher, error) {
	// Build collector options
	collectorOpts := []colly.CollectorOption{
		colly.Async(true),
		colly.MaxDepth(cfg.Profile.MaxDepth),
		colly.MaxBodySize(int(cfg.MaxBodySize)),
		colly.UserAgent(cfg.UserAgent),
	}
	if !cfg.RespectRobotsTxt {
		collectorOpts = append(collectorOpts, colly.IgnoreRobotsTxt())
	}

	c := colly.NewCollector(collectorOpts...)
	c.AllowURLRevisit = false

	// Allow both www and non-www variants of the start domain
	c.AllowURLRevisit = false // Colly enforces this internally

	// Random user agent rotation (harmless, adds robustness)
	extensions.RandomUserAgent(c)
	c.UserAgent = cfg.UserAgent // override back to ours after extension

	// Rate limiting
	if err := c.Limit(&colly.LimitRule{
		DomainGlob:  "*",
		Parallelism: cfg.MaxConcurrency,
		Delay:       cfg.CrawlDelay,
		RandomDelay: cfg.CrawlDelay / 2,
	}); err != nil {
		return nil, fmt.Errorf("colly limit rule: %w", err)
	}

	// Transport with timeout
	c.WithTransport(&http.Transport{
		ResponseHeaderTimeout: cfg.RequestTimeout,
	})
	c.SetRequestTimeout(cfg.RequestTimeout)

	// Set auth cookies if provided
	if len(cfg.AuthCookies) > 0 {
		if u, err := url.Parse(cfg.StartURL); err == nil {
			var collyCookies []*http.Cookie
			for name, val := range cfg.AuthCookies {
				collyCookies = append(collyCookies, &http.Cookie{
					Name:  name,
					Value: val,
					Path:  "/",
				})
			}
			c.SetCookies(u.String(), collyCookies)
		}
	}

	f := &CollyFetcher{
		cfg:       cfg,
		collector: c,
		logger:    logger,
		depthMap:  make(map[string]int),
	}

	return f, nil
}

// Crawl implements Fetcher. It registers Colly callbacks and begins visiting
// the provided seed URLs. Blocks until all URLs are visited or ctx is cancelled.
func (f *CollyFetcher) Crawl(ctx context.Context, seeds []string, onPage PageCallback) error {
	// Cancelled context check
	if err := ctx.Err(); err != nil {
		return err
	}

	// Trackers for pre-fetch budgets
	patternCounts := make(map[string]int)
	collectionCounts := make(map[string]int)
	legalCount := 0
	var countsMu sync.Mutex

	// Register response handler
	f.collector.OnResponse(func(r *colly.Response) {
		start := time.Now()

		// Check context before processing
		if ctx.Err() != nil {
			return
		}

		depth := f.getDepth(r.Request.URL.String())
		headers := make(map[string]string)
		if r.Headers != nil {
			for k, vals := range map[string][]string(*r.Headers) {
				if len(vals) > 0 {
					headers[k] = vals[0]
				}
			}
		}

		bodyBytes := r.Body
		if IsSPATemplate(string(bodyBytes)) {
			f.logger.Info("detected client-side rendered SPA, launching headless Chrome to render", "url", r.Request.URL.String())
			rendered, err := RenderURLWithChrome(ctx, r.Request.URL.String())
			if err != nil {
				f.logger.Warn("headless Chrome rendering failed, falling back to static HTML", "url", r.Request.URL.String(), "error", err)
			} else {
				bodyBytes = []byte(rendered)
			}
		}

		page := types.RawPage{
			URL:        r.Request.URL.String(),
			StatusCode: r.StatusCode,
			RawHTML:    bodyBytes,
			Headers:    headers,
			Depth:      depth,
		}

		f.logger.Info("page_fetched",
			"url", page.URL,
			"status_code", page.StatusCode,
			"depth", page.Depth,
			"bytes", len(page.RawHTML),
			"duration_ms", time.Since(start).Milliseconds(),
		)

		onPage(page)
	})

	// Error handler
	f.collector.OnError(func(r *colly.Response, err error) {
		f.logger.Warn("page_failed",
			"url", r.Request.URL.String(),
			"status_code", r.StatusCode,
			"error", err.Error(),
		)
	})

	// Request handler (for logging, setting auth headers, and pre-fetch aborting)
	f.collector.OnRequest(func(r *colly.Request) {
		if ctx.Err() != nil {
			r.Abort()
			return
		}

		urlStr := r.URL.String()
		path := strings.ToLower(r.URL.Path)

		countsMu.Lock()
		// 1. Enforce pattern limits
		for pattern, limit := range f.cfg.Profile.PatternLimits {
			if strings.HasPrefix(path, pattern) {
				if limit == 0 || patternCounts[pattern] >= limit {
					countsMu.Unlock()
					r.Abort()
					f.logger.Debug("prefetch_aborted_pattern_limit", "url", urlStr, "pattern", pattern)
					return
				}
			}
		}

		// 2. Enforce collection limits (representative sampling)
		colSegment := getCollectionSegment(urlStr)
		if colSegment != "" {
			if collectionCounts[colSegment] >= 4 {
				countsMu.Unlock()
				r.Abort()
				f.logger.Debug("prefetch_aborted_collection_limit", "url", urlStr, "collection", colSegment)
				return
			}
		}

		// 3. Enforce legal limits (max 2 legal/terms/privacy pages)
		pt := discovery.ClassifyPathType(path)
		isLegal := pt == types.PageTypeTerms || pt == types.PageTypePrivacy || strings.Contains(path, "/legal") || strings.Contains(path, "/license")
		if isLegal {
			if legalCount >= 2 {
				countsMu.Unlock()
				r.Abort()
				f.logger.Debug("prefetch_aborted_legal_limit", "url", urlStr)
				return
			}
		}

		// 4. Ignore utility pages completely
		if discovery.IsUtilityPath(path) {
			countsMu.Unlock()
			r.Abort()
			f.logger.Debug("prefetch_aborted_utility_page", "url", urlStr)
			return
		}

		// Approved - Reserve slots immediately inside the same transaction lock!
		for pattern := range f.cfg.Profile.PatternLimits {
			if strings.HasPrefix(path, pattern) {
				patternCounts[pattern]++
			}
		}
		if colSegment != "" {
			collectionCounts[colSegment]++
		}
		if isLegal {
			legalCount++
		}
		countsMu.Unlock()

		// Set custom auth headers
		for k, v := range f.cfg.AuthHeaders {
			r.Headers.Set(k, v)
		}
		f.logger.Debug("page_requesting", "url", urlStr)
	})

	// Visit all seeds
	for _, seed := range seeds {
		if ctx.Err() != nil {
			break
		}
		if err := f.collector.Visit(seed); err != nil {
			// Non-fatal: log and continue with other seeds
			f.logger.Debug("seed_visit_failed", "url", seed, "error", err)
		}
	}

	// Wait for all async requests to complete
	done := make(chan struct{})
	go func() {
		f.collector.Wait()
		close(done)
	}()

	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// AddURL adds a new URL to the Colly collector's queue.
func (f *CollyFetcher) AddURL(rawURL string, priority int) error {
	// Colly doesn't support native priority queuing, but since our Discoverer
	// handles priority assignment and we call AddURL in priority order from the
	// crawler loop, the effective ordering is maintained by the calling code.
	return f.collector.Visit(rawURL)
}

// SetDepthFor records the crawl depth for a URL.
func (f *CollyFetcher) SetDepthFor(rawURL string, depth int) {
	f.depthMapMu.Lock()
	defer f.depthMapMu.Unlock()
	f.depthMap[rawURL] = depth
}

func (f *CollyFetcher) getDepth(rawURL string) int {
	f.depthMapMu.RLock()
	defer f.depthMapMu.RUnlock()
	return f.depthMap[rawURL]
}

// retryableStatusCode returns true for HTTP status codes that warrant a retry.
func retryableStatusCode(code int) bool {
	switch code {
	case http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	}
	return false
}

// withRetry performs a GET request with exponential backoff retry on transient failures.
// This is used for sitemap and robots.txt fetching, not for Colly-managed pages.
func withRetry(
	ctx context.Context,
	do func() (*http.Response, error),
	maxAttempts int,
	baseDelay time.Duration,
) (*http.Response, error) {
	var lastErr error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		resp, err := do()
		if err == nil && !retryableStatusCode(resp.StatusCode) {
			return resp, nil
		}
		if err != nil {
			lastErr = err
		} else {
			// Drain and close before retry
			io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			lastErr = fmt.Errorf("http %d", resp.StatusCode)
		}
		if attempt < maxAttempts-1 {
			delay := baseDelay * time.Duration(1<<uint(attempt))
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	return nil, fmt.Errorf("max retries exceeded: %w", lastErr)
}

func getCollectionSegment(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	path := strings.Trim(u.Path, "/")
	parts := strings.Split(path, "/")
	if len(parts) >= 2 {
		parent := strings.ToLower(parts[0])
		switch parent {
		case "blog", "showcases", "showcase", "templates", "template", "tools", "tool",
			"gallery", "integrations", "integration", "customers", "customer", "docs",
			"case-studies", "case-study", "resources", "resource":
			return parent
		}
	}
	return ""
}

func IsSPATemplate(html string) bool {
	lower := strings.ToLower(html)
	if len(html) > 10000 {
		return false
	}
	hasRoot := strings.Contains(lower, `id="root"`) || strings.Contains(lower, `id="app"`) || strings.Contains(lower, `id="__next"`)
	hasScript := strings.Contains(lower, `<script`)
	return hasRoot && hasScript
}

func RenderURLWithChrome(ctx context.Context, targetURL string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(ctx,
		chromedp.NoSandbox,
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.DisableGPU,
		chromedp.Headless,
	)
	defer cancelAlloc()

	chromeCtx, cancelChrome := chromedp.NewContext(allocCtx)
	defer cancelChrome()

	var html string
	err := chromedp.Run(chromeCtx,
		chromedp.Navigate(targetURL),
		chromedp.Sleep(2*time.Second), // wait for dynamic components to mount
		chromedp.OuterHTML("html", &html),
	)
	if err != nil {
		return "", err
	}
	return html, nil
}
