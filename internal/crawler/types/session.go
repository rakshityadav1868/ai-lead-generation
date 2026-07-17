package types

import "time"

// PageSummary is a lightweight summary of a single page, used in the
// CrawlManifest to list the top pages by importance without embedding
// full content.
type PageSummary struct {
	URL             string   `json:"url"`
	PageType        PageType `json:"page_type"`
	ImportanceScore int      `json:"importance_score"`
	WordCount       int      `json:"word_count"`
	HeadingCount    int      `json:"heading_count"`
}

// PageTypeStats aggregates statistics for all pages of a given type within
// a single crawl session.
type PageTypeStats struct {
	// Count is the number of pages of this type.
	Count int `json:"count"`
	// TopURLs contains up to 3 example URLs for this page type.
	TopURLs []string `json:"top_urls,omitempty"`
	// TotalWords is the combined word count across all pages of this type.
	TotalWords int `json:"total_words"`
}

// CrawlManifest is a deterministic summary generated after a crawl completes.
// It contains only factual, countable information - no AI reasoning.
// Downstream modules use this manifest to quickly assess crawl coverage without
// reading all page content.
type CrawlManifest struct {
	SessionID   string    `json:"session_id"`
	RootURL     string    `json:"root_url"`
	Profile     string    `json:"profile"`
	GeneratedAt time.Time `json:"generated_at"`

	// Coverage statistics
	TotalPagesCrawled    int     `json:"total_pages_crawled"`
	TotalPagesFailed     int     `json:"total_pages_failed"`
	TotalPagesSkipped    int     `json:"total_pages_skipped"`
	DiscoveredURLCount   int     `json:"discovered_url_count"`
	CrawlDurationSeconds float64 `json:"crawl_duration_seconds"`
	// CoveragePercent is DiscoveredURLCount / TotalPagesCrawled as a percentage.
	CoveragePercent float64 `json:"coverage_percent"`

	// Page type inventory
	PageTypeInventory map[PageType]PageTypeStats `json:"page_type_inventory"`

	// Key page presence flags - factual, not inferred.
	// true means a page of that type appears in the crawl results.
	HasHomepage       bool `json:"has_homepage"`
	HasPricingPage    bool `json:"has_pricing_page"`
	HasAboutPage      bool `json:"has_about_page"`
	HasFeaturesPage   bool `json:"has_features_page"`
	HasCustomersPage  bool `json:"has_customers_page"`
	HasCaseStudies    bool `json:"has_case_studies"`
	HasIntegrations   bool `json:"has_integrations"`
	HasDocumentation  bool `json:"has_documentation"`
	HasAPIDocsPage    bool `json:"has_api_docs_page"`
	HasBlogPage       bool `json:"has_blog_page"`
	HasChangelogPage  bool `json:"has_changelog_page"`
	HasCareersPage    bool `json:"has_careers_page"`
	HasSecurityPage   bool `json:"has_security_page"`
	HasFAQPage        bool `json:"has_faq_page"`
	HasContactPage    bool `json:"has_contact_page"`
	HasPrivacyPage    bool `json:"has_privacy_page"`
	HasTermsPage      bool `json:"has_terms_page"`

	// SchemaOrgTypesFound lists all distinct @type values encountered across
	// all Schema.org JSON-LD blocks in the crawl.
	SchemaOrgTypesFound []string `json:"schema_org_types_found,omitempty"`

	// TopPagesByImportance lists the top 10 pages sorted by ImportanceScore,
	// descending.
	TopPagesByImportance []PageSummary `json:"top_pages_by_importance,omitempty"`
}

// CrawlStats are collected during the crawl run.
type CrawlStats struct {
	PagesVisited      int              `json:"pages_visited"`
	PagesFailed       int              `json:"pages_failed"`
	PagesSkipped      int              `json:"pages_skipped"`
	BytesDownloaded   int64            `json:"bytes_downloaded"`
	Duration          time.Duration    `json:"duration"`
	PageTypeBreakdown map[PageType]int `json:"page_type_breakdown"`
}

// CrawlSession is the top-level output of a complete crawl run. It groups
// all results, the internal link graph, the crawl manifest, and session-level
// statistics.
type CrawlSession struct {
	SessionID   string        `json:"session_id"`
	StartURL    string        `json:"start_url"`
	Profile     string        `json:"profile"`
	StartedAt   time.Time     `json:"started_at"`
	CompletedAt *time.Time    `json:"completed_at,omitempty"`
	Results     []CrawlResult `json:"results"`
	LinkGraph   LinkGraph     `json:"link_graph"`
	Manifest    CrawlManifest `json:"manifest"`
	Stats       CrawlStats    `json:"stats"`
}
