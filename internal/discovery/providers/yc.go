package providers

import (
	"context"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

type YCProvider struct{}

func (p *YCProvider) Name() string {
	return "YC"
}

func (p *YCProvider) Confidence() float64 {
	return 0.95
}

func (p *YCProvider) Parse(ctx context.Context, results []search.Result) ([]CandidateCompany, error) {
	var companies []CandidateCompany
	for _, r := range results {
		if !strings.Contains(r.URL, "ycombinator.com/companies/") {
			continue
		}

		slug := ""
		parts := strings.Split(r.URL, "/companies/")
		if len(parts) >= 2 {
			slug = parts[1]
			if idx := strings.Index(slug, "/"); idx >= 0 {
				slug = slug[:idx]
			}
			if idx := strings.Index(slug, "?"); idx >= 0 {
				slug = slug[:idx]
			}
		}

		name := CleanNameFromSlug(slug)
		if name == "" {
			name = CleanName(r.Title, []string{"Y Combinator", "YC Company Profile"})
		}
		website := ExtractWebsite(r.Title, r.Snippet, slug)
		employees := ExtractEmployees(r.Snippet)

		companies = append(companies, CandidateCompany{
			Name:        name,
			Website:     website,
			Description: r.Snippet,
			Industry:    "Technology",
			Employees:   employees,
			Funding:     "Seed", // YC defaults to Seed stage
			Location:    "United States",
			Confidence:  p.Confidence(),
			Provider:    p.Name(),
			ProviderURL: r.URL,
		})
	}
	return companies, nil
}
