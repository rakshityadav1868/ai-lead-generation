package types

import "time"

type DiscoveredURL struct {
	URL          string    `json:"url"`
	Type         string    `json:"type"`          // "company" | "post"
	SourceQuery  string    `json:"source_query"`
	Source       string    `json:"source"`        // e.g. "LinkedIn Company Search"
	DiscoveredAt time.Time `json:"discovered_at"`

	// Structured Metadata
	CompanyName    string            `json:"company_name,omitempty"`
	Industry       string            `json:"industry,omitempty"`
	EmployeeRange  string            `json:"employee_range,omitempty"`
	Location       string            `json:"location,omitempty"`
	Snippet        string            `json:"snippet,omitempty"`
	Followers      string            `json:"followers,omitempty"`
	SearchPosition int               `json:"search_position,omitempty"`
	Author         string            `json:"author,omitempty"`
	AuthorURL      string            `json:"author_url,omitempty"`
	Timestamp      string            `json:"timestamp,omitempty"`
	Engagement     string            `json:"engagement,omitempty"`

	// Tracking Metadata for deduplication
	FirstQuery     string   `json:"first_query,omitempty"`
	AllQueries     []string `json:"all_queries,omitempty"`
	FirstPosition  int      `json:"first_position,omitempty"`
	DiscoveryCount int      `json:"discovery_count,omitempty"`

	// Query lineage metadata
	ParentQuery     string `json:"parent_query,omitempty"`
	ExpansionType   string `json:"expansion_type,omitempty"`
	PlannerCategory string `json:"planner_category,omitempty"`
}

type RawPage struct {
	URL         string    `json:"url"`
	HTML        string    `json:"html"`
	Type        string    `json:"type"` // "company" | "post"
	FetchedAt   time.Time `json:"fetched_at"`
	SourceQuery string    `json:"source_query"`

	// Query lineage metadata
	ParentQuery     string `json:"parent_query,omitempty"`
	ExpansionType   string `json:"expansion_type,omitempty"`
	PlannerCategory string `json:"planner_category,omitempty"`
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

type BusinessUnderstanding struct {
	Sells       string `json:"sells"`
	Problems    string `json:"problems"`
	WhyBuy      string `json:"why_buy"`
	Outcomes    string `json:"outcomes"`
	Model       string `json:"model"`
	Maturity    string `json:"maturity"`
	TargetScale string `json:"target_scale"`
	Industries  string `json:"industries"`
	Departments string `json:"departments"`
}

type CustomerUnderstanding struct {
	PrimaryICP      string `json:"primary_icp"`
	SecondaryICP    string `json:"secondary_icp"`
	IcpExpansion    string `json:"icp_expansion"`
	CompanySizes    string `json:"company_sizes"`
	FundingStages   string `json:"funding_stages"`
	Revenues        string `json:"revenues"`
	EmployeeSizes   string `json:"employee_sizes"`
	Geographies     string `json:"geographies"`
	DecisionMakers  string `json:"decision_makers"`
	Champions       string `json:"champions"`
	EndUsers        string `json:"end_users"`
	BuyingCommittee string `json:"buying_committee"`
}

type DiscoveryDimensions struct {
	Industries          []string `json:"industries"`
	Technologies        []string `json:"technologies"`
	Competitors         []string `json:"competitors"`
	AlternativeProducts []string `json:"alternative_products"`
	Integrations        []string `json:"integrations"`
	JobTitles           []string `json:"job_titles"`
	PainPoints          []string `json:"pain_points"`
}

type Hypothesis struct {
	Statement             string   `json:"statement"`
	WhyMatters            string   `json:"why_matters"`
	ExpectedBuyingSignal  string   `json:"expected_buying_signal"`
	Confidence            int      `json:"confidence"`
	SearchDimensions      []string `json:"search_dimensions"`
	RecommendedCategories []string `json:"recommended_categories"`
}

type QueryGroup struct {
	Category string          `json:"category"`
	Queries  []QueryStrategy `json:"queries"`
}

type SearchBudget struct {
	CompanyQueries             int `json:"company_queries"`
	PostQueries                int `json:"post_queries"`
	MaxPagesPerQuery           int `json:"max_pages_per_query"`
	ExpectedHighConfCompanies  int `json:"expected_high_conf_companies"`
	ExpectedMedConfCompanies   int `json:"expected_med_conf_companies"`
	ExpectedLowConfCompanies   int `json:"expected_low_conf_companies"`
	ExpectedRelevantPosts      int `json:"expected_relevant_posts"`
	EstimatedDiscoveryCoverage int `json:"estimated_discovery_coverage"`
}

type PlannerStrategy struct {
	BusinessUnderstanding BusinessUnderstanding `json:"business_understanding"`
	CustomerUnderstanding CustomerUnderstanding `json:"customer_understanding"`
	DiscoveryDimensions   DiscoveryDimensions   `json:"discovery_dimensions"`
	DiscoveryHypotheses   []Hypothesis          `json:"discovery_hypotheses"`
	CompanyQueryGroups    []QueryGroup          `json:"company_query_groups"`
	PostQueryGroups       []QueryGroup          `json:"post_query_groups"`
	SearchBudget          SearchBudget          `json:"search_budget"`
	Reasoning             string                `json:"reasoning"`

	// Downstream compatibility fields
	VendorSummary   string          `json:"vendor_summary,omitempty"`
	CompanyQueries  []QueryStrategy `json:"company_queries"`
	PostQueries     []QueryStrategy `json:"post_queries"`
	MaxCrawlDepth   int             `json:"max_crawl_depth,omitempty"`
	MaxPages        int             `json:"max_pages,omitempty"`
	PriorityBuckets []string        `json:"priority_buckets,omitempty"`
}

type QueryStrategy struct {
	Query                 string   `json:"query"`
	Priority              string   `json:"priority"`              // "High" | "Medium" | "Low"
	ExpectedCompanyCount  int      `json:"expected_company_count"` // (For company queries)
	ExpectedPostCount     int      `json:"expected_post_count"`    // (For post queries)
	ExpectedEvidence      []string `json:"expected_evidence,omitempty"`
	ExpectedBuyingSignals []string `json:"expected_buying_signals,omitempty"`

	// New fields
	Category        string `json:"category,omitempty"`
	Reason          string `json:"reason,omitempty"`
	Confidence      int    `json:"confidence,omitempty"`
	ParentQuery     string `json:"parent_query,omitempty"`
	ExpansionType   string `json:"expansion_type,omitempty"`
	PlannerCategory string `json:"planner_category,omitempty"`
}

type PipelineMetrics struct {
	LinkedInCompanyQueries int           `json:"linkedin_company_queries"`
	LinkedInPostQueries    int           `json:"linkedin_post_queries"`
	CompaniesFound         int           `json:"companies_found"`
	PostsFound             int           `json:"posts_found"`
	PagesCrawled           int           `json:"pages_crawled"`
	AverageSearchTime      time.Duration `json:"average_search_time"`
	DuplicateURLsRemoved   int           `json:"duplicate_urls_removed"`
	CompaniesCollected     int           `json:"companies_collected"`
	PostsCollected         int           `json:"posts_collected"`
	TotalDuration          time.Duration `json:"total_duration"`

	// Query Expansion Metrics
	PlannerQueries            int     `json:"planner_queries"`
	ExpandedQueries           int     `json:"expanded_queries"`
	RemovedDuplicates         int     `json:"removed_duplicates"`
	ExpansionRatio            float64 `json:"expansion_ratio"`
	UniqueDiscoveryCategories int     `json:"unique_discovery_categories"`
	CoverageDiversityScore    float64 `json:"coverage_diversity_score"`
	AverageConfidence         float64 `json:"average_confidence"`
	Category   string `json:"category,omitempty"`
	Reason     string `json:"reason,omitempty"`
	Confidence int    `json:"confidence,omitempty"`

	// Query lineage metadata
	ParentQuery     string `json:"parent_query,omitempty"`
	ExpansionType   string `json:"expansion_type,omitempty"`
	PlannerCategory string `json:"planner_category,omitempty"`

	// Performance Timing Metrics
	PlannerDuration        time.Duration `json:"planner_duration"`
	QueryExpansionDuration time.Duration `json:"query_expansion_duration"`
	SearchDuration         time.Duration `json:"search_duration"`
	ParsingDuration        time.Duration `json:"parsing_duration"`
	MergeDuration          time.Duration `json:"merge_duration"`
	QualificationDuration  time.Duration `json:"qualification_duration"`

	AverageQueryTime         time.Duration  `json:"average_query_time"`
	SlowestQuery             string         `json:"slowest_query"`
	SlowestQueryTime         time.Duration  `json:"slowest_query_time"`
	FastestQuery             string         `json:"fastest_query"`
	FastestQueryTime         time.Duration  `json:"fastest_query_time"`
	NumConcurrentWorkers     int            `json:"num_concurrent_workers"`
	QueriesProcessedByWorker map[string]int `json:"queries_processed_by_worker"`
	AverageCompanyExtract    time.Duration  `json:"average_company_extract"`
	AverageCrawlTime         time.Duration  `json:"average_crawl_time"`

	// Adaptive metrics
	DiscoveryIterations      int     `json:"discovery_iterations"`
	NewCompaniesPerIteration []int   `json:"new_companies_per_iteration"`
	PlannerEfficiency        float64 `json:"planner_efficiency"`
	AdaptiveQueriesGenerated int     `json:"adaptive_queries_generated"`
	AdaptiveCompaniesFound   int     `json:"adaptive_companies_found"`
	AdaptivePostsFound       int     `json:"adaptive_posts_found"`

	// Better Search Coverage Engine metrics
	SearchQueriesExecuted   int     `json:"search_queries_executed"`
	PagesSkipped            int     `json:"pages_skipped"`
	PagesSaved              int     `json:"pages_saved"`
	AverageCompaniesPerPage float64 `json:"average_companies_per_page"`
	DuplicateRate           float64 `json:"duplicate_rate"`
	CoverageEfficiency      float64 `json:"coverage_efficiency"`
	SearchBudgetUsed        int     `json:"search_budget_used"`
	SearchBudgetRemaining   int     `json:"search_budget_remaining"`

	// Incremental Discovery metrics
	NewCompanies        int     `json:"new_companies"`
	UpdatedCompanies    int     `json:"updated_companies"`
	UnchangedCompanies  int     `json:"unchanged_companies"`
	StaleCompanies      int     `json:"stale_companies"`
	IncrementalSavings  float64 `json:"incremental_savings"`
	CompaniesSkipped    int     `json:"companies_skipped"`
	GraphUpdates        int     `json:"graph_updates"`
	DiscoveryStateSize  int     `json:"discovery_state_size"`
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

	// Qualification Engine Fields
	QualificationScore int      `json:"qualification_score,omitempty"`
	Decision           string   `json:"decision,omitempty"`
	BuyingSignals      []string `json:"buying_signals,omitempty"`
	NegativeSignals    []string `json:"negative_signals,omitempty"`
	NeedsHumanReview   bool     `json:"needs_human_review,omitempty"`
}
