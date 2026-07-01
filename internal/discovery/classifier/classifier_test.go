package classifier_test

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

func TestClassifier_Classify(t *testing.T) {
	c := classifier.New()
	ctx := context.Background()

	tests := []struct {
		name     string
		res      search.Result
		expected classifier.PageType
	}{
		{
			name: "reddit url",
			res: search.Result{
				URL:     "https://www.reddit.com/r/golang/comments/12345/my_question",
				Title:   "Any library for search?",
				Snippet: "Looking for recommendations...",
			},
			expected: classifier.RedditDiscussion,
		},
		{
			name: "hackernews url",
			res: search.Result{
				URL:     "https://news.ycombinator.com/item?id=4329048",
				Title:   "Show HN: Exa",
				Snippet: "Exa is a search engine...",
			},
			expected: classifier.HackerNewsDiscussion,
		},
		{
			name: "edu domain",
			res: search.Result{
				URL:     "https://cs.stanford.edu/research",
				Title:   "Stanford CS",
				Snippet: "Research projects...",
			},
			expected: classifier.University,
		},
		{
			name: "gov domain",
			res: search.Result{
				URL:     "https://nasa.gov/news",
				Title:   "NASA updates",
				Snippet: "Space updates...",
			},
			expected: classifier.Government,
		},
		{
			name: "github repository",
			res: search.Result{
				URL:     "https://github.com/clerk/clerk-go",
				Title:   "clerk/clerk-go: Go SDK for Clerk",
				Snippet: "Clerk Go library...",
			},
			expected: classifier.OSSProject,
		},
		{
			name: "crunchbase organization profile",
			res: search.Result{
				URL:     "https://www.crunchbase.com/organization/clerk",
				Title:   "Clerk organization profile",
				Snippet: "Clerk raised Series A...",
			},
			expected: classifier.FundingProfile,
		},
		{
			name: "ycombinator company profile",
			res: search.Result{
				URL:     "https://www.ycombinator.com/companies/exa",
				Title:   "Exa YC profile",
				Snippet: "Exa is building AI search...",
			},
			expected: classifier.CompanyProfile,
		},
		{
			name: "blog path",
			res: search.Result{
				URL:     "https://clerk.com/blog/auth-best-practices",
				Title:   "Authentication best practices",
				Snippet: "Implementing auth...",
			},
			expected: classifier.Blog,
		},
		{
			name: "docs path",
			res: search.Result{
				URL:     "https://clerk.com/docs/quickstart",
				Title:   "Clerk Go Quickstart",
				Snippet: "Getting started...",
			},
			expected: classifier.Documentation,
		},
		{
			name: "comparison path",
			res: search.Result{
				URL:     "https://auth0.com/blog/auth0-vs-clerk",
				Title:   "Auth0 vs Clerk comparison",
				Snippet: "Comparing identity providers...",
			},
			expected: classifier.Comparison,
		},
		{
			name: "company homepage",
			res: search.Result{
				URL:     "https://clerk.com/",
				Title:   "Clerk | Authentication Platform",
				Snippet: "The easiest way to add auth...",
			},
			expected: classifier.CompanyHomepage,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := c.Classify(ctx, tt.res)
			if got != tt.expected {
				t.Errorf("expected %q, got %q", tt.expected, got)
			}
		})
	}
}
