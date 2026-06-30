package providers

import (
	"context"
	"net/url"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

type GoogleProvider struct{}

func (p *GoogleProvider) Name() string {
	return "Google"
}

func (p *GoogleProvider) Confidence() float64 {
	return 0.80
}

func (p *GoogleProvider) Parse(ctx context.Context, results []search.Result) ([]CandidateCompany, error) {
	var companies []CandidateCompany
	for _, r := range results {
		// Filter out directories handled by others, or major search/social entities
		lowerURL := strings.ToLower(r.URL)
		if strings.Contains(lowerURL, "crunchbase.com") ||
			strings.Contains(lowerURL, "ycombinator.com") ||
			strings.Contains(lowerURL, "producthunt.com") ||
			strings.Contains(lowerURL, "github.com") ||
			strings.Contains(lowerURL, "linkedin.com") ||
			strings.Contains(lowerURL, "twitter.com") ||
			strings.Contains(lowerURL, "x.com") ||
			strings.Contains(lowerURL, "facebook.com") ||
			strings.Contains(lowerURL, "youtube.com") ||
			strings.Contains(lowerURL, "wikipedia.org") ||
			strings.Contains(lowerURL, "medium.com") ||
			strings.Contains(lowerURL, "reddit.com") {
			continue
		}

		u, err := url.Parse(r.URL)
		if err != nil || u.Host == "" {
			continue
		}

		// The company's website is the search result URL itself.
		// Construct root URL as website
		website := u.Scheme + "://" + u.Host

		name := CleanNameFromDomain(u.Host)

		companies = append(companies, CandidateCompany{
			Name:        name,
			Website:     website,
			Description: r.Snippet,
			Industry:    "Technology",
			Employees:   "11-50",
			Funding:     "Seed",
			Location:    "United States",
			Confidence:  p.Confidence(),
			Provider:    p.Name(),
			ProviderURL: r.URL,
		})
	}
	return companies, nil
}
