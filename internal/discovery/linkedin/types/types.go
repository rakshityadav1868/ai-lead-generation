package types

import "time"

type DiscoveredURL struct {
	URL          string    `json:"url"`
	Type         string    `json:"type"`          // "company" | "post"
	SourceQuery  string    `json:"source_query"`
	Source       string    `json:"source"`        // e.g. "LinkedIn Company Search"
	DiscoveredAt time.Time `json:"discovered_at"`
}

type RawPage struct {
	URL         string    `json:"url"`
	HTML        string    `json:"html"`
	Type        string    `json:"type"` // "company" | "post"
	FetchedAt   time.Time `json:"fetched_at"`
	SourceQuery string    `json:"source_query"`
}

type SearchType string

const (
	SearchTypeCompany SearchType = "company"
	SearchTypePost    SearchType = "post"
)

type SearchConfig struct {
	MaxPages       int `json:"max_pages"`
	MinDelay       int `json:"min_delay"` // seconds
	MaxDelay       int `json:"max_delay"` // seconds
	RetryCount     int `json:"retry_count"`
	ScrollCount    int `json:"scroll_count"`
	ResultsPerPage int `json:"results_per_page"`
}

type PlannerStrategy struct {
	VendorSummary   string          `json:"vendor_summary"`
	CompanyQueries  []QueryStrategy `json:"company_queries"`
	PostQueries     []QueryStrategy `json:"post_queries"`
	MaxCrawlDepth   int             `json:"max_crawl_depth"`
	MaxPages        int             `json:"max_pages"`
	PriorityBuckets []string        `json:"priority_buckets"`
}

type QueryStrategy struct {
	Query                 string   `json:"query"`
	Priority              string   `json:"priority"`              // "High" | "Medium" | "Low"
	ExpectedCompanyCount  int      `json:"expected_company_count"` // (For company queries)
	ExpectedPostCount     int      `json:"expected_post_count"`    // (For post queries)
	ExpectedEvidence      []string `json:"expected_evidence"`
	ExpectedBuyingSignals []string `json:"expected_buying_signals"`
}

type JournalEntry struct {
	CompanyName      string            `json:"company_name"`
	LinkedInURL      string            `json:"linkedin_url"`
	FoundByQuery     string            `json:"found_by_query"`
	DiscoverySources []string          `json:"discovery_sources"`
	CollectorURL     string            `json:"collector_url"`
	FetchedAt        time.Time         `json:"fetched_at"`
	ParsedMetadata   map[string]string `json:"parsed_metadata"`
	ExtractedSignals []string          `json:"extracted_signals"`
	Priority         int               `json:"priority"`
	Confidence       int               `json:"confidence"`
	Reasoning        string            `json:"reasoning"`
	NeedsResearch    bool              `json:"needs_research"`
	GraphNodeID      string            `json:"graph_node_id"`
}
