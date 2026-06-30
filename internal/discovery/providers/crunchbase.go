package providers

import (
	"context"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

type CrunchbaseProvider struct{}

func (p *CrunchbaseProvider) Name() string {
	return "Crunchbase"
}

func (p *CrunchbaseProvider) Confidence() float64 {
	return 0.92
}

func (p *CrunchbaseProvider) Parse(ctx context.Context, results []search.Result) ([]CandidateCompany, error) {
	var companies []CandidateCompany
	for _, r := range results {
		// Verify URL belongs to Crunchbase organization
		if !strings.Contains(r.URL, "crunchbase.com/organization/") && !strings.Contains(r.URL, "crunchbase.com/org/") {
			continue
		}

		// Extract organization slug
		slug := ""
		parts := strings.Split(r.URL, "/organization/")
		if len(parts) < 2 {
			parts = strings.Split(r.URL, "/org/")
		}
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
			name = CleanName(r.Title, []string{"Crunchbase Organization Profile", "Crunchbase", "Company Profile"})
		}
		website := ExtractWebsite(r.Title, r.Snippet, slug)
		employees := ExtractEmployees(r.Snippet)
		funding := ExtractFunding(r.Snippet)

		companies = append(companies, CandidateCompany{
			Name:        name,
			Website:     website,
			Description: r.Snippet,
			Industry:    "Technology", // general default, scored/updated later
			Employees:   employees,
			Funding:     funding,
			Location:    "United States", // fallback
			Confidence:  p.Confidence(),
			Provider:    p.Name(),
			ProviderURL: r.URL,
		})
	}
	return companies, nil
}
