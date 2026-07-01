package resolver_test

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/entity"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/resolver"
)

func TestResolve_CanonicalResolutionAndValidation(t *testing.T) {
	mentions := []entity.EntityMention{
		{
			Company:           "Fire Crawl",
			SourceURL:         "https://www.crunchbase.com/organization/firecrawl",
			PageType:          classifier.CompanyProfile,
			Snippet:           "Firecrawl cleans web pages into markdown.",
			Provider:          "Crunchbase",
			MentionConfidence: 100,
			QueryString:       "query1",
		},
		{
			Company:           "Firecrawl",
			SourceURL:         "https://firecrawl.dev",
			PageType:          classifier.CompanyHomepage,
			Snippet:           "API that converts web pages to markdown.",
			Provider:          "Google",
			MentionConfidence: 95,
			QueryString:       "query2",
		},
	}

	resolved := resolver.Resolve(context.TODO(), nil, mentions)

	if len(resolved) != 1 {
		t.Fatalf("expected 1 resolved company, got %d", len(resolved))
	}

	c := resolved[0]
	if c.Name != "Firecrawl" && c.Name != "Fire Crawl" {
		t.Errorf("unexpected resolved name %q", c.Name)
	}

	if len(c.ResolvedDomains) == 0 {
		t.Fatal("expected resolved domains")
	}

	// First domain should be the homepage domain (firecrawl.dev)
	foundDev := false
	for _, rd := range c.ResolvedDomains {
		if rd.Domain == "firecrawl.dev" {
			foundDev = true
		}
	}
	if !foundDev {
		t.Error("missing 'firecrawl.dev' in resolved domains")
	}

	// Verify lifecycle statuses
	if c.DiscoveryStatus != "VERIFIED" {
		t.Errorf("expected status 'VERIFIED', got %q", c.DiscoveryStatus)
	}
	if c.DiscoveryStage != "VALIDATED" {
		t.Errorf("expected stage 'VALIDATED', got %q", c.DiscoveryStage)
	}

	// Verify evidence collection and authority mapping
	if len(c.Evidences) != 2 {
		t.Errorf("expected 2 evidence items, got %d", len(c.Evidences))
	}
}

func TestResolve_EntityCleaningAndMerging(t *testing.T) {
	// Test name cleaning and domain merging
	mentions := []entity.EntityMention{
		{
			Company:           "WorkOShttps",
			SourceURL:         "https://workos.com",
			PageType:          classifier.CompanyHomepage,
			Snippet:           "WorkOS SSO auth...",
			Provider:          "Google",
			MentionConfidence: 100,
			QueryString:       "query1",
		},
		{
			Company:           "Workos Inc.",
			SourceURL:         "https://workos.com/features",
			PageType:          classifier.CompanyProfile,
			Snippet:           "WorkOS provides enterprise features.",
			Provider:          "Google",
			MentionConfidence: 90,
			QueryString:       "query2",
		},
	}

	resolved := resolver.Resolve(context.TODO(), nil, mentions)
	if len(resolved) != 1 {
		t.Fatalf("expected 1 resolved company after cleaning and domain merging, got %d", len(resolved))
	}

	c := resolved[0]
	if c.Name != "WorkOS" && c.Name != "Workos" {
		t.Errorf("expected cleaned name WorkOS, got %q", c.Name)
	}
}

func TestResolve_InvalidEntityRejections(t *testing.T) {
	// Invalid generic concepts should be skipped entirely by DetectEntityType or IsInvalidCandidate
	mentions := []entity.EntityMention{
		{
			Company:           "Multi-Tenant SaaS Architecture",
			SourceURL:         "https://medium.com/blog/multi-tenant-saas-architecture",
			PageType:          classifier.Blog,
			Snippet:           "Guide on multi-tenant SaaS architecture.",
			Provider:          "Google",
			MentionConfidence: 90,
			QueryString:       "query1",
		},
		{
			Company:           "Best Authentication Solutions",
			SourceURL:         "https://dev.to/best-authentication-solutions",
			PageType:          classifier.Blog,
			Snippet:           "A comparison of auth solutions.",
			Provider:          "Google",
			MentionConfidence: 80,
			QueryString:       "query2",
		},
	}

	resolved := resolver.Resolve(context.TODO(), nil, mentions)
	if len(resolved) != 0 {
		t.Errorf("expected zero resolved companies for generic keywords, got %d", len(resolved))
	}
}
