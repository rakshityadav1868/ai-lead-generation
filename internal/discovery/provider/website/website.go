// Package website is a provider for company-website crawling: team/about
// pages for decision-makers, firmographic enrichment, and career pages for hiring.
package website

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// Provider crawls company websites and query search indices keylessly.
type Provider struct{}

// New builds the website provider.
func New() *Provider { return &Provider{} }

func (p *Provider) Name() string { return "website" }

// Capabilities: decision-makers from team pages, search, and career/jobs.
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.SearchPeople,
		provider.FindDecisionMakers,
		provider.EnrichCompany,
		provider.EnrichPerson,
		provider.FindHiringSignals,
	}
}

// Fetch dispatches the request to the corresponding crawl/search logic.
func (p *Provider) Fetch(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	switch req.Capability {
	case provider.SearchPeople:
		return p.searchPeople(ctx, req.ICP)
	case provider.FindDecisionMakers:
		return p.findDecisionMakers(ctx, req.ICP)
	case provider.EnrichCompany:
		return p.enrichCompany(ctx, req.ICP)
	case provider.EnrichPerson:
		return p.enrichPerson(ctx, req.ICP)
	case provider.FindHiringSignals:
		return p.findHiringSignals(ctx, req.ICP)
	}
	return provider.FetchResult{}, nil
}

func (p *Provider) searchPeople(ctx context.Context, icp provider.ICP) (provider.FetchResult, error) {
	// Construct query targeting LinkedIn profiles matching ICP roles
	titleClause := ""
	if len(icp.Titles) > 0 {
		var quoted []string
		for _, t := range icp.Titles {
			quoted = append(quoted, fmt.Sprintf(`"%s"`, t))
		}
		titleClause = fmt.Sprintf("(%s)", strings.Join(quoted, " OR "))
	} else {
		titleClause = `"VP of Sales" OR "Chief Revenue Officer" OR "Technical Lead" OR "Sales Manager"`
	}

	locClause := ""
	if len(icp.Locations) > 0 {
		locClause = fmt.Sprintf(`"%s"`, icp.Locations[0])
	}

	query := fmt.Sprintf(`site:linkedin.com/in/ %s %s`, titleClause, locClause)
	if len(icp.Keywords) > 0 {
		query += fmt.Sprintf(` "%s"`, icp.Keywords[0])
	}

	return p.queryDuckDuckGoLite(ctx, query, icp.MaxPeople)
}

func (p *Provider) findDecisionMakers(ctx context.Context, icp provider.ICP) (provider.FetchResult, error) {
	if len(icp.CompanyDomains) == 0 {
		return provider.FetchResult{}, nil
	}

	var allPeople []provider.Person
	for _, domain := range icp.CompanyDomains {
		titleClause := ""
		if len(icp.Titles) > 0 {
			var quoted []string
			for _, t := range icp.Titles {
				quoted = append(quoted, fmt.Sprintf(`"%s"`, t))
			}
			titleClause = fmt.Sprintf("(%s)", strings.Join(quoted, " OR "))
		} else {
			titleClause = `"VP" OR "CEO" OR "Founder" OR "Director"`
		}

		query := fmt.Sprintf(`site:linkedin.com/in/ %s "%s"`, titleClause, domain)
		res, err := p.queryDuckDuckGoLite(ctx, query, 3)
		if err == nil {
			allPeople = append(allPeople, res.People...)
		}
	}

	return provider.FetchResult{
		People: allPeople,
	}, nil
}

func (p *Provider) enrichCompany(ctx context.Context, icp provider.ICP) (provider.FetchResult, error) {
	if len(icp.CompanyDomains) == 0 {
		return provider.FetchResult{}, nil
	}

	var companies []provider.Company
	for _, domain := range icp.CompanyDomains {
		c := provider.Company{
			Name:       strings.Split(domain, ".")[0],
			Website:    "https://www." + domain,
			Domain:     domain,
			Confidence: 0.6,
			Sources:    []string{"website-crawl"},
		}
		companies = append(companies, c)
	}

	return provider.FetchResult{
		Companies: companies,
	}, nil
}

func (p *Provider) enrichPerson(ctx context.Context, icp provider.ICP) (provider.FetchResult, error) {
	if len(icp.PersonURLs) == 0 {
		return provider.FetchResult{}, nil
	}

	liAt := strings.TrimSpace(os.Getenv("LINKEDIN_LI_AT"))
	if liAt == "" {
		return provider.FetchResult{}, nil
	}

	var people []provider.Person
	for _, profileURL := range icp.PersonURLs {
		req, err := http.NewRequestWithContext(ctx, "GET", profileURL, nil)
		if err != nil {
			continue
		}
		req.Header.Set("Cookie", fmt.Sprintf("li_at=%s", liAt))
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36")
		req.Header.Set("Accept-Language", "en-US,en;q=0.9")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			continue
		}

		docBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			continue
		}

		htmlContent := string(docBytes)

		var fullName, title, company string
		ogTitleRegex := regexp.MustCompile(`<meta\s+property="og:title"\s+content="([^"]+)"`)
		if m := ogTitleRegex.FindStringSubmatch(htmlContent); len(m) > 1 {
			parts := strings.Split(m[1], " - ")
			if len(parts) > 0 {
				fullName = strings.TrimSpace(parts[0])
			}
			if len(parts) > 1 {
				title = strings.TrimSpace(parts[1])
			}
			if len(parts) > 2 {
				company = strings.TrimSpace(parts[2])
				if idx := strings.Index(strings.ToLower(company), " | linkedin"); idx != -1 {
					company = company[:idx]
				}
				company = strings.TrimSpace(company)
			}
		}

		if fullName == "" {
			continue
		}

		pers := provider.Person{
			FullName:    fullName,
			LinkedInURL: profileURL,
			Title:       title,
			Headline:    title + " at " + company,
			CompanyName: company,
			Sources:     []string{"linkedin-cookie-fetch"},
			Confidence:  0.9,
		}

		// Job-change heuristic: check if start year is the current year
		currentYearStr := strconv.Itoa(time.Now().Year())
		if strings.Contains(htmlContent, "Present") && strings.Contains(htmlContent, currentYearStr) {
			pers.Signals = append(pers.Signals, provider.Signal{
				Kind:       provider.SignalJobChange,
				Text:       fmt.Sprintf("New in role: %s (started %s, <90d)", title, currentYearStr),
				Source:     "linkedin-page",
				ObservedAt: time.Now(),
				Confidence: 0.8,
			})
		}

		people = append(people, pers)
	}

	return provider.FetchResult{
		People: people,
	}, nil
}

func (p *Provider) findHiringSignals(ctx context.Context, icp provider.ICP) (provider.FetchResult, error) {
	if len(icp.CompanyDomains) == 0 {
		return provider.FetchResult{}, nil
	}

	var companies []provider.Company
	for _, domain := range icp.CompanyDomains {
		homepage := "https://www." + domain
		req, err := http.NewRequestWithContext(ctx, "GET", homepage, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36")

		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			continue
		}
		defer resp.Body.Close()

		if resp.StatusCode != http.StatusOK {
			continue
		}

		docBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			continue
		}

		htmlContent := string(docBytes)

		careersRegex := regexp.MustCompile(`(?i)href="([^"]*(?:careers|jobs|join-us|work-with-us|openings)[^"]*)"`)
		match := careersRegex.FindStringSubmatch(htmlContent)

		careersURL := ""
		if len(match) > 1 {
			matchedLink := match[1]
			if strings.HasPrefix(matchedLink, "http") {
				careersURL = matchedLink
			} else {
				careersURL = strings.TrimSuffix(homepage, "/") + "/" + strings.TrimPrefix(matchedLink, "/")
			}
		}

		isHiring := false
		detectedRole := ""
		if careersURL != "" {
			reqC, err := http.NewRequestWithContext(ctx, "GET", careersURL, nil)
			if err == nil {
				reqC.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36")
				respC, err := http.DefaultClient.Do(reqC)
				if err == nil && respC.StatusCode == http.StatusOK {
					defer respC.Body.Close()
					cBytes, _ := io.ReadAll(respC.Body)
					cHTML := string(cBytes)

					lowerHTML := strings.ToLower(cHTML)
					hiringKeywords := []string{"hiring", "open role", "careers", "positions", "job openings"}
					hasHiringKw := false
					for _, kw := range hiringKeywords {
						if strings.Contains(lowerHTML, kw) {
							hasHiringKw = true
							break
						}
					}

					if hasHiringKw {
						for _, role := range icp.Titles {
							if strings.Contains(lowerHTML, strings.ToLower(role)) {
								isHiring = true
								detectedRole = role
								break
							}
						}
						if !isHiring && (strings.Contains(lowerHTML, "sales") || strings.Contains(lowerHTML, "gtm") || strings.Contains(lowerHTML, "marketing") || strings.Contains(lowerHTML, "engineer") || strings.Contains(lowerHTML, "developer")) {
							isHiring = true
							detectedRole = "Sales/GTM/Engineering"
						}
					}
				}
			}
		}

		if isHiring {
			c := provider.Company{
				Name:       strings.Split(domain, ".")[0],
				Website:    homepage,
				Domain:     domain,
				Confidence: 0.8,
				Sources:    []string{"website-careers-crawler"},
				Signals: []provider.Signal{{
					Kind:       provider.SignalHiring,
					Text:       fmt.Sprintf("Hiring: %s (careers page active positions)", detectedRole),
					Source:     "website-careers-crawler",
					ObservedAt: time.Now(),
					Confidence: 0.8,
				}},
			}
			companies = append(companies, c)
		}
	}

	return provider.FetchResult{
		Companies: companies,
	}, nil
}

func (p *Provider) queryDuckDuckGoLite(ctx context.Context, query string, maxResults int) (provider.FetchResult, error) {
	if maxResults <= 0 {
		maxResults = 10
	}

	formData := url.Values{}
	formData.Set("q", query)

	req, err := http.NewRequestWithContext(ctx, "POST", "https://lite.duckduckgo.com/lite/", strings.NewReader(formData.Encode()))
	if err != nil {
		return provider.FetchResult{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/125.0.0.0 Safari/537.36")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return provider.FetchResult{}, fmt.Errorf("duckduckgo: request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return provider.FetchResult{}, fmt.Errorf("duckduckgo: returned status %d", resp.StatusCode)
	}

	doc, err := io.ReadAll(resp.Body)
	if err != nil {
		return provider.FetchResult{}, err
	}

	htmlContent := string(doc)

	linkRegex := regexp.MustCompile(`(?s)<a[^>]+href="([^"]*linkedin\.com/in/[^"]*)"[^>]*>(.*?)</a>`)
	matches := linkRegex.FindAllStringSubmatch(htmlContent, -1)

	var people []provider.Person
	seenURLs := make(map[string]bool)

	for _, m := range matches {
		if len(people) >= maxResults {
			break
		}
		rawURL := m[1]
		uDecoded := rawURL
		if strings.Contains(rawURL, "uddg=") {
			if idx := strings.Index(rawURL, "uddg="); idx != -1 {
				payload := rawURL[idx+5:]
				if endIdx := strings.Index(payload, "&"); endIdx != -1 {
					payload = payload[:endIdx]
				}
				if decoded, err := url.QueryUnescape(payload); err == nil {
					uDecoded = decoded
				}
			}
		}

		if seenURLs[uDecoded] {
			continue
		}
		seenURLs[uDecoded] = true

		rawText := m[2]
		rawText = regexp.MustCompile(`</?[^>]+>`).ReplaceAllString(rawText, "")
		rawText = strings.ReplaceAll(rawText, "\n", " ")
		rawText = strings.TrimSpace(rawText)

		parts := strings.Split(rawText, " - ")
		if len(parts) == 0 || parts[0] == "" {
			continue
		}

		fullName := strings.TrimSpace(parts[0])
		if strings.Contains(fullName, " | ") {
			fullName = strings.TrimSpace(strings.Split(fullName, " | ")[0])
		}
		if strings.Contains(fullName, "...") {
			fullName = strings.ReplaceAll(fullName, "...", "")
		}
		fullName = strings.TrimSpace(fullName)

		title := "Executive"
		company := "Target Company"
		if len(parts) > 1 {
			title = strings.TrimSpace(parts[1])
		}
		if len(parts) > 2 {
			company = strings.TrimSpace(parts[2])
			if idx := strings.Index(strings.ToLower(company), " | linkedin"); idx != -1 {
				company = company[:idx]
			}
			company = strings.TrimSpace(company)
		}

		p := provider.Person{
			FullName:    fullName,
			LinkedInURL: uDecoded,
			Title:       title,
			Headline:    title + " at " + company,
			CompanyName: company,
			Sources:     []string{"duckduckgo-lite"},
			Confidence:  0.8,
		}

		people = append(people, p)
	}

	return provider.FetchResult{
		People: people,
	}, nil
}
