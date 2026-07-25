package manifest

import (
	"sort"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// Generate produces a CrawlManifest from a completed set of crawl results.
// All calculations are deterministic - counting, sorting, and flag setting only.
// No AI reasoning is performed.
func Generate(
	sessionID string,
	rootURL string,
	profile string,
	results []types.CrawlResult,
	stats types.CrawlStats,
	discoveredURLCount int,
) types.CrawlManifest {
	m := types.CrawlManifest{
		SessionID:            sessionID,
		RootURL:              rootURL,
		Profile:              profile,
		GeneratedAt:          time.Now().UTC(),
		TotalPagesCrawled:    stats.PagesVisited,
		TotalPagesFailed:     stats.PagesFailed,
		TotalPagesSkipped:    stats.PagesSkipped,
		DiscoveredURLCount:   discoveredURLCount,
		CrawlDurationSeconds: stats.Duration.Seconds(),
		PageTypeInventory:    make(map[types.PageType]types.PageTypeStats),
	}

	// Coverage percentage
	if discoveredURLCount > 0 {
		m.CoveragePercent = float64(stats.PagesVisited) / float64(discoveredURLCount) * 100
	}

	// Collect Schema.org types across all pages
	schemaTypes := make(map[string]struct{})

	for _, r := range results {
		if r.Error != nil {
			continue
		}

		// Update page type inventory
		stats := m.PageTypeInventory[r.PageType]
		stats.Count++
		stats.TotalWords += r.QualityMetrics.WordCount
		if len(stats.TopURLs) < 3 {
			stats.TopURLs = append(stats.TopURLs, r.URL)
		}
		m.PageTypeInventory[r.PageType] = stats

		// Set presence flags
		switch r.PageType {
		case types.PageTypeHomepage:
			m.HasHomepage = true
		case types.PageTypePricing:
			m.HasPricingPage = true
		case types.PageTypeAbout:
			m.HasAboutPage = true
		case types.PageTypeFeatures:
			m.HasFeaturesPage = true
		case types.PageTypeCustomers:
			m.HasCustomersPage = true
		case types.PageTypeCaseStudies:
			m.HasCaseStudies = true
		case types.PageTypeIntegrations:
			m.HasIntegrations = true
		case types.PageTypeDocs:
			m.HasDocumentation = true
		case types.PageTypeAPIDocs:
			m.HasAPIDocsPage = true
		case types.PageTypeBlog, types.PageTypeBlogPost:
			m.HasBlogPage = true
		case types.PageTypeChangelog:
			m.HasChangelogPage = true
		case types.PageTypeCareer:
			m.HasCareersPage = true
		case types.PageTypeSecurity, types.PageTypeCompliance:
			m.HasSecurityPage = true
		case types.PageTypeFAQ:
			m.HasFAQPage = true
		case types.PageTypeContact:
			m.HasContactPage = true
		case types.PageTypePrivacy:
			m.HasPrivacyPage = true
		case types.PageTypeTerms:
			m.HasTermsPage = true
		}

		// Collect Schema.org types
		for t := range r.Metadata.SchemaOrg.TypeNames {
			schemaTypes[t] = struct{}{}
		}
	}

	// Schema.org types as sorted slice
	for t := range schemaTypes {
		m.SchemaOrgTypesFound = append(m.SchemaOrgTypesFound, t)
	}
	sort.Strings(m.SchemaOrgTypesFound)

	// Top pages by importance score (top 10)
	m.TopPagesByImportance = topPagesByImportance(results, 10)

	return m
}

// topPagesByImportance returns the top N pages sorted by ImportanceScore descending.
func topPagesByImportance(results []types.CrawlResult, n int) []types.PageSummary {
	// Filter to successful results only
	successful := make([]types.CrawlResult, 0, len(results))
	for _, r := range results {
		if r.Error == nil {
			successful = append(successful, r)
		}
	}

	// Sort by importance score descending
	sort.Slice(successful, func(i, j int) bool {
		return successful[i].ImportanceScore.Score > successful[j].ImportanceScore.Score
	})

	limit := n
	if len(successful) < limit {
		limit = len(successful)
	}

	summaries := make([]types.PageSummary, limit)
	for i := 0; i < limit; i++ {
		r := successful[i]
		summaries[i] = types.PageSummary{
			URL:             r.URL,
			PageType:        r.PageType,
			ImportanceScore: r.ImportanceScore.Score,
			WordCount:       r.QualityMetrics.WordCount,
			HeadingCount:    r.QualityMetrics.HeadingCount,
		}
	}
	return summaries
}
