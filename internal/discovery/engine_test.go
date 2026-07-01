package discovery

import (
	"context"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
)

func TestNormalizer(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"https://linkedin.com/company/openai", "https://www.linkedin.com/company/openai"},
		{"https://linkedin.com/company/openai/", "https://www.linkedin.com/company/openai"},
		{"https://www.linkedin.com/company/openai?trk=miniCompany", "https://www.linkedin.com/company/openai"},
		{"https://linkedin.com/company/openai/about/", "https://www.linkedin.com/company/openai"},
		{"https://www.linkedin.com/posts/clerk-dev_figma-migration-activity-874284729487192?trk=xyz", "https://www.linkedin.com/posts/clerk-dev_figma-migration-activity-874284729487192"},
	}

	for _, tc := range tests {
		got := normalizer.NormalizeURL(tc.input)
		if got != tc.expected {
			t.Errorf("NormalizeURL(%q) = %q; expected %q", tc.input, got, tc.expected)
		}
	}
}

func TestMerge(t *testing.T) {
	c1 := merge.CandidateCompany{
		Name:          "Clerk",
		LinkedInURL:   "https://www.linkedin.com/company/clerk",
		WebsiteDomain: "clerk.com",
		Location:      "Unknown",
		EmployeeCount: "51-200",
		DiscoverySources: []string{"LinkedIn Company Search"},
		Evidences:      nil,
	}

	c2 := merge.CandidateCompany{
		Name:          "Clerk Inc.",
		LinkedInURL:   "https://www.linkedin.com/company/clerk",
		WebsiteDomain: "clerk.com",
		Location:      "San Francisco, CA",
		EmployeeCount: "Unknown",
		DiscoverySources: []string{"LinkedIn Post Search"},
		Posts: []parser.PostEntity{
			{URL: "https://www.linkedin.com/posts/clerk-dev_figma-migration", Publisher: "Marcus", PostText: "migrating Canva to Figma"},
		},
	}

	merged := merge.Merge([]merge.CandidateCompany{c1, c2})
	if len(merged) != 1 {
		t.Fatalf("expected 1 merged company, got %d", len(merged))
	}

	m := merged[0]
	if m.Name != "Clerk Inc." {
		t.Errorf("expected Name to be Clerk Inc., got %q", m.Name)
	}
	if m.Location != "San Francisco, CA" {
		t.Errorf("expected Location SF, got %q", m.Location)
	}
	if m.EmployeeCount != "51-200" {
		t.Errorf("expected EmployeeCount 51-200, got %q", m.EmployeeCount)
	}
	if len(m.DiscoverySources) != 2 {
		t.Errorf("expected 2 discovery sources, got %d", len(m.DiscoverySources))
	}
}

func TestSignalExtractor(t *testing.T) {
	mockProv := llm.NewMockProvider()
	se := extractor.New(mockProv)

	post := parser.PostEntity{
		URL:       "https://www.linkedin.com/posts/clerk-dev_figma-migration-activity-874284729487192",
		Publisher: "Clerk Design Team",
		Timestamp: time.Now(),
		PostText:  "We are migrating our templates from Canva to Figma and hiring designers.",
	}

	signals, err := se.ExtractFromPost(context.Background(), post)
	if err != nil {
		t.Fatalf("extractor failed: %v", err)
	}

	hasFigma := false
	hasCanva := false
	for _, tech := range signals.Technologies {
		if tech == "Figma" {
			hasFigma = true
		}
		if tech == "Canva" {
			hasCanva = true
		}
	}
	if !hasFigma || !hasCanva {
		t.Errorf("expected tech to contain Figma and Canva, got %v", signals.Technologies)
	}

	if len(signals.Hiring) == 0 {
		t.Error("expected hiring triggers to be parsed")
	}
}

func TestParsers(t *testing.T) {
	pageCompany := types.RawPage{
		URL:  "https://www.linkedin.com/company/clerk",
		HTML: "<!-- MOCK COMPANY PAGE FOR https://www.linkedin.com/company/clerk -->",
		Type: "company",
	}

	comp := parser.ParseCompany(pageCompany)
	if comp.Name != "Clerk" {
		t.Errorf("expected company name Clerk, got %q", comp.Name)
	}

	pagePost := types.RawPage{
		URL:  "https://www.linkedin.com/posts/clerk-dev_figma-migration",
		HTML: "<!-- MOCK POST PAGE FOR https://www.linkedin.com/posts/clerk-dev_figma-migration -->",
		Type: "post",
	}

	post := parser.ParsePost(pagePost)
	if post.Company != "Clerk" {
		t.Errorf("expected post company Clerk, got %q", post.Company)
	}
}
