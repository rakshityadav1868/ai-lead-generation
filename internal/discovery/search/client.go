// Package search provides a resilient web search client with User-Agent rotation,
// delays, jitter, retries with exponential backoff, and Yahoo search fallback.
package search

import (
	"context"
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
	yahooEndpoint = "https://search.yahoo.com/search"
)

var userAgents = []string{
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/123.0.0.0 Safari/537.36",
	"Mozilla/5.0 (X11; Linux x86_64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36",
	"Mozilla/5.0 (Macintosh; Intel Mac OS X 14_4_1) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4.1 Safari/605.1.15",
}

// Result is a single raw search result.
type Result struct {
	URL     string `json:"url"`
	Title   string `json:"title"`
	Snippet string `json:"snippet"`
}

// Searcher is the interface for executing queries.
type Searcher interface {
	Search(ctx context.Context, query string) ([]Result, error)
}

// Client implements Searcher with robust scraping policies.
type Client struct {
	httpCl      *http.Client
	maxHits     int
	delayMin    time.Duration
	delayMax    time.Duration
	maxRetries  int
	backoffBase time.Duration
}

// NewClient creates a new resilient search client.
func NewClient(maxHits int) *Client {
	if maxHits <= 0 || maxHits > 10 {
		maxHits = 5
	}
	jar, _ := cookiejar.New(nil)
	return &Client{
		httpCl: &http.Client{
			Timeout: 15 * time.Second,
			Jar:     jar,
		},
		maxHits:     maxHits,
		delayMin:    500 * time.Millisecond,
		delayMax:    2000 * time.Millisecond,
		maxRetries:  3,
		backoffBase: 1 * time.Second,
	}
}

// Search executes a query with retries, UA rotation, delays, and Yahoo fallback.
func (c *Client) Search(ctx context.Context, query string) ([]Result, error) {
	if strings.TrimSpace(query) == "" {
		return nil, fmt.Errorf("search client: empty query")
	}

	// Apply random delay before request to mimic human speed
	c.sleepWithJitter(ctx)

	results, err := c.searchWithRetry(ctx, query)
	if err != nil || len(results) == 0 {
		fallbackErr := err
		if len(results) == 0 && err == nil {
			fallbackErr = fmt.Errorf("no results returned")
		}
		// Fallback to Yahoo
		c.sleepWithJitter(ctx)
		resultsYahoo, errYahoo := c.searchYahooWithRetry(ctx, query)
		if errYahoo == nil && len(resultsYahoo) > 0 {
			return resultsYahoo, nil
		}
		if errYahoo != nil {
			return nil, fmt.Errorf("search client: DDG failed (%w) and Yahoo failed (%v)", fallbackErr, errYahoo)
		}
		return nil, fmt.Errorf("search client: both search engines returned 0 results")
	}

	return results, nil
}

func (c *Client) sleepWithJitter(ctx context.Context) {
	delta := c.delayMax - c.delayMin
	var delay time.Duration
	if delta <= 0 {
		delay = c.delayMin
	} else {
		delay = c.delayMin + time.Duration(rand.Int63n(int64(delta)))
	}
	select {
	case <-ctx.Done():
	case <-time.After(delay):
	}
}

func (c *Client) searchWithRetry(ctx context.Context, query string) ([]Result, error) {
	var lastErr error
	backoff := c.backoffBase

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			// Backoff wait
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
			backoff *= 2
		}

		results, err := c.searchDDG(ctx, query)
		if err == nil {
			return results, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (c *Client) searchYahooWithRetry(ctx context.Context, query string) ([]Result, error) {
	var lastErr error
	backoff := c.backoffBase

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff):
			}
			backoff *= 2
		}

		results, err := c.searchYahoo(ctx, query)
		if err == nil {
			return results, nil
		}
		lastErr = err
	}
	return nil, lastErr
}

func (c *Client) searchDDG(ctx context.Context, query string) ([]Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ddgEndpoint, nil)
	if err != nil {
		return nil, err
	}

	q := req.URL.Query()
	q.Set("q", query)
	q.Set("kl", "us-en")
	q.Set("kp", "-1")
	req.URL.RawQuery = q.Encode()

	// Rotate User-Agent
	ua := userAgents[rand.Intn(len(userAgents))]
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "en-US,en;q=0.5")

	resp, err := c.httpCl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("duckduckgo returned HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return nil, err
	}

	return c.parseDDG(body)
}

func (c *Client) parseDDG(body []byte) ([]Result, error) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(body)))
	if err != nil {
		return nil, err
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

func (c *Client) searchYahoo(ctx context.Context, query string) ([]Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, yahooEndpoint, nil)
	if err != nil {
		return nil, err
	}

	q := req.URL.Query()
	q.Set("p", query)
	req.URL.RawQuery = q.Encode()

	ua := userAgents[rand.Intn(len(userAgents))]
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := c.httpCl.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("yahoo returned HTTP %d", resp.StatusCode)
	}

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return nil, err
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

		// Prevent duplicate URLs in local list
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
