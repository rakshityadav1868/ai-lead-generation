// Package news is a provider for company news signals - funding rounds and
// other buying/intent events pulled from news sources.
package news

import (
	"context"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// Provider surfaces news-derived signals (funding, expansion). HTTP only.
type Provider struct{}

// New builds the news provider.
func New() *Provider { return &Provider{} }

func (p *Provider) Name() string { return "news" }

// Capabilities: funding events + general news signals.
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.FindFunding,
	}
}

type rssResponse struct {
	XMLName xml.Name `xml:"rss"`
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
}

type rssItem struct {
	Title   string `xml:"title"`
	Link    string `xml:"link"`
	PubDate string `xml:"pubDate"`
}

// Regex to capture:
// 1. Company Name (Title-cased words at start or surrounded by spaces)
// 2. Funding Amount (optional, e.g. $10M, 15 million, etc.)
// 3. Funding Round/Keyword (seed, series A/B/C, funding, capital, etc.)
var fundingRegex = regexp.MustCompile(`(?i)\b([A-Z][a-zA-Z0-9\-\.]+)\b\s+(?:raises|raised|secures|secured|announces|announced|closes|closed|grabs|grabbed|gets|got|obtains|obtained|launches|launched|seeks|seeking)\s+(?:a\s+)?(\$[0-9.]+[MKBmkb]?|[0-9.]+\s+million|[0-9.]+\s+billion)?\s*(?:in\s+)?\b(seed|series\s+[A-Z]|funding|capital|investment|grant|equity)\b`)

// Fetch queries Google News RSS search for active funding news, parsing them into companies.
func (p *Provider) Fetch(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	if req.Capability != provider.FindFunding {
		return provider.FetchResult{}, nil
	}

	// Build search query based on ICP keywords/industries or generic B2B funding
	searchQuery := "raised seed OR Series A OR Series B OR secures funding"
	if len(req.ICP.Industries) > 0 {
		// Append primary industry to focus results
		searchQuery += " " + req.ICP.Industries[0]
	}

	u := "https://news.google.com/rss/search?q=" + url.QueryEscape(searchQuery) + "&hl=en-US&gl=US&ceid=US:en"
	httpReq, err := http.NewRequestWithContext(ctx, "GET", u, nil)
	if err != nil {
		return provider.FetchResult{}, fmt.Errorf("news: new request: %w", err)
	}

	resp, err := http.DefaultClient.Do(httpReq)
	if err != nil {
		return provider.FetchResult{}, fmt.Errorf("news: fetch RSS: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return provider.FetchResult{}, fmt.Errorf("news: RSS returned status %d", resp.StatusCode)
	}

	var rss rssResponse
	if err := xml.NewDecoder(resp.Body).Decode(&rss); err != nil {
		return provider.FetchResult{}, fmt.Errorf("news: decode RSS: %w", err)
	}

	var companies []provider.Company
	for _, item := range rss.Channel.Items {
		// Clean publisher from title (e.g. "Ramp raises $150M - TechCrunch" -> "Ramp raises $150M")
		titleClean := item.Title
		if idx := strings.LastIndex(item.Title, " - "); idx != -1 {
			titleClean = item.Title[:idx]
		}

		matches := fundingRegex.FindStringSubmatch(titleClean)
		if len(matches) < 4 {
			continue
		}

		companyName := strings.TrimSpace(matches[1])
		amount := strings.TrimSpace(matches[2])
		round := strings.TrimSpace(matches[3])

		if companyName == "" {
			continue
		}

		// Parse publication date
		pubDate := time.Now()
		if parsed, err := time.Parse(time.RFC1123Z, item.PubDate); err == nil {
			pubDate = parsed
		} else if parsed, err := time.Parse(time.RFC1123, item.PubDate); err == nil {
			pubDate = parsed
		}

		domain := strings.ToLower(companyName) + ".com"
		// remove characters not valid in domain names
		domain = regexp.MustCompile(`[^a-z0-9\-\.]`).ReplaceAllString(domain, "")

		c := provider.Company{
			Name:         companyName,
			Website:      "https://www." + domain,
			Domain:       domain,
			Headquarters: "Global",
			Confidence:   0.8,
			Signals: []provider.Signal{{
				Kind:       provider.SignalFunding,
				Text:       fmt.Sprintf("Recently funded: %s raised %s in %s", companyName, amount, round),
				URL:        item.Link,
				Source:     "google-news-rss",
				ObservedAt: pubDate,
				Confidence: 0.8,
			}},
		}

		companies = append(companies, c)
	}

	return provider.FetchResult{
		Companies: companies,
	}, nil
}
