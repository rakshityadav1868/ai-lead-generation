package enrichment

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/cleaner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/markdown"
)

const (
	maxBodyBytes = 1 * 1024 * 1024 // 1 MB per page, matching market/collector
	maxMarkdown  = 8000            // chars - keeps LLM prompts manageable
)

// FetchedPage is a downloaded, cleaned page.
type FetchedPage struct {
	URL      string
	Title    string
	Markdown string
	Links    []string // absolute same-host links found on the page
}

// Fetcher downloads and cleans a single page. Seam interface for tests.
type Fetcher interface {
	Fetch(ctx context.Context, pageURL string) (*FetchedPage, error)
}

// HTTPFetcher is the production Fetcher, reusing the crawler's cleaner and
// markdown converter.
type HTTPFetcher struct {
	client      *http.Client
	cleaner     cleaner.Cleaner
	mdConverter markdown.Converter
}

// NewHTTPFetcher creates an HTTPFetcher.
func NewHTTPFetcher(timeout time.Duration) (*HTTPFetcher, error) {
	mdConv, err := markdown.New()
	if err != nil {
		return nil, fmt.Errorf("enrichment: init markdown converter: %w", err)
	}
	return &HTTPFetcher{
		client:      &http.Client{Timeout: timeout},
		cleaner:     cleaner.New(),
		mdConverter: mdConv,
	}, nil
}

// Fetch downloads the page, cleans it, converts to markdown, and extracts
// same-host links (used to discover /pricing, /about, ... from the homepage).
func (f *HTTPFetcher) Fetch(ctx context.Context, pageURL string) (*FetchedPage, error) {
	u := strings.TrimSpace(pageURL)
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "https://" + u
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("enrichment: build request: %w", err)
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; EnrichmentEngineBot/1.0)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	resp, err := f.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("enrichment: fetch %s: %w", u, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("enrichment: fetch %s: HTTP %d", u, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, fmt.Errorf("enrichment: read body: %w", err)
	}
	html := string(body)

	doc, docErr := goquery.NewDocumentFromReader(strings.NewReader(html))
	title := ""
	var links []string
	if docErr == nil {
		title = strings.TrimSpace(doc.Find("title").First().Text())
		links = extractSameHostLinks(doc, resp.Request.URL)
	}

	cleaned, err := f.cleaner.Clean(html)
	md := ""
	if err == nil {
		if converted, convErr := f.mdConverter.Convert(cleaned.CleanedHTML); convErr == nil {
			md = converted
		}
	}
	if md == "" { // cleaning failed - degrade to raw text extraction
		if docErr == nil {
			md = strings.TrimSpace(doc.Find("body").Text())
		}
	}
	if len(md) > maxMarkdown {
		md = md[:maxMarkdown]
	}

	return &FetchedPage{URL: resp.Request.URL.String(), Title: title, Markdown: md, Links: links}, nil
}

func extractSameHostLinks(doc *goquery.Document, base *url.URL) []string {
	seen := make(map[string]bool)
	var links []string
	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		href, _ := s.Attr("href")
		ref, err := url.Parse(strings.TrimSpace(href))
		if err != nil {
			return
		}
		abs := base.ResolveReference(ref)
		if abs.Host != base.Host {
			return
		}
		abs.Fragment = ""
		abs.RawQuery = ""
		link := abs.String()
		if !seen[link] {
			seen[link] = true
			links = append(links, link)
		}
	})
	return links
}
