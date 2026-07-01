package search

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/navigator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

type LinkedInSearchEngine struct {
	navigator    *navigator.Navigator
	mock         bool
	debugBrowser bool
	searchCount  int
}

func New(nav *navigator.Navigator, debugBrowser bool) *LinkedInSearchEngine {
	mockEnv := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	return &LinkedInSearchEngine{
		navigator:    nav,
		mock:         mockEnv,
		debugBrowser: debugBrowser,
	}
}

func cleanFilename(q string) string {
	reg := regexp.MustCompile(`[^a-zA-Z0-9_-]`)
	cleaned := reg.ReplaceAllString(q, "_")
	if len(cleaned) > 100 {
		cleaned = cleaned[:100]
	}
	return cleaned
}

func (s *LinkedInSearchEngine) Search(ctx context.Context, query string, searchType types.SearchType) ([]types.DiscoveredURL, error) {
	if s.mock {
		return s.getMockURLs(query, searchType), nil
	}

	// 1. Construct search URL
	escapedQuery := url.QueryEscape(query)
	var targetURL string
	if searchType == types.SearchTypeCompany {
		targetURL = fmt.Sprintf("https://www.linkedin.com/search/results/companies/?keywords=%s", escapedQuery)
	} else {
		targetURL = fmt.Sprintf("https://www.linkedin.com/search/results/content/?keywords=%s", escapedQuery)
	}

	fmt.Println("----------------------------------------")
	fmt.Printf("Searching:\n%s\n\n", query)
	fmt.Printf("Navigating to:\n%s\n\n", targetURL)

	// 2. Navigate and scroll to load pagination items
	if err := s.navigator.Navigate(ctx, targetURL); err != nil {
		return nil, fmt.Errorf("search: navigate failed: %w", err)
	}

	currURL, _ := s.navigator.CurrentURL(ctx)
	var title string
	_ = s.navigator.Browser().Evaluate("document.title", &title)

	fmt.Printf("Current URL after navigation:\n%s\n\n", currURL)
	fmt.Printf("Page title:\n%s\n", title)
	fmt.Println("----------------------------------------")

	// Wait for search result cards to render
	_ = s.navigator.WaitVisible(ctx, ".reusable-search__result-container")
	_ = s.navigator.ScrollToBottom(ctx, 2)

	// 3. Extract HTML content
	html, err := s.navigator.GetHTML(ctx)
	if err != nil {
		return nil, fmt.Errorf("search: get HTML failed: %w", err)
	}

	// 5. Fail Fast checks
	htmlLength := len(html)
	if htmlLength < 1000 {
		s.saveDebugFiles(html, query)
		return nil, fmt.Errorf("search: validation failed: HTML length is too short (%d bytes)", htmlLength)
	}

	if !strings.Contains(strings.ToLower(html), "<body") {
		s.saveDebugFiles(html, query)
		return nil, fmt.Errorf("search: validation failed: body element cannot be found on page")
	}

	// 6. Search Verification: Check fallback selectors (preferring semantic attributes)
	var selectorFound bool
	var matchedSelector string
	var selectors []string

	if searchType == types.SearchTypeCompany {
		selectors = []string{
			`[data-view-name="search-results"]`,
			`[data-view-name="search-entity-result"]`,
			`[role="listitem"]`,
			`[role="list"]`,
			`main`,
			`body`,
		}
	} else {
		selectors = []string{
			`[data-view-name="feed-update-v2"]`,
			`[data-view-name="search-results"]`,
			`div.feed-shared-update-v2`,
			`div.search-content__result`,
			`main`,
			`body`,
		}
	}

	for _, sel := range selectors {
		var exists bool
		_ = s.navigator.Browser().Evaluate(fmt.Sprintf(`!!document.querySelector('%s')`, sel), &exists)
		if exists {
			selectorFound = true
			matchedSelector = sel
			break
		}
	}

	if !selectorFound {
		s.saveDebugFiles(html, query)
		return nil, fmt.Errorf("search: validation failed: LinkedIn search container selector not found on page")
	}

	// 8. Resilient Extraction based on DOM Hierarchy traversal
	var extractedLinks []string
	var jsQuery string
	if searchType == types.SearchTypeCompany {
		jsQuery = fmt.Sprintf(`
			(function() {
				var container = document.querySelector('%s');
				if (!container) return [];
				var links = container.querySelectorAll('a');
				var urls = [];
				for (var i = 0; i < links.length; i++) {
					var href = links[i].href;
					if (href && href.indexOf('linkedin.com/company/') !== -1) {
						urls.push(href);
					}
				}
				return urls;
			})()
		`, matchedSelector)
	} else {
		jsQuery = fmt.Sprintf(`
			(function() {
				var container = document.querySelector('%s');
				if (!container) return [];
				var links = container.querySelectorAll('a');
				var urls = [];
				for (var i = 0; i < links.length; i++) {
					var href = links[i].href;
					if (href && (href.indexOf('linkedin.com/posts/') !== -1 || href.indexOf('linkedin.com/feed/update/') !== -1)) {
						urls.push(href);
					}
				}
				return urls;
			})()
		`, matchedSelector)
	}
	_ = s.navigator.Browser().Evaluate(jsQuery, &extractedLinks)

	var results []types.DiscoveredURL
	seen := make(map[string]bool)
	for _, link := range extractedLinks {
		if strings.HasPrefix(link, "/") {
			link = "https://www.linkedin.com" + link
		}
		if !seen[link] {
			seen[link] = true
			t := "company"
			src := "LinkedIn Company Search"
			if searchType == types.SearchTypePost {
				t = "post"
				src = "LinkedIn Post Search"
			}
			results = append(results, types.DiscoveredURL{
				URL:          link,
				Type:         t,
				SourceQuery:  query,
				Source:       src,
				DiscoveredAt: time.Now(),
			})
		}
	}

	// Fallback to regex parse if DOM extraction yielded nothing
	if len(results) == 0 {
		results = s.parseSearchHTML(html, query, searchType)
	}

	// 7 & 10. Diagnostics Diagram & Succeeded Selector Log
	fmt.Println("----------------------------------------")
	fmt.Println("Query Diagnostics Diagram:")
	fmt.Printf("Planner Query:        %s\n", query)
	fmt.Println("       ↓")
	fmt.Printf("Search URL:           %s\n", targetURL)
	fmt.Println("       ↓")
	fmt.Printf("Navigation Status:    Success\n")
	fmt.Println("       ↓")
	fmt.Printf("Final URL:            %s\n", currURL)
	fmt.Println("       ↓")
	fmt.Printf("Page Title:           %s\n", title)
	fmt.Println("       ↓")
	fmt.Printf("HTML Size:            %.1f KB\n", float64(len(html))/1024.0)
	fmt.Println("       ↓")
	fmt.Printf("Matched selector:     %s\n", matchedSelector)
	fmt.Println("       ↓")
	fmt.Printf("Candidates Extracted: %d\n", len(results))
	fmt.Println("----------------------------------------")

	if s.debugBrowser {
		s.searchCount++
		_ = os.MkdirAll("debug", 0755)
		filename := fmt.Sprintf("debug/post-search-%d.html", s.searchCount)
		if searchType == types.SearchTypeCompany {
			filename = fmt.Sprintf("debug/company-search-%d.html", s.searchCount)
		}
		_ = os.WriteFile(filename, []byte(html), 0644)
	}

	return results, nil
}

func (s *LinkedInSearchEngine) saveDebugFiles(html, query string) {
	_ = os.MkdirAll(".debug", 0755)
	safeName := cleanFilename(query)
	_ = os.WriteFile(fmt.Sprintf(".debug/%s.html", safeName), []byte(html), 0644)
	if screenshotter, ok := s.navigator.Browser().(interface{ Screenshot() ([]byte, error) }); ok {
		buf, _ := screenshotter.Screenshot()
		if len(buf) > 0 {
			_ = os.WriteFile(fmt.Sprintf(".debug/%s.png", safeName), buf, 0644)
		}
	}
}

func (s *LinkedInSearchEngine) parseSearchHTML(html, query string, searchType types.SearchType) []types.DiscoveredURL {
	var discovered []types.DiscoveredURL
	seen := make(map[string]bool)

	// Parse all href links from HTML using regex
	re := regexp.MustCompile(`href="([^"]+)"`)
	matches := re.FindAllStringSubmatch(html, -1)

	for _, match := range matches {
		link := match[1]
		if strings.HasPrefix(link, "/") {
			link = "https://www.linkedin.com" + link
		}

		if searchType == types.SearchTypeCompany {
			if strings.Contains(link, "linkedin.com/company/") {
				if !seen[link] {
					seen[link] = true
					discovered = append(discovered, types.DiscoveredURL{
						URL:          link,
						Type:         "company",
						SourceQuery:  query,
						Source:       "LinkedIn Company Search",
						DiscoveredAt: time.Now(),
					})
				}
			}
		} else {
			// Matches posts, activity, updates
			if strings.Contains(link, "linkedin.com/posts/") || strings.Contains(link, "linkedin.com/feed/update/") {
				if !seen[link] {
					seen[link] = true
					discovered = append(discovered, types.DiscoveredURL{
						URL:          link,
						Type:         "post",
						SourceQuery:  query,
						Source:       "LinkedIn Post Search",
						DiscoveredAt: time.Now(),
					})
				}
			}
		}
	}

	return discovered
}

func (s *LinkedInSearchEngine) getMockURLs(query string, searchType types.SearchType) []types.DiscoveredURL {
	q := strings.ToLower(query)
	var urls []string

	if searchType == types.SearchTypePost {
		if strings.Contains(q, "canva") || strings.Contains(q, "figma") {
			urls = append(urls, "https://www.linkedin.com/posts/clerk-dev_figma-migration-activity-874284729487192")
		}
		if strings.Contains(q, "monitor") || strings.Contains(q, "regulatory") || strings.Contains(q, "alert") || strings.Contains(q, "brand") {
			urls = append(urls, "https://www.linkedin.com/posts/alex-trader_regulatory-tracking-activity-9284719283749")
			urls = append(urls, "https://www.linkedin.com/posts/brand-manager-pr_crisis-monitoring-activity-8492817294819")
		}
		if strings.Contains(q, "hiring") || strings.Contains(q, "designer") {
			urls = append(urls, "https://www.linkedin.com/posts/design-director_hiring-first-designer-activity-7477108467028103169")
		}
		if len(urls) == 0 {
			urls = append(urls, "https://www.linkedin.com/posts/generic-post-123456789")
		}
	} else {
		if strings.Contains(q, "marketing") || strings.Contains(q, "agency") || strings.Contains(q, "branding") {
			urls = append(urls, "https://www.linkedin.com/company/brandzaha-creative-agency")
			urls = append(urls, "https://www.linkedin.com/company/sollersbranding")
			urls = append(urls, "https://www.linkedin.com/company/branding-agency-inc")
		}
		if strings.Contains(q, "tech") || strings.Contains(q, "saas") || strings.Contains(q, "developer") || strings.Contains(q, "ai") {
			urls = append(urls, "https://www.linkedin.com/company/clerk")
			urls = append(urls, "https://www.linkedin.com/company/framer")
			urls = append(urls, "https://www.linkedin.com/company/changedetection-io")
		}
		if len(urls) == 0 {
			urls = append(urls, "https://www.linkedin.com/company/generic-company-987654321")
		}
	}

	discovered := make([]types.DiscoveredURL, len(urls))
	for i, u := range urls {
		discovered[i] = types.DiscoveredURL{
			URL:          u,
			Type:         string(searchType),
			SourceQuery:  query,
			Source:       "LinkedIn " + strings.Title(string(searchType)) + " Search",
			DiscoveredAt: time.Now(),
		}
	}
	return discovered
}
