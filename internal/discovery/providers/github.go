package providers

import (
	"context"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

type GitHubProvider struct{}

func (p *GitHubProvider) Name() string {
	return "GitHub"
}

func (p *GitHubProvider) Confidence() float64 {
	return 0.85
}

func (p *GitHubProvider) Parse(ctx context.Context, results []search.Result) ([]CandidateCompany, error) {
	var companies []CandidateCompany
	for _, r := range results {
		if !strings.Contains(r.URL, "github.com/") {
			continue
		}

		// Avoid common utility github URLs
		lowerURL := strings.ToLower(r.URL)
		if strings.Contains(lowerURL, "/search") ||
			strings.Contains(lowerURL, "/features") ||
			strings.Contains(lowerURL, "/pricing") ||
			strings.Contains(lowerURL, "/trending") ||
			strings.Contains(lowerURL, "/about") ||
			strings.Contains(lowerURL, "/contact") ||
			strings.Contains(lowerURL, "/login") ||
			strings.Contains(lowerURL, "/join") {
			continue
		}

		parts := strings.Split(r.URL, "github.com/")
		if len(parts) < 2 {
			continue
		}
		slug := parts[1]
		if idx := strings.Index(slug, "/"); idx >= 0 {
			slug = slug[:idx]
		}
		if slug == "" {
			continue
		}

		name := CleanNameFromSlug(slug)
		if name == "" {
			name = CleanName(r.Title, []string{"GitHub", "Repository"})
		}
		// GitHub org website is often in the snippet, or fallback to github pages
		website := ExtractWebsite(r.Title, r.Snippet, "")
		if website == "" {
			website = "https://" + slug + ".github.io"
		}

		companies = append(companies, CandidateCompany{
			Name:        name,
			Website:     website,
			Description: r.Snippet,
			Industry:    "Open Source Technology",
			Employees:   "1-10",
			Funding:     "Pre-Seed",
			Location:    "Global",
			Confidence:  p.Confidence(),
			Provider:    p.Name(),
			ProviderURL: r.URL,
		})
	}
	return companies, nil
}
