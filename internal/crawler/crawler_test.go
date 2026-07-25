package crawler

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/storage"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

func TestCrawlerPatternLimits(t *testing.T) {
	var mu sync.Mutex
	receivedRequests := make(map[string]int)

	// Set up local server with multiple blog links
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		receivedRequests[r.URL.Path]++
		mu.Unlock()

		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)

		switch r.URL.Path {
		case "/":
			w.Write([]byte(`
				<html>
					<body>
						<h1>Home</h1>
						<a href="/blog/p1">Blog 1</a>
						<a href="/blog/p2">Blog 2</a>
						<a href="/blog/p3">Blog 3</a>
						<a href="/blog/p4">Blog 4</a>
						<a href="/showcases/s1">Showcase 1</a>
						<a href="/showcases/s2">Showcase 2</a>
						<a href="/pricing">Pricing</a>
					</body>
				</html>
			`))
		default:
			// Any subpage
			w.Write([]byte(fmt.Sprintf(`<html><body><h1>%s</h1></body></html>`, r.URL.Path)))
		}
	}))
	defer ts.Close()

	// Configuration with limits:
	// - max 2 blog pages
	// - max 1 showcase page
	cfg := config.CrawlConfig{
		StartURL: ts.URL,
		Profile: config.CrawlProfile{
			Name:                 "test_limits",
			MaxPages:             20,
			MaxDepth:             3,
			DefaultPriorityScore: 50,
			PagePriority:         config.ProfileBusinessUnderstanding.PagePriority,
			PatternLimits: map[string]int{
				"/blog/":      2,
				"/showcases/": 1,
			},
		},
		RequestTimeout: 5 * time.Second,
		MaxConcurrency: 1,
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))
	c := New(storage.NewNoOpStore(), logger)

	session, err := c.Crawl(context.Background(), cfg)
	if err != nil {
		t.Fatalf("crawl failed: %v", err)
	}

	// Verify counts in results
	blogCount := 0
	showcaseCount := 0
	pricingCount := 0
	for _, r := range session.Results {
		if r.StatusCode != 200 {
			continue
		}
		if r.PageType == types.PageTypeBlogPost || r.PageType == types.PageTypeBlog {
			blogCount++
		}
		// Showcase paths are classified as PageTypeUnknown or resource usually
		if r.PageType == types.PageTypeUnknown && (r.URL == ts.URL+"/showcases/s1" || r.URL == ts.URL+"/showcases/s2") {
			showcaseCount++
		}
		if r.PageType == types.PageTypePricing {
			pricingCount++
		}
	}

	if blogCount > 2 {
		t.Errorf("expected at most 2 blog pages crawled, got %d", blogCount)
	}
	if showcaseCount > 1 {
		t.Errorf("expected at most 1 showcase page crawled, got %d", showcaseCount)
	}
	if pricingCount != 1 {
		t.Errorf("expected pricing page to be crawled, got %d", pricingCount)
	}

	// Verify pre-fetch abort logic: the HTTP server should NEVER have received
	// more requests than the configured budget for these paths!
	mu.Lock()
	blogRequests := 0
	showcaseRequests := 0
	for path, count := range receivedRequests {
		if strings.HasPrefix(path, "/blog/") {
			blogRequests += count
		}
		if strings.HasPrefix(path, "/showcases/") {
			showcaseRequests += count
		}
	}
	mu.Unlock()

	// Account for the initial synchronous navigation discovery fetch if any (none, because the synchronous navigation fetch is done on the startURL "/" which doesn't start with "/blog/")
	if blogRequests > 2 {
		t.Errorf("Pre-Fetch Abort FAILED: HTTP server received %d requests for blog posts, expected <= 2", blogRequests)
	}
	if showcaseRequests > 1 {
		t.Errorf("Pre-Fetch Abort FAILED: HTTP server received %d requests for showcases, expected <= 1", showcaseRequests)
	}
}

func TestCrawlerEarlyExit(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`
			<html>
				<body>
					<h1>Home</h1>
					<a href="/pricing">Pricing</a>
					<a href="/about">About</a>
				</body>
			</html>
		`))
	}))
	defer ts.Close()

	// Configuration with early exit enabled and a low threshold.
	// As soon as homepage is crawled (1/9 >= 0.1), it should exit immediately.
	cfg := config.CrawlConfig{
		StartURL: ts.URL,
		Profile: config.CrawlProfile{
			Name:              "test_early_exit",
			MaxPages:          20,
			MaxDepth:          3,
			EnableEarlyExit:   true,
			CoverageThreshold: 0.1, // extremely low, homepage only should trigger it
			PagePriority:      config.ProfileBusinessUnderstanding.PagePriority,
		},
		RequestTimeout: 5 * time.Second,
		MaxConcurrency: 1,
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))
	c := New(storage.NewNoOpStore(), logger)

	session, err := c.Crawl(context.Background(), cfg)
	if err != nil {
		t.Fatalf("crawl failed: %v", err)
	}

	// Should have crawled only 1 page (homepage) because it exited immediately
	if session.Stats.PagesVisited != 1 {
		t.Errorf("expected early exit after 1 page, crawled %d pages", session.Stats.PagesVisited)
	}
}

func TestCrawlerCollectionRepresentativeSampling(t *testing.T) {
	// Set up local server with multiple blog links
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)

		switch r.URL.Path {
		case "/":
			w.Write([]byte(`
				<html>
					<body>
						<nav>
							<a href="/pricing">Pricing</a>
						</nav>
						<h1>Home</h1>
						<a href="/blog/p1">Blog 1</a>
						<a href="/blog/p2">Blog 2</a>
						<a href="/blog/p3">Blog 3</a>
						<a href="/blog/p4">Blog 4</a>
						<a href="/blog/p5">Blog 5</a>
						<a href="/blog/p6">Blog 6</a>
					</body>
				</html>
			`))
		default:
			w.Write([]byte(fmt.Sprintf(`<html><body><h1>%s</h1></body></html>`, r.URL.Path)))
		}
	}))
	defer ts.Close()

	// Configuration with collection segment limit (hardcoded to 4 in code)
	cfg := config.CrawlConfig{
		StartURL: ts.URL,
		Profile: config.CrawlProfile{
			Name:                 "test_collection",
			MaxPages:             20,
			MaxDepth:             3,
			DefaultPriorityScore: 50,
			PagePriority:         config.ProfileBusinessUnderstanding.PagePriority,
		},
		RequestTimeout: 5 * time.Second,
		MaxConcurrency: 1,
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))
	c := New(storage.NewNoOpStore(), logger)

	session, err := c.Crawl(context.Background(), cfg)
	if err != nil {
		t.Fatalf("crawl failed: %v", err)
	}

	// Verify counts in results (should be exactly 4 blog pages crawled)
	blogCount := 0
	for _, r := range session.Results {
		if r.StatusCode != 200 {
			continue
		}
		if r.PageType == types.PageTypeBlogPost || r.PageType == types.PageTypeBlog {
			blogCount++
		}
	}

	if blogCount != 4 {
		t.Errorf("expected exactly 4 blog pages crawled (representative sampling), got %d", blogCount)
	}
}

func TestCrawlerNavigationPriorityAndHierarchy(t *testing.T) {
	// Set up local server with nested navigation markup
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)

		switch r.URL.Path {
		case "/":
			w.Write([]byte(`
				<html>
					<body>
						<nav>
							<ul>
								<li>
									<span>Products</span>
									<ul>
										<li><a href="/feature-a">How It Works</a></li>
									</ul>
								</li>
								<li>
									<a href="/pricing">Pricing Plans</a>
								</li>
							</ul>
						</nav>
						<h1>Home</h1>
					</body>
				</html>
			`))
		default:
			w.Write([]byte(fmt.Sprintf(`<html><body><h1>%s</h1></body></html>`, r.URL.Path)))
		}
	}))
	defer ts.Close()

	cfg := config.CrawlConfig{
		StartURL:       ts.URL,
		Profile:        config.ProfileBusinessUnderstanding,
		RequestTimeout: 5 * time.Second,
		MaxConcurrency: 1,
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))
	c := New(storage.NewNoOpStore(), logger)

	session, err := c.Crawl(context.Background(), cfg)
	if err != nil {
		t.Fatalf("crawl failed: %v", err)
	}

	// 1. Verify that "How It Works" was correctly classified as PageTypeFeatures because of its label!
	var featuresPageFound bool
	var homepageResult *types.CrawlResult
	for _, r := range session.Results {
		if r.URL == ts.URL+"/" {
			homepageResult = &r
		}
		if r.URL == ts.URL+"/feature-a" {
			if r.PageType == types.PageTypeFeatures {
				featuresPageFound = true
			}
		}
	}

	if !featuresPageFound {
		t.Errorf("expected /feature-a to be classified as PageTypeFeatures based on 'How It Works' label")
	}

	// 2. Verify that homepage contains navigation hierarchy in metadata
	if homepageResult == nil {
		t.Fatalf("homepage result not found")
	}
	hierarchy := homepageResult.Metadata.NavigationHierarchy
	if len(hierarchy) == 0 {
		t.Errorf("expected navigation hierarchy to be populated on homepage metadata")
	}

	// Let's assert details of the hierarchy structure
	foundProducts := false
	for _, node := range hierarchy {
		if node.Label == "Products" {
			foundProducts = true
			if len(node.Items) == 0 || node.Items[0].Label != "How It Works" {
				t.Errorf("expected Products subitem 'How It Works', got %v", node.Items)
			}
		}
	}
	if !foundProducts {
		t.Errorf("expected Products root node in hierarchy")
	}
}

func TestCrawlerUtilitySkip(t *testing.T) {
	var mu sync.Mutex
	receivedRequests := make(map[string]int)

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		receivedRequests[r.URL.Path]++
		mu.Unlock()

		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusOK)

		switch r.URL.Path {
		case "/":
			w.Write([]byte(`
				<html>
					<body>
						<nav>
							<a href="/pricing">Pricing</a>
							<a href="/login">Login</a>
							<a href="/signup">Sign Up</a>
						</nav>
						<h1>Home</h1>
					</body>
				</html>
			`))
		default:
			w.Write([]byte(fmt.Sprintf(`<html><body><h1>%s</h1></body></html>`, r.URL.Path)))
		}
	}))
	defer ts.Close()

	cfg := config.CrawlConfig{
		StartURL:       ts.URL,
		Profile:        config.ProfileBusinessUnderstanding,
		RequestTimeout: 5 * time.Second,
		MaxConcurrency: 1,
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelWarn}))
	c := New(storage.NewNoOpStore(), logger)

	_, err := c.Crawl(context.Background(), cfg)
	if err != nil {
		t.Fatalf("crawl failed: %v", err)
	}

	// Verify that the HTTP server NEVER received requests for /login or /signup
	mu.Lock()
	loginRequests := receivedRequests["/login"]
	signupRequests := receivedRequests["/signup"]
	mu.Unlock()

	if loginRequests > 0 {
		t.Errorf("expected 0 requests for /login, got %d", loginRequests)
	}
	if signupRequests > 0 {
		t.Errorf("expected 0 requests for /signup, got %d", signupRequests)
	}
}
