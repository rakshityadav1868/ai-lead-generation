// Package search provides a keyless DuckDuckGo HTML search scraper with a Yahoo search fallback.
// It queries https://html.duckduckgo.com/html/ which does not require
// JavaScript or an API key, and falls back to Yahoo search if blocked.
package search

import (
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

const (
	ddgEndpoint = "https://html.duckduckgo.com/html/"
	timeout     = 15 * time.Second
)

var userAgents = []string{
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/123.0.0.0 Safari/537.36",
	"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 14_4_1) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4.1 Safari/605.1.15",
}

// Result is a single search result.
type Result struct {
	// Title is the page title shown in the SERP.
	Title string
	// URL is the resolved canonical URL (redirect unwrapped).
	URL string
	// Snippet is the text excerpt shown in the result.
	Snippet string
}

// Client performs web searches via DuckDuckGo HTML endpoint, falling back to Yahoo.
type Client struct {
	http    *http.Client
	maxHits int
}

// New creates a search client with cookie support.
// maxHits caps the number of results returned per query (max 10).
func New(maxHits int) *Client {
	if maxHits <= 0 || maxHits > 10 {
		maxHits = 5
	}
	jar, _ := cookiejar.New(nil)
	return &Client{
		http: &http.Client{
			Timeout: timeout,
			Jar:     jar,
		},
		maxHits: maxHits,
	}
}

// Search performs a search and returns up to maxHits results.
// It tries DuckDuckGo first and falls back to Yahoo if blocked or empty.
func (c *Client) Search(query string) ([]Result, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("search: query is empty")
	}

	results, err := c.searchDDG(query)
	if err != nil || len(results) == 0 {
		// Log fallback to Yahoo Search
		fallbackErr := err
		if len(results) == 0 && err == nil {
			fallbackErr = fmt.Errorf("no results returned")
		}
		fmt.Printf("[Search] DuckDuckGo failed (%v). Falling back to Yahoo search for: %q\n", fallbackErr, query)
		
		resultsYahoo, errYahoo := c.searchYahoo(query)
		if errYahoo == nil && len(resultsYahoo) > 0 {
			return resultsYahoo, nil
		}
		
		if errYahoo != nil {
			return nil, fmt.Errorf("search: both DDG (%v) and Yahoo (%v) failed", err, errYahoo)
		}
		return nil, fmt.Errorf("search: both engines returned empty results")
	}

	return results, nil
}

// searchDDG queries DuckDuckGo.
func (c *Client) searchDDG(query string) ([]Result, error) {
	req, err := http.NewRequest(http.MethodGet, ddgEndpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("ddg: build request: %w", err)
	}

	q := req.URL.Query()
	q.Set("q", query)
	q.Set("kl", "us-en")
	q.Set("kp", "-1")
	req.URL.RawQuery = q.Encode()

	// Rotate User-Agent
	ua := userAgents[rand.Intn(len(userAgents))]
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.5")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ddg HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("ddg unexpected HTTP status %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, fmt.Errorf("ddg read body: %w", err)
	}

	return c.parseDDG(body)
}

// parseDDG extracts search results from DuckDuckGo's HTML response.
func (c *Client) parseDDG(body []byte) ([]Result, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(body)))
	if err != nil {
		return nil, fmt.Errorf("ddg parse HTML: %w", err)
	}

	var results []Result
	doc.Find(".result").Each(func(_ int, s *goquery.Selection) {
		if len(results) >= c.maxHits {
			return
		}

		titleEl := s.Find(".result__a").First()
		snippetEl := s.Find(".result__snippet").First()

		rawHref, exists := titleEl.Attr("href")
		if !exists || rawHref == "" {
			return
		}

		canonical := resolveURL(rawHref)
		if canonical == "" {
			return
		}

		results = append(results, Result{
			Title:   strings.TrimSpace(titleEl.Text()),
			URL:     canonical,
			Snippet: strings.TrimSpace(snippetEl.Text()),
		})
	})

	return results, nil
}

// searchYahoo queries Yahoo.
func (c *Client) searchYahoo(query string) ([]Result, error) {
	req, err := http.NewRequest(http.MethodGet, "https://search.yahoo.com/search", nil)
	if err != nil {
		return nil, fmt.Errorf("yahoo build request: %w", err)
	}

	q := req.URL.Query()
	q.Set("p", query)
	req.URL.RawQuery = q.Encode()

	// Rotate User-Agent
	ua := userAgents[rand.Intn(len(userAgents))]
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,image/avif,image/webp,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.5")

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("yahoo HTTP request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("yahoo unexpected HTTP status %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("yahoo parse HTML: %w", err)
	}

	var results []Result
	doc.Find("div.algo, div.dd, #web ol li").Each(func(_ int, s *goquery.Selection) {
		if len(results) >= c.maxHits {
			return
		}

		titleEl := s.Find(".title a, h3 a, .compTitle a").First()
		if titleEl.Length() == 0 {
			return
		}

		rawHref, exists := titleEl.Attr("href")
		if !exists || rawHref == "" {
			return
		}

		canonical := resolveYahooURL(rawHref)
		if canonical == "" || strings.Contains(canonical, "search.yahoo.com") {
			return
		}

		// Avoid duplicate URLs in the results list
		for _, r := range results {
			if r.URL == canonical {
				return
			}
		}

		snippetEl := s.Find(".compText, .compText p, p").First()
		snippet := ""
		if snippetEl.Length() > 0 {
			snippet = strings.TrimSpace(snippetEl.Text())
		}

		results = append(results, Result{
			Title:   strings.TrimSpace(titleEl.Text()),
			URL:     canonical,
			Snippet: snippet,
		})
	})

	return results, nil
}

// resolveURL converts a DuckDuckGo tracking redirect to the canonical URL.
func resolveURL(rawHref string) string {
	if strings.HasPrefix(rawHref, "//") {
		rawHref = "https:" + rawHref
	}

	u, err := url.Parse(rawHref)
	if err != nil {
		return ""
	}

	if strings.Contains(u.Host, "duckduckgo.com") && u.Path == "/l/" {
		uddg := u.Query().Get("uddg")
		if uddg == "" {
			return ""
		}
		decoded, err := url.QueryUnescape(uddg)
		if err != nil {
			return ""
		}
		if !strings.HasPrefix(decoded, "http://") && !strings.HasPrefix(decoded, "https://") {
			return ""
		}
		return decoded
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return ""
	}
	return u.String()
}

// resolveYahooURL converts a Yahoo tracking redirect to the canonical URL.
func resolveYahooURL(href string) string {
	idx := strings.Index(href, "/RU=")
	if idx == -1 {
		return href
	}
	sub := href[idx+4:]
	end := strings.Index(sub, "/")
	if end != -1 {
		sub = sub[:end]
	}
	decoded, err := url.QueryUnescape(sub)
	if err == nil && decoded != "" {
		return decoded
	}
	return href
}
