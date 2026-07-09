package search

import (
	"context"
	"encoding/json"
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

func (s *LinkedInSearchEngine) Search(
	ctx context.Context,
	query string,
	searchType types.SearchType,
	maxPages int,
	onPageComplete func(pageNum int, pageResults []types.DiscoveredURL) bool,
) ([]types.DiscoveredURL, error) {
	if s.mock {
		mockResults := s.getMockURLs(query, searchType)
		var allResults []types.DiscoveredURL
		pageSize := 2
		startPage := 1
		if val := ctx.Value("startPage"); val != nil {
			if p, ok := val.(int); ok {
				startPage = p
			}
		}
		for page := startPage; page <= maxPages; page++ {
			start := (page - 1) * pageSize
			if start >= len(mockResults) {
				break
			}
			end := start + pageSize
			if end > len(mockResults) {
				end = len(mockResults)
			}
			pageResults := mockResults[start:end]
			allResults = append(allResults, pageResults...)
			if onPageComplete != nil {
				if !onPageComplete(page, pageResults) {
					break
				}
			}
		}
		return allResults, nil
	}

	escapedQuery := url.QueryEscape(query)
	var baseURL string
	if searchType == types.SearchTypeCompany {
		baseURL = fmt.Sprintf("https://www.linkedin.com/search/results/companies/?keywords=%s", escapedQuery)
	} else {
		baseURL = fmt.Sprintf("https://www.linkedin.com/search/results/content/?keywords=%s&origin=FACETED_SEARCH", escapedQuery)
	}

	fmt.Println("----------------------------------------")
	fmt.Printf("Searching:\n%s\n\n", query)
	fmt.Printf("Base URL:\n%s\n\n", baseURL)

	var allResults []types.DiscoveredURL
	var allExtractedURLs []string
	var allFilteredURLs []string
	seenInQuery := make(map[string]bool)
	duplicatesCount := 0
	pagesCrawled := 0
	matchedSelector := "[role=\"listitem\"]" // Default semantic selector

	startPage := 1
	if val := ctx.Value("startPage"); val != nil {
		if p, ok := val.(int); ok {
			startPage = p
		}
	}
	for page := startPage; page <= maxPages; page++ {
		var pageDiscovered []types.DiscoveredURL
		targetURL := baseURL
		if page > 1 {
			targetURL = fmt.Sprintf("%s&page=%d", baseURL, page)
		}

		fmt.Printf("Navigating Page %d:\n%s\n\n", page, targetURL)
		if err := s.navigator.Navigate(ctx, targetURL); err != nil {
			fmt.Printf("Page %d navigate failed: %v\n", page, err)
			break
		}
		pagesCrawled++

		// Scroll until stable
		var lastCount int
		for scrollLoop := 0; scrollLoop < 5; scrollLoop++ {
			_ = s.navigator.ScrollToBottom(ctx, 1)
			time.Sleep(1 * time.Second)

			var currCount int
			_ = s.navigator.Browser().Evaluate(`document.querySelectorAll('[data-view-name="search-entity-result"], [role="listitem"]').length`, &currCount)
			if currCount == lastCount || currCount == 0 {
				break
			}
			lastCount = currCount
		}

		// Wait briefly for content rendering
		time.Sleep(1 * time.Second)

		// Structured Card Extraction via Javascript
		var jsQuery string
		if searchType == types.SearchTypeCompany {
			jsQuery = `
				(function() {
					var container = document.querySelector('[data-view-name="search-results"]') || document.querySelector('main') || document.body;
					var cards = container.querySelectorAll('[data-view-name="search-entity-result"], [role="listitem"]');
					var results = [];
					var position = 1;
					for (var i = 0; i < cards.length; i++) {
						var card = cards[i];
						var anchor = card.querySelector('a[href*="/company/"]');
						if (!anchor) continue;
						var href = anchor.href;
						
						// Name
						var nameText = "";
						var titleEl = card.querySelector('.entity-result__title-text, h3, h4, a');
						if (titleEl) {
							nameText = titleEl.innerText.trim();
						}
						
						// Subtitle (Industry/Employee/Location info)
						var subtitle = "";
						var subEl = card.querySelector('.entity-result__primary-subtitle, .entity-result__summary');
						if (subEl) {
							subtitle = subEl.innerText.trim();
						}
						
						var caption = "";
						var captionEl = card.querySelector('.entity-result__secondary-subtitle, .entity-result__caption');
						if (captionEl) {
							caption = captionEl.innerText.trim();
						}
						
						results.push({
							url: href,
							company_name: nameText,
							snippet: subtitle,
							location: caption,
							search_position: position++
						});
					}
					return results;
				})()
			`
		} else {
			jsQuery = `
				(function() {
					var container = document.querySelector('main') || document.body;
					var cards = container.querySelectorAll('[data-view-name="feed-update-v2"], [role="listitem"], .feed-shared-update-v2, .search-content__result');
					var results = [];
					var position = 1;
					for (var i = 0; i < cards.length; i++) {
						var card = cards[i];
						
						// Find post link
						var postLink = "";
						var anchors = card.querySelectorAll('a');
						for (var j = 0; j < anchors.length; j++) {
							var href = anchors[j].href;
							if (href && (href.indexOf('/posts/') !== -1 || href.indexOf('/feed/update/') !== -1)) {
								postLink = href;
								break;
							}
						}
						if (!postLink) continue;
						
						// Author
						var authorName = "";
						var authorURL = "";
						var authorAnchor = card.querySelector('a[href*="/in/"]');
						if (authorAnchor) {
							authorName = authorAnchor.innerText.trim();
							authorURL = authorAnchor.href;
						}
						
						// Content
						var snippet = "";
						var textEl = card.querySelector('.feed-shared-update-v2__description, .feed-shared-text');
						if (textEl) {
							snippet = textEl.innerText.trim();
						}
						
						// Timestamp
						var timestamp = "";
						var timeEl = card.querySelector('.feed-shared-actor__sub-text, time');
						if (timeEl) {
							timestamp = timeEl.innerText.trim();
						}
						
						results.push({
							url: postLink,
							author: authorName,
							author_url: authorURL,
							snippet: snippet,
							timestamp: timestamp,
							search_position: position++
						});
					}
					return results;
				})()
			`
		}

		var pageResults []types.DiscoveredURL
		_ = s.navigator.Browser().Evaluate(jsQuery, &pageResults)

		// If no results found, fallback to simple regex parser
		if len(pageResults) == 0 {
			html, _ := s.navigator.GetHTML(ctx)
			pageResults = s.parseSearchHTML(html, query, searchType)
		}

		// Filter and deduplicate
		var pageNewResults int
		for _, raw := range pageResults {
			allExtractedURLs = append(allExtractedURLs, raw.URL)

			// 1. URL cleanup & validation
			if strings.HasPrefix(raw.URL, "/") {
				raw.URL = "https://www.linkedin.com" + raw.URL
			}

			// 2. Intelligent filtering
			u := strings.ToLower(raw.URL)
			if searchType == types.SearchTypeCompany {
				if !strings.Contains(u, "/company/") {
					allFilteredURLs = append(allFilteredURLs, raw.URL)
					continue
				}
				name := strings.ToLower(raw.CompanyName)
				if name == "linkedin" || name == "post" || name == "overview" || strings.Contains(name, "| linkedin") {
					allFilteredURLs = append(allFilteredURLs, raw.URL)
					continue
				}
			} else {
				if !strings.Contains(u, "/posts/") && !strings.Contains(u, "/feed/update/") {
					allFilteredURLs = append(allFilteredURLs, raw.URL)
					continue
				}
			}

			if raw.URL == "" {
				allFilteredURLs = append(allFilteredURLs, raw.URL)
				continue
			}

			// 3. Deduplicate
			if seenInQuery[raw.URL] {
				duplicatesCount++
				continue
			}
			seenInQuery[raw.URL] = true

			// Fill standard fields
			raw.SourceQuery = query
			raw.DiscoveredAt = time.Now()
			if searchType == types.SearchTypeCompany {
				raw.Type = "company"
				raw.Source = "LinkedIn Company Search"
			} else {
				raw.Type = "post"
				raw.Source = "LinkedIn Post Search"
			}

			allResults = append(allResults, raw)
			pageDiscovered = append(pageDiscovered, raw)
			pageNewResults++
		}

		if onPageComplete != nil {
			if !onPageComplete(page, pageDiscovered) {
				break
			}
		}

		// If no new URLs discovered on this page, stop pagination early
		if pageNewResults == 0 {
			break
		}

		// Click Next Page button
		var nextButtonExists bool
		_ = s.navigator.Browser().Evaluate(`!!(document.querySelector('button.artdeco-pagination__button--next:not([disabled])') || document.querySelector('[aria-label="Next"]'))`, &nextButtonExists)
		if !nextButtonExists {
			break
		}
	}

	// 7. Save debug diagnostics files to .debug/search/
	_ = os.MkdirAll(".debug/search", 0755)
	safeName := cleanFilename(query)
	html, _ := s.navigator.GetHTML(ctx)
	_ = os.WriteFile(fmt.Sprintf(".debug/search/%s.html", safeName), []byte(html), 0644)

	if screenshotter, ok := s.navigator.Browser().(interface{ Screenshot() ([]byte, error) }); ok {
		buf, _ := screenshotter.Screenshot()
		if len(buf) > 0 {
			_ = os.WriteFile(fmt.Sprintf(".debug/search/%s.png", safeName), buf, 0644)
		}
	}

	debugData := map[string]interface{}{
		"query":              query,
		"extracted_urls":     allExtractedURLs,
		"filtered_urls":      allFilteredURLs,
		"duplicates_removed": duplicatesCount,
		"page_count":         pagesCrawled,
		"selector_used":      matchedSelector,
		"results":            allResults,
	}
	dbJSON, _ := json.MarshalIndent(debugData, "", "  ")
	_ = os.WriteFile(fmt.Sprintf(".debug/search/%s.json", safeName), dbJSON, 0644)

	currURL, _ := s.navigator.CurrentURL(ctx)
	title := ""
	_ = s.navigator.Browser().Evaluate("document.title", &title)

	// Diagnostics Diagram print
	fmt.Println("----------------------------------------")
	fmt.Println("Query Diagnostics Diagram:")
	fmt.Printf("Planner Query:        %s\n", query)
	fmt.Println("       ↓")
	fmt.Printf("Search URL:           %s\n", baseURL)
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
	fmt.Printf("Candidates Extracted: %d\n", len(allResults))
	fmt.Println("----------------------------------------")

	return allResults, nil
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
