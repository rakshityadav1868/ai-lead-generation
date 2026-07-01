package entity_test

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/entity"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

func TestExtractor_Extract(t *testing.T) {
	ext := entity.New(nil) // no LLM provider needed for deterministic paths
	ctx := context.Background()

	tests := []struct {
		name        string
		res         search.Result
		pageType    classifier.PageType
		provider    string
		expected    string
		expectCount int
	}{
		{
			name: "crunchbase organization slug",
			res: search.Result{
				URL:     "https://crunchbase.com/organization/parallel-ai",
				Title:   "Parallel AI Profile",
				Snippet: "Startup info...",
			},
			pageType:    classifier.CompanyProfile,
			provider:    "Crunchbase",
			expected:    "Parallel Ai",
			expectCount: 1,
		},
		{
			name: "ycombinator companies slug",
			res: search.Result{
				URL:     "https://ycombinator.com/companies/exa-ai",
				Title:   "Exa AI profile",
				Snippet: "AI search engine...",
			},
			pageType:    classifier.CompanyProfile,
			provider:    "YC",
			expected:    "Exa Ai",
			expectCount: 1,
		},
		{
			name: "linkedin company slug",
			res: search.Result{
				URL:     "https://linkedin.com/company/workos",
				Title:   "WorkOS on LinkedIn",
				Snippet: "SSO for B2B SaaS...",
			},
			pageType:    classifier.CompanyProfile,
			provider:    "LinkedIn",
			expected:    "Workos",
			expectCount: 1,
		},
		{
			name: "github organization extraction",
			res: search.Result{
				URL:     "https://github.com/supabase",
				Title:   "Supabase org on GitHub",
				Snippet: "Open source databases...",
			},
			pageType:    classifier.CompanyProfile,
			provider:    "GitHub",
			expected:    "Supabase",
			expectCount: 1,
		},
		{
			name: "homepage domain extraction",
			res: search.Result{
				URL:     "https://clerk.com/",
				Title:   "Clerk | Auth Platform",
				Snippet: "Clerk helps you add authentication...",
			},
			pageType:    classifier.CompanyHomepage,
			provider:    "Google",
			expected:    "Clerk",
			expectCount: 1,
		},
		{
			name: "regex title parsing (NER)",
			res: search.Result{
				URL:     "https://dev.to/some-article",
				Title:   "Supabase Technologies Inc provides amazing backend databases",
				Snippet: "Supabase is a database service...",
			},
			pageType:    classifier.Blog,
			provider:    "Google",
			expected:    "Supabase Technologies Inc",
			expectCount: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ext.Extract(ctx, tt.res, tt.pageType, "query text", tt.provider, "")
			if len(got) != tt.expectCount {
				t.Fatalf("expected %d mention, got %d", tt.expectCount, len(got))
			}
			if len(got) > 0 && got[0].Company != tt.expected {
				t.Errorf("expected company %q, got %q", tt.expected, got[0].Company)
			}
			if len(got) > 0 {
				if got[0].MentionConfidence == 0 {
					t.Error("expected positive MentionConfidence")
				}
				if got[0].QueryString != "query text" {
					t.Errorf("expected QueryString 'query text', got %q", got[0].QueryString)
				}
				if got[0].Provider != tt.provider {
					t.Errorf("expected Provider %q, got %q", tt.provider, got[0].Provider)
				}
			}
		})
	}
}
