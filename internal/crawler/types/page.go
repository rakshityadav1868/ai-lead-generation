package types

import "time"

// PageType is a heuristic classification of a crawled page, determined from
// URL path segments and heading text. Classification is deterministic and never
// involves any AI or LLM reasoning.
type PageType string

const (
	PageTypeHomepage     PageType = "homepage"
	PageTypeAbout        PageType = "about"
	PageTypePricing      PageType = "pricing"
	PageTypeFeatures     PageType = "features"
	PageTypeCustomers    PageType = "customers"
	PageTypeCaseStudies  PageType = "case_studies"
	PageTypeIntegrations PageType = "integrations"
	PageTypeBlog         PageType = "blog"
	PageTypeBlogPost     PageType = "blog_post"
	PageTypeChangelog    PageType = "changelog"
	PageTypeDocs         PageType = "docs"
	PageTypeAPIDocs      PageType = "api_docs"
	PageTypeCareer       PageType = "careers"
	PageTypeSecurity     PageType = "security"
	PageTypeCompliance   PageType = "compliance"
	PageTypeFAQ          PageType = "faq"
	PageTypeContact      PageType = "contact"
	PageTypeTerms        PageType = "terms"
	PageTypePrivacy      PageType = "privacy"
	PageTypeResources    PageType = "resources"
	PageTypeEnterprise   PageType = "enterprise"
	PageTypeUnknown      PageType = "unknown"
)

// OpenGraphData holds Open Graph protocol metadata extracted from <meta property="og:*"> tags.
type OpenGraphData struct {
	Title       string `json:"title,omitempty"`
	Description string `json:"description,omitempty"`
	Image       string `json:"image,omitempty"`
	Type        string `json:"type,omitempty"`
	URL         string `json:"url,omitempty"`
	SiteName    string `json:"site_name,omitempty"`
}

// SchemaOrgData preserves both the raw JSON-LD blobs and a lightweight
// deterministic parse of @type → name mappings. No semantic reasoning
// is performed — only standard JSON key extraction.
type SchemaOrgData struct {
	// RawBlocks contains the raw text content of every
	// <script type="application/ld+json"> element found on the page.
	RawBlocks []string `json:"raw_blocks,omitempty"`

	// TypeNames maps @type values to their name fields, e.g.:
	//   {"Organization": "Stripe", "Product": "Stripe Payments"}
	// Only populated when a block can be parsed and contains both @type and name.
	TypeNames map[string]string `json:"type_names,omitempty"`
}

// NavigationNode represents a nested link or category folder in a website's header/navigation.
type NavigationNode struct {
	Label string           `json:"label"`
	URL   string           `json:"url,omitempty"`
	Items []NavigationNode `json:"items,omitempty"`
}

// PageMetadata aggregates all structured metadata extracted from a page's
// <head> section and structured data annotations.
type PageMetadata struct {
	Title               string           `json:"title,omitempty"`
	Description         string           `json:"description,omitempty"`
	CanonicalURL        string           `json:"canonical_url,omitempty"`
	Language            string           `json:"language,omitempty"`
	LastModified        *time.Time       `json:"last_modified,omitempty"`
	OGData              OpenGraphData    `json:"og_data,omitempty"`
	SchemaOrg           SchemaOrgData    `json:"schema_org,omitempty"`
	NavigationHierarchy []NavigationNode `json:"navigation_hierarchy,omitempty"`
}

// Heading represents a single heading element (h1–h6) extracted from the page
// in DOM order.
type Heading struct {
	// Level is the heading level, 1 for <h1> through 6 for <h6>.
	Level int `json:"level"`
	// Text is the trimmed text content of the heading.
	Text string `json:"text"`
	// Anchor is the value of the id attribute on the heading element,
	// if present. Empty string otherwise.
	Anchor string `json:"anchor,omitempty"`
}

// InternalLink represents a hyperlink discovered on a page that points to
// another page on the same domain. The EvidenceAnchor records where on the
// source page this link appeared, enabling downstream modules to reconstruct
// the site's information architecture.
type InternalLink struct {
	// TargetURL is the normalized URL of the link destination.
	TargetURL string `json:"target_url"`
	// AnchorText is the visible link text.
	AnchorText string `json:"anchor_text,omitempty"`
	// Source records where on the page this link was found.
	Source EvidenceAnchor `json:"source"`
}

// RawPage is the unprocessed output of a single HTTP fetch, passed from the
// fetcher to the parser. It contains no extracted content.
type RawPage struct {
	URL        string
	StatusCode int
	RawHTML    []byte
	// Headers preserves response headers needed for metadata extraction
	// (e.g., Last-Modified, Content-Language).
	Headers    map[string]string
	Depth      int
}

// ParsedPage is the intermediate representation produced by the parser,
// before cleaning and Markdown conversion. It holds all structured data
// extracted from the raw HTML.
type ParsedPage struct {
	URL      string
	PageType PageType
	Metadata PageMetadata
	Headings []Heading
	// BodyHTML is the raw inner HTML of the <body> element, used as input
	// to the cleaner. The full raw HTML is preserved separately in CrawlResult.
	BodyHTML         string
	InternalLinks    []InternalLink
	ExternalLinks    []string
	NavigationLabels []string
	NavigationURLs   []string
	FooterLinks      []string
	ButtonTexts      []string
	ALTTexts         []string
	// Quality and importance are computed by the parser from the full DOM,
	// before cleaning (so metrics reflect full page content).
	QualityMetrics  ContentQualityMetrics
	ImportanceScore ImportanceScore
}

// CrawlResult is the permanent record of one crawled page. It is the primary
// output unit of the crawler and is consumed by every downstream AI module.
type CrawlResult struct {
	// Identity
	URL            string    `json:"url"`
	PageType       PageType  `json:"page_type"`
	StatusCode     int       `json:"status_code"`
	CrawlDepth     int       `json:"crawl_depth"`
	CrawlTimestamp time.Time `json:"crawl_timestamp"`

	// Content — all three representations are stored so downstream modules
	// never need to re-crawl the site.
	RawHTML     string `json:"raw_html,omitempty"`
	CleanedHTML string `json:"cleaned_html,omitempty"`
	Markdown    string `json:"markdown,omitempty"`

	// Structure
	Metadata         PageMetadata   `json:"metadata"`
	Headings         []Heading      `json:"headings,omitempty"`
	InternalLinks    []InternalLink `json:"internal_links,omitempty"`
	ExternalLinks    []string       `json:"external_links,omitempty"`
	NavigationLabels []string       `json:"navigation_labels,omitempty"`
	NavigationURLs   []string       `json:"navigation_urls,omitempty"`
	FooterLinks      []string       `json:"footer_links,omitempty"`
	ButtonTexts      []string       `json:"button_texts,omitempty"`

	// Quality and importance (deterministic metrics, no AI reasoning)
	QualityMetrics  ContentQualityMetrics `json:"quality_metrics"`
	ImportanceScore ImportanceScore       `json:"importance_score"`

	// Error is nil on success.
	Error *CrawlError `json:"error,omitempty"`
}

// CrawlSource represents how a page was discovered.
type CrawlSource int

const (
	SourceHomepageNavigation CrawlSource = iota
	SourceSitemap
	SourceInternalLink
	SourceCollection
)
