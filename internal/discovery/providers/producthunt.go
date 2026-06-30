package providers

import (
	"context"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

type ProductHuntProvider struct{}

func (p *ProductHuntProvider) Name() string {
	return "Product Hunt"
}

func (p *ProductHuntProvider) Confidence() float64 {
	return 0.88
}

func (p *ProductHuntProvider) Parse(ctx context.Context, results []search.Result) ([]CandidateCompany, error) {
	var companies []CandidateCompany
	for _, r := range results {
		if !strings.Contains(r.URL, "producthunt.com/products/") && !strings.Contains(r.URL, "producthunt.com/posts/") {
			continue
		}

		slug := ""
		if parts := strings.Split(r.URL, "/products/"); len(parts) >= 2 {
			slug = parts[1]
		} else if parts := strings.Split(r.URL, "/posts/"); len(parts) >= 2 {
			slug = parts[1]
		}
		if idx := strings.Index(slug, "/"); idx >= 0 {
			slug = slug[:idx]
		}
		if idx := strings.Index(slug, "?"); idx >= 0 {
			slug = slug[:idx]
		}

		name := CleanNameFromSlug(slug)
		if name == "" {
			name = CleanName(r.Title, []string{"Product Hunt", "PH"})
		}
		website := ExtractWebsite(r.Title, r.Snippet, slug)

		companies = append(companies, CandidateCompany{
			Name:        name,
			Website:     website,
			Description: r.Snippet,
			Industry:    "Technology",
			Employees:   "1-10", // PH products are usually early stage
			Funding:     "Pre-Seed",
			Location:    "United States",
			Confidence:  p.Confidence(),
			Provider:    p.Name(),
			ProviderURL: r.URL,
		})
	}
	return companies, nil
}
