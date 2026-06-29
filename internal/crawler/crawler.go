package crawler

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/cleaner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/discovery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/fetcher"
	crawlermarkdown "github.com/rakshityadav1868/ai-lead-generation/internal/crawler/markdown"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/manifest"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/storage"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// Crawler is the top-level interface exposed to the orchestrator.
// The orchestrator calls Crawl() once per website and receives a complete
// CrawlSession containing all page results, the link graph, and the manifest.
//
// The Crawler is the only interface the orchestrator ever calls.
// It never performs business reasoning, market analysis, or AI inference.
type Crawler interface {
	Crawl(ctx context.Context, cfg config.CrawlConfig) (*types.CrawlSession, error)
}

// Impl is the production implementation of Crawler. It wires all sub-packages
// together and orchestrates the crawl pipeline. All sub-packages are injected
// via their interfaces, making every component independently testable and
// swappable.
type Impl struct {
	store  storage.Store
	logger *slog.Logger
}

// New creates a new Crawler Impl with the given storage backend and logger.
func New(store storage.Store, logger *slog.Logger) *Impl {
	return &Impl{
		store:  store,
		logger: logger,
	}
}

// Crawl executes a complete crawl of the given URL using the provided profile.
// It follows the pipeline:
//
//	URL → Discovery (sitemap + links) → Fetcher (HTTP) → Parser → Cleaner → Markdown → Manifest → Storage
func (c *Impl) Crawl(ctx context.Context, cfg config.CrawlConfig) (*types.CrawlSession, error) {
	// Build and validate config
	cfg = cfg.WithDefaults()

	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("crawler: invalid config: %w", err)
	}

	c.logger.Info("crawl_started", "url", cfg.StartURL, "profile", cfg.Profile.Name)

	// --- Initialise sub-packages ---
	disc, err := discovery.New(cfg, c.logger)
	if err != nil {
		return nil, fmt.Errorf("crawler: init discoverer: %w", err)
	}

	fetch, err := fetcher.NewCollyFetcher(cfg, c.logger)
	if err != nil {
		return nil, fmt.Errorf("crawler: init fetcher: %w", err)
	}

	baseHost := extractHost(cfg.StartURL)
	parse := parser.New(cfg.Profile, baseHost)
	clean := cleaner.New()
	conv, err := crawlermarkdown.New()
	if err != nil {
		return nil, fmt.Errorf("crawler: init markdown converter: %w", err)
	}

	// --- Build session ---
	session := &types.CrawlSession{
		StartURL:  cfg.StartURL,
		Profile:   cfg.Profile.Name,
		StartedAt: time.Now().UTC(),
		Stats: types.CrawlStats{
			PageTypeBreakdown: make(map[types.PageType]int),
		},
	}

	sessionID, err := c.store.SaveSession(ctx, session)
	if err != nil {
		return nil, fmt.Errorf("crawler: save session: %w", err)
	}
	session.SessionID = sessionID

	// --- Extract homepage navigation URLs synchronously with credentials ---
	isNavigationURL := make(map[string]bool)
	navigationURLsPending := make(map[string]bool)
	homepageClient := &http.Client{
		Timeout: 10 * time.Second,
	}
	navReq, err := http.NewRequestWithContext(ctx, "GET", cfg.StartURL, nil)
	if err == nil {
		for k, v := range cfg.AuthHeaders {
			navReq.Header.Set(k, v)
		}
		if cfg.UserAgent != "" {
			navReq.Header.Set("User-Agent", cfg.UserAgent)
		} else {
			navReq.Header.Set("User-Agent", "AILeadGenBot/1.0")
		}
		for name, value := range cfg.AuthCookies {
			navReq.AddCookie(&http.Cookie{
				Name:  name,
				Value: value,
			})
		}
		navResp, navErr := homepageClient.Do(navReq)
		if navErr == nil && navResp.StatusCode == 200 {
			doc, docErr := goquery.NewDocumentFromReader(navResp.Body)
			navResp.Body.Close()
			if docErr == nil {
				baseHost := extractHost(cfg.StartURL)
				navURLs := parser.ExtractNavigationURLs(doc, cfg.StartURL, baseHost)
				for _, u := range navURLs {
					isNavigationURL[u] = true
					navigationURLsPending[u] = true
				}
				c.logger.Info("homepage_navigation_links_discovered", "count", len(navURLs))
			}
		}
	}

	// --- Seeding trackers ---
	patternVisitedCounts := make(map[string]int)
	collectionVisitedCounts := make(map[string]int) // For representative sampling of showcases/templates/blog
	coverageFetched := make(map[string]bool)
	requiredCategories := []string{
		"homepage",
		"pricing",
		"features",
		"about",
		"integrations",
		"customers",
		"security",
		"documentation",
		"blog",
	}
	var coverageScore float64
	var resultsMu sync.Mutex

	// --- Seed URLs from sitemap ---
	seeds, err := disc.SeedURLs(ctx)
	if err != nil {
		c.logger.Warn("sitemap_seed_failed", "error", err)
		// Non-fatal: fall through with root URL only
	}

	// Build active seeds list
	var activeSeeds []string
	activeSeeds = append(activeSeeds, cfg.StartURL)

	for u := range navigationURLsPending {
		activeSeeds = append(activeSeeds, u)
	}

	// Build priority queue for deferred links
	deferredQueue := discovery.NewURLQueue()

	for _, seed := range seeds {
		if seed.URL == cfg.StartURL || navigationURLsPending[seed.URL] {
			continue // Already in active seeds
		}
		if len(navigationURLsPending) == 0 {
			// Fallback: sitemap seeds go directly to active seeds
			activeSeeds = append(activeSeeds, seed.URL)
		} else {
			deferredQueue.Push(seed.URL, seed.Priority)
		}
	}

	var navigationComplete bool
	if len(navigationURLsPending) == 0 {
		navigationComplete = true
	}

	discoveredTotal := len(activeSeeds) + deferredQueue.Len()

	// --- Crawl loop ---
	var cancel context.CancelFunc
	if cfg.Profile.MaxDuration > 0 {
		ctx, cancel = context.WithTimeout(ctx, cfg.Profile.MaxDuration)
	} else {
		ctx, cancel = context.WithCancel(ctx)
	}
	defer cancel()

	var (
		results   []types.CrawlResult
		pageCount int
	)

	// We use a callback-based approach: the fetcher visits pages and calls
	// onPage synchronously for each result. New links discovered are added
	// to the fetcher's queue.
	onPage := func(raw types.RawPage) {
		resultsMu.Lock()
		defer resultsMu.Unlock()

		// Skip if this URL matches an already exceeded pattern limit
		if matchesPatternLimit(raw.URL, cfg.Profile.PatternLimits, patternVisitedCounts) {
			c.logger.Debug("skipping_fetch_pattern_limit_exceeded", "url", raw.URL)
			return
		}

		// Skip if collection limit is reached (representative sampling)
		if colSegment := getCollectionSegment(raw.URL); colSegment != "" {
			if collectionVisitedCounts[colSegment] >= 4 {
				c.logger.Debug("skipping_fetch_collection_limit_reached", "url", raw.URL, "collection", colSegment)
				return
			}
		}

		if pageCount >= cfg.Profile.MaxPages {
			return
		}
		pageCount++
		if pageCount >= cfg.Profile.MaxPages {
			cancel() // Stop Colly from fetching more pages
		}

		// Track pattern match count
		incrementPatternCount(raw.URL, cfg.Profile.PatternLimits, patternVisitedCounts)

		// Track collection visited count
		if colSegment := getCollectionSegment(raw.URL); colSegment != "" {
			collectionVisitedCounts[colSegment]++
		}

		// Remove from navigation pending
		if navigationURLsPending[raw.URL] {
			delete(navigationURLsPending, raw.URL)
			if len(navigationURLsPending) == 0 && !navigationComplete {
				navigationComplete = true
				c.logger.Info("homepage_navigation_crawling_completed", "releasing_deferred_count", deferredQueue.Len())
				// Release deferred queue to fetcher
				for deferredQueue.Len() > 0 {
					nextURL, ok := deferredQueue.Pop()
					if ok {
						_ = fetch.AddURL(nextURL, 0)
					}
				}
			}
		}

		// Parse
		parsed, err := parse.Parse(raw)
		if err != nil {
			c.logger.Warn("page_parse_failed", "url", raw.URL, "error", err)
			session.Stats.PagesFailed++
			failResult := types.CrawlResult{
				URL:            raw.URL,
				StatusCode:     raw.StatusCode,
				CrawlDepth:     raw.Depth,
				CrawlTimestamp: time.Now().UTC(),
				Error: &types.CrawlError{
					Type:    types.ErrTypeParse,
					Message: err.Error(),
				},
			}
			results = append(results, failResult)
			_ = c.store.SavePage(ctx, sessionID, &failResult)
			return
		}

		// Store raw HTML
		rawHTML := string(raw.RawHTML)

		// Clean
		cleanResult, err := clean.Clean(parsed.BodyHTML)
		if err != nil {
			c.logger.Warn("page_clean_failed", "url", raw.URL, "error", err)
		}

		// Convert to Markdown
		markdown := ""
		if cleanResult.CleanedHTML != "" {
			var convErr error
			markdown, convErr = conv.Convert(cleanResult.CleanedHTML)
			if convErr != nil {
				c.logger.Warn("page_markdown_failed", "url", raw.URL, "error", convErr)
			}
		}

		// Update coverage tracker
		switch parsed.PageType {
		case types.PageTypeHomepage:
			coverageFetched["homepage"] = true
		case types.PageTypePricing:
			coverageFetched["pricing"] = true
		case types.PageTypeFeatures, types.PageTypeEnterprise:
			coverageFetched["features"] = true
		case types.PageTypeAbout:
			coverageFetched["about"] = true
		case types.PageTypeIntegrations:
			coverageFetched["integrations"] = true
		case types.PageTypeCustomers, types.PageTypeCaseStudies:
			coverageFetched["customers"] = true
		case types.PageTypeSecurity, types.PageTypeCompliance:
			coverageFetched["security"] = true
		case types.PageTypeDocs, types.PageTypeAPIDocs:
			coverageFetched["documentation"] = true
		case types.PageTypeBlog, types.PageTypeBlogPost:
			coverageFetched["blog"] = true
		}

		foundCount := 0
		for _, cat := range requiredCategories {
			if coverageFetched[cat] {
				foundCount++
			}
		}
		coverageScore = float64(foundCount) / float64(len(requiredCategories))

		// Determine link discovery source
		var source types.CrawlSource = types.SourceInternalLink
		if raw.URL == cfg.StartURL {
			source = types.SourceHomepageNavigation
		} else if isNavigationURL[raw.URL] {
			source = types.SourceInternalLink
		} else if getCollectionSegment(raw.URL) != "" {
			source = types.SourceCollection
		}

		// Add discovered links to queue and fetch next
		newLinks := disc.ProcessLinks(raw.URL, parsed.InternalLinks, source, raw.Depth+1)
		for _, link := range newLinks {
			// Skip if new link exceeds pattern limit
			if matchesPatternLimit(link.URL, cfg.Profile.PatternLimits, patternVisitedCounts) {
				continue
			}

			// Skip if collection limit is reached (representative sampling)
			if colSegment := getCollectionSegment(link.URL); colSegment != "" {
				if collectionVisitedCounts[colSegment] >= 4 {
					continue
				}
			}

			priority := link.Priority

			// If we have found substantial coverage, demote lower-value pages
			if coverageScore >= 0.50 {
				parsedLinkURL, err := url.Parse(link.URL)
				if err == nil {
					pt := discovery.ClassifyPathType(parsedLinkURL.Path)
					if isLowValuePageType(pt) {
						priority = 5 // demote priority
					}
				}
			}

			if !navigationComplete {
				if navigationURLsPending[link.URL] {
					// Pending navigation page, queue immediately
					_ = fetch.AddURL(link.URL, priority)
					discoveredTotal++
				} else {
					// Defer until navigation crawling is complete
					deferredQueue.Push(link.URL, priority)
				}
			} else {
				// Navigation is complete, queue immediately
				_ = fetch.AddURL(link.URL, priority)
				discoveredTotal++
			}
		}

		// Update link graph
		for _, il := range parsed.InternalLinks {
			session.LinkGraph.AddEdge(types.LinkEdge{
				SourceURL:   raw.URL,
				TargetURL:   il.TargetURL,
				AnchorText:  il.AnchorText,
				LinkContext: il.Source,
			})
		}

		// Assemble result
		result := types.CrawlResult{
			URL:              raw.URL,
			PageType:         parsed.PageType,
			StatusCode:       raw.StatusCode,
			CrawlDepth:       raw.Depth,
			CrawlTimestamp:   time.Now().UTC(),
			RawHTML:          rawHTML,
			CleanedHTML:      cleanResult.CleanedHTML,
			Markdown:         markdown,
			Metadata:         parsed.Metadata,
			Headings:         parsed.Headings,
			InternalLinks:    parsed.InternalLinks,
			ExternalLinks:    parsed.ExternalLinks,
			NavigationLabels: parsed.NavigationLabels,
			NavigationURLs:   parsed.NavigationURLs,
			FooterLinks:      parsed.FooterLinks,
			ButtonTexts:      parsed.ButtonTexts,
			QualityMetrics:   parsed.QualityMetrics,
			ImportanceScore:  parsed.ImportanceScore,
		}

		results = append(results, result)
		session.Stats.PagesVisited++
		session.Stats.BytesDownloaded += int64(len(raw.RawHTML))
		session.Stats.PageTypeBreakdown[result.PageType]++

		// Persist page immediately (streaming storage)
		if err := c.store.SavePage(ctx, sessionID, &result); err != nil {
			c.logger.Warn("page_save_failed", "url", raw.URL, "error", err)
		}

		// Check early exit threshold
		if cfg.Profile.EnableEarlyExit && coverageScore >= cfg.Profile.CoverageThreshold {
			c.logger.Info("early_exit_coverage_threshold_met",
				"coverage_score", coverageScore,
				"threshold", cfg.Profile.CoverageThreshold,
			)
			cancel()
		}
	}

	startTime := time.Now()
	if err := fetch.Crawl(ctx, activeSeeds, onPage); err != nil && ctx.Err() == nil {
		c.logger.Warn("crawl_error", "error", err)
	}
	session.Stats.Duration = time.Since(startTime)

	// --- Generate manifest ---
	now := time.Now().UTC()
	session.CompletedAt = &now
	session.Results = results

	session.Manifest = manifest.Generate(
		sessionID,
		cfg.StartURL,
		cfg.Profile.Name,
		results,
		session.Stats,
		discoveredTotal,
	)

	// --- Persist final session state ---
	if err := c.store.UpdateSession(ctx, sessionID, session); err != nil {
		c.logger.Warn("session_update_failed", "session_id", sessionID, "error", err)
	}

	c.logger.Info("crawl_completed",
		"session_id", sessionID,
		"pages_visited", session.Stats.PagesVisited,
		"pages_failed", session.Stats.PagesFailed,
		"duration_ms", session.Stats.Duration.Milliseconds(),
		"has_pricing", session.Manifest.HasPricingPage,
		"has_docs", session.Manifest.HasDocumentation,
	)

	return session, nil
}

// extractHost parses a URL and returns its host component.
func extractHost(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	return parsed.Host
}

// extractHrefs returns the TargetURL strings from a slice of InternalLinks.
func extractHrefs(links []types.InternalLink) []string {
	out := make([]string, 0, len(links))
	for _, l := range links {
		if strings.TrimSpace(l.TargetURL) != "" {
			out = append(out, l.TargetURL)
		}
	}
	return out
}

func isLowValuePageType(pt types.PageType) bool {
	switch pt {
	case types.PageTypeBlog,
		types.PageTypeBlogPost,
		types.PageTypeCareer,
		types.PageTypeFAQ,
		types.PageTypeResources,
		types.PageTypeTerms,
		types.PageTypePrivacy,
		types.PageTypeContact,
		types.PageTypeUnknown:
		return true
	}
	return false
}

func matchesPatternLimit(rawURL string, limits map[string]int, counts map[string]int) bool {
	if len(limits) == 0 {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return false
	}
	path := strings.ToLower(u.Path)
	for pattern, limit := range limits {
		if strings.HasPrefix(path, pattern) {
			if limit == 0 || counts[pattern] >= limit {
				return true
			}
		}
	}
	return false
}

func incrementPatternCount(rawURL string, limits map[string]int, counts map[string]int) {
	if len(limits) == 0 {
		return
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return
	}
	path := strings.ToLower(u.Path)
	for pattern := range limits {
		if strings.HasPrefix(path, pattern) {
			counts[pattern]++
		}
	}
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
