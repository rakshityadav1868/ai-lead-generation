package search

import (
	"context"
	"fmt"
	"os"
	"strings"

	msearch "github.com/rakshityadav1868/ai-lead-generation/internal/market/search"
)

type Result struct {
	URL     string
	Title   string
	Snippet string
}

type Searcher struct {
	client *msearch.Client
	mock   bool
}

func New(resultsPerQuery int) *Searcher {
	mockEnv := strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true"
	return &Searcher{
		client: msearch.New(resultsPerQuery),
		mock:   mockEnv,
	}
}

func (s *Searcher) Search(ctx context.Context, query string) ([]Result, error) {
	if s.mock {
		return s.getMockResults(query), nil
	}

	res, err := s.client.Search(query)
	if err != nil {
		return nil, fmt.Errorf("search: %w", err)
	}

	out := make([]Result, len(res))
	for i, r := range res {
		out[i] = Result{
			URL:     r.URL,
			Title:   r.Title,
			Snippet: r.Snippet,
		}
	}
	return out, nil
}

func (s *Searcher) getMockResults(query string) []Result {
	q := strings.ToLower(query)

	// Determine if it is a company search vs intent post search
	isPost := strings.Contains(q, "site:linkedin.com/posts/") || strings.Contains(q, "/posts/")

	var results []Result

	if isPost {
		// Mock LinkedIn Posts based on query keywords
		if strings.Contains(q, "canva") || strings.Contains(q, "figma") {
			results = append(results, Result{
				URL:     "https://www.linkedin.com/posts/clerk-dev_figma-migration-activity-874284729487192",
				Title:   "Clerk dev on LinkedIn: Figma vs Canva migration",
				Snippet: "Our design team recently completed migrating from Canva to Figma. The scaling limitations and creative bottlenecks in Canva pushed us to switch to Figma.",
			})
		}
		if strings.Contains(q, "monitor") || strings.Contains(q, "regulatory") || strings.Contains(q, "alert") || strings.Contains(q, "brand") {
			results = append(results, Result{
				URL:     "https://www.linkedin.com/posts/alex-trader_regulatory-tracking-activity-9284719283749",
				Title:   "Alex Trader on LinkedIn: Regulatory change tracking tools",
				Snippet: "Are there any modern AI-native tools to track regulatory changes and website policy diffs? We are currently using Distill.io and UptimeRobot but the setup is extremely steep.",
			})
			results = append(results, Result{
				URL:     "https://www.linkedin.com/posts/brand-manager-pr_crisis-monitoring-activity-8492817294819",
				Title:   "Brand Manager PR on LinkedIn: Best brand monitoring tools 2026",
				Snippet: "Comparing brand monitoring tools for PR. Visualping's free tier has a limit of only 2 checks per day. Looking for options with real-time webhooks or Slack notifications.",
			})
		}
		if strings.Contains(q, "hiring") || strings.Contains(q, "designer") {
			results = append(results, Result{
				URL:     "https://www.linkedin.com/posts/design-director_hiring-first-designer-activity-7477108467028103169",
				Title:   "Design Director on LinkedIn: Hiring our first product designer",
				Snippet: "We are officially hiring our first product designer at Clerk! If you have experience designing dashboards and SaaS developer interfaces, apply now.",
			})
		}
		// Fallback post mock
		if len(results) == 0 {
			results = append(results, Result{
				URL:     "https://www.linkedin.com/posts/generic-user_gtm-growth-activity-812349812349182",
				Title:   "Growth Lead on LinkedIn: Scaling GTM outbound",
				Snippet: "How are you scaling your GTM outreach? Looking for recommendations on data enrichment and discovery engines.",
			})
		}
	} else {
		// Mock LinkedIn Companies based on query keywords
		if strings.Contains(q, "marketing") || strings.Contains(q, "agency") || strings.Contains(q, "branding") {
			results = append(results, Result{
				URL:     "https://www.linkedin.com/company/brandzaha-creative-agency",
				Title:   "Brandzaha Creative Agency | LinkedIn",
				Snippet: "Brandzaha Creative Agency is a dynamic branding and digital marketing firm specializing in custom design assets and full-service campaigns.",
			})
			results = append(results, Result{
				URL:     "https://www.linkedin.com/company/sollersbranding",
				Title:   "Sollers Branding | LinkedIn",
				Snippet: "Sollers Branding provides complete branding, web design, and graphic services for small businesses and fast-growing startups.",
			})
			results = append(results, Result{
				URL:     "https://www.linkedin.com/company/branding-agency-inc",
				Title:   "Branding Agency Inc | LinkedIn",
				Snippet: "A leading international design agency with a power team of creative designers and developers.",
			})
		}
		if strings.Contains(q, "tech") || strings.Contains(q, "saas") || strings.Contains(q, "developer") || strings.Contains(q, "ai") {
			results = append(results, Result{
				URL:     "https://www.linkedin.com/company/clerk",
				Title:   "Clerk - Developer-First Auth Platform | LinkedIn",
				Snippet: "Clerk is a developer-first authentication and user management platform built for Next.js, React, and modern web frameworks.",
			})
			results = append(results, Result{
				URL:     "https://www.linkedin.com/company/framer",
				Title:   "Framer - Interactive Design Platform | LinkedIn",
				Snippet: "Framer is the design tool that does it all. Bring your creative layouts to life and generate website code instantly.",
			})
			results = append(results, Result{
				URL:     "https://www.linkedin.com/company/changedetection-io",
				Title:   "ChangeDetection.io | LinkedIn",
				Snippet: "ChangeDetection.io is the leading open source webpage change monitoring tool. Track price drops, release updates, and policy changes.",
			})
		}
		// Fallback company mock
		if len(results) == 0 {
			results = append(results, Result{
				URL:     "https://www.linkedin.com/company/generic-startup-solutions",
				Title:   "Generic Startup Solutions | LinkedIn",
				Snippet: "Generic Startup Solutions delivers B2B SaaS platform capabilities for mid-market clients looking to optimize operations.",
			})
		}
	}

	return results
}
