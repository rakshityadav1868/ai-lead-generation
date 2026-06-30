package providers

import (
	"context"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

type Router struct {
	providers map[string]CandidateProvider
}

// NewRouter creates a Router configured with all default providers.
func NewRouter() *Router {
	cb := &CrunchbaseProvider{}
	yc := &YCProvider{}
	ph := &ProductHuntProvider{}
	gh := &GitHubProvider{}
	g := &GoogleProvider{}

	return &Router{
		providers: map[string]CandidateProvider{
			"crunchbase":   cb,
			"yc":           yc,
			"producthunt":  ph,
			"github":       gh,
			"google":       g,
		},
	}
}

// Route routes search results to their appropriate parser providers and parses them.
func (rt *Router) Route(ctx context.Context, results []search.Result) ([]CandidateCompany, error) {
	// Group results by provider matching rules
	cbResults := []search.Result{}
	ycResults := []search.Result{}
	phResults := []search.Result{}
	ghResults := []search.Result{}
	googleResults := []search.Result{}

	for _, r := range results {
		lowerURL := strings.ToLower(r.URL)
		if strings.Contains(lowerURL, "crunchbase.com") {
			cbResults = append(cbResults, r)
		} else if strings.Contains(lowerURL, "ycombinator.com") {
			ycResults = append(ycResults, r)
		} else if strings.Contains(lowerURL, "producthunt.com") {
			phResults = append(phResults, r)
		} else if strings.Contains(lowerURL, "github.com") {
			ghResults = append(ghResults, r)
		} else {
			googleResults = append(googleResults, r)
		}
	}

	var allCompanies []CandidateCompany

	if len(cbResults) > 0 {
		c, err := rt.providers["crunchbase"].Parse(ctx, cbResults)
		if err == nil {
			allCompanies = append(allCompanies, c...)
		}
	}
	if len(ycResults) > 0 {
		c, err := rt.providers["yc"].Parse(ctx, ycResults)
		if err == nil {
			allCompanies = append(allCompanies, c...)
		}
	}
	if len(phResults) > 0 {
		c, err := rt.providers["producthunt"].Parse(ctx, phResults)
		if err == nil {
			allCompanies = append(allCompanies, c...)
		}
	}
	if len(ghResults) > 0 {
		c, err := rt.providers["github"].Parse(ctx, ghResults)
		if err == nil {
			allCompanies = append(allCompanies, c...)
		}
	}
	if len(googleResults) > 0 {
		c, err := rt.providers["google"].Parse(ctx, googleResults)
		if err == nil {
			allCompanies = append(allCompanies, c...)
		}
	}

	return allCompanies, nil
}
