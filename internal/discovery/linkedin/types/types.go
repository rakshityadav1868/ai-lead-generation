package types

import "time"

// ---------------------------------------------------------------------------
// PageKind — explicit entity classification for every LinkedIn URL / page.
// ---------------------------------------------------------------------------

// PageKind identifies the entity type of a LinkedIn page.  Every collected
// page must be classified into one of these kinds before any parsing happens.
type PageKind string

const (
	// Parseable company-like pages (go through ParseCompany).
	PageKindCompany  PageKind = "company"  // /company/<slug>
	PageKindShowcase PageKind = "showcase" // /showcase/<slug>  (same schema as company)
	PageKindSchool   PageKind = "school"   // /school/<slug>    (same schema as company)

	// Post / content pages (go through post resolution pipeline).
	PageKindPost    PageKind = "post"    // /posts/…, /company/<slug>/posts tab
	PageKindArticle PageKind = "article" // /pulse/<slug>

	// Non-company pages — rejected before CandidateCompany creation.
	PageKindPerson     PageKind = "person"     // /in/<slug>
	PageKindEvent      PageKind = "event"      // /events/<id>
	PageKindGroup      PageKind = "group"      // /groups/<id>
	PageKindNewsletter PageKind = "newsletter" // /newsletters/<id>
	PageKindPodcast    PageKind = "podcast"    // detected via title heuristic
	PageKindJob        PageKind = "job"        // /jobs/view/<id>
	PageKindLearning   PageKind = "learning"   // /learning/…

	PageKindUnknown PageKind = "unknown"
)

// ---------------------------------------------------------------------------
// ResolutionMethod — how a company was resolved from a LinkedIn post.
// ---------------------------------------------------------------------------

// ResolutionMethod describes which extraction signal was used to resolve a
// LinkedIn post to a company.  Methods are ordered by descending confidence.
type ResolutionMethod string

const (
	// Direct LinkedIn URL or author URN — highest confidence.
	ResolvedByCompanyURL    ResolutionMethod = "company_url"    // confidence 100
	ResolvedByAuthorCompany ResolutionMethod = "author_company" // confidence 100

	// Embedded structured identifiers — very high confidence.
	ResolvedByOrgURN        ResolutionMethod = "org_urn"        // confidence 95
	ResolvedByTaggedCompany ResolutionMethod = "tagged_company" // confidence 95

	// Heuristic extraction + LinkedIn search — moderate confidence.
	ResolvedByCompanyMention ResolutionMethod = "company_mention" // confidence 70

	// Domain or LLM-based — lower confidence.
	ResolvedByWebsite ResolutionMethod = "website" // confidence 60
	ResolvedByLLM     ResolutionMethod = "llm"     // confidence 60

	// Sentinel — no company resolved.
	ResolvedByNone ResolutionMethod = "none" // confidence 0
)

// ResolutionConfidence returns the canonical evidence confidence score
// associated with a given resolution method.  This value is recorded on
// PostEvidence and flows into the graph node so the merge engine and any
// future dashboard queries can weight evidence appropriately.
func ResolutionConfidence(m ResolutionMethod) int {
	switch m {
	case ResolvedByCompanyURL, ResolvedByAuthorCompany:
		return 100
	case ResolvedByOrgURN, ResolvedByTaggedCompany:
		return 95
	case ResolvedByCompanyMention:
		return 70
	case ResolvedByWebsite, ResolvedByLLM:
		return 60
	default:
		return 0
	}
}

// ---------------------------------------------------------------------------
// PostEvidence — structured evidence record from a LinkedIn post.
// ---------------------------------------------------------------------------

// PostEvidence is attached to a CandidateCompany as a structured record of
// the LinkedIn post that surfaced it.  The post is evidence for the company —
// it must never become the company's identity.
type PostEvidence struct {
	ID               string           `json:"id"` // stable hash of URL
	URL              string           `json:"url"`
	Author           string           `json:"author"`         // human name of poster
	AuthorURL        string           `json:"author_url"`     // /in/<slug> if extracted
	AuthorCompany    string           `json:"author_company"` // company name if known
	Published        time.Time        `json:"published"`
	Text             string           `json:"text"`
	BuyingSignals    []string         `json:"buying_signals"`    // intent signals from text
	Confidence       int              `json:"confidence"`        // ResolutionConfidence(Method)
	ResolutionMethod ResolutionMethod `json:"resolution_method"` // how company was resolved
}

// ---------------------------------------------------------------------------
// Original URL / page types — Type field kept as string for JSON compat.
// ---------------------------------------------------------------------------

type DiscoveredURL struct {
	URL          string    `json:"url"`
	Type         string    `json:"type"` // "company" | "post" | PageKind values
	SourceQuery  string    `json:"source_query"`
	Source       string    `json:"source"` // e.g. "LinkedIn Company Search"
	DiscoveredAt time.Time `json:"discovered_at"`

	// Structured Metadata
	CompanyName    string `json:"company_name,omitempty"`
	Industry       string `json:"industry,omitempty"`
	EmployeeRange  string `json:"employee_range,omitempty"`
	Location       string `json:"location,omitempty"`
	Snippet        string `json:"snippet,omitempty"`
	Followers      string `json:"followers,omitempty"`
	SearchPosition int    `json:"search_position,omitempty"`
	Author         string `json:"author,omitempty"`
	AuthorURL      string `json:"author_url,omitempty"`
	Timestamp      string `json:"timestamp,omitempty"`
	Engagement     string `json:"engagement,omitempty"`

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
	Type        string    `json:"type"` // "company" | "post" | PageKind values
	FetchedAt   time.Time `json:"fetched_at"`
	SourceQuery string    `json:"source_query"`

	// Structured is a JSON object the collector extracted from the *rendered*
	// DOM via in-page JavaScript. The hydrated DOM served by chromedp does not
	// contain LinkedIn's embedded Voyager <code> blobs, so for browser-collected
	// pages this is the primary, most reliable source of company metadata.
	// Empty for pages collected without the DOM extractor.
	Structured string `json:"structured_data,omitempty"`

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

	// Additional discovery dimensions (all optional) that widen recall. Kept
	// backward compatible: consumers that only read the seven fields above are
	// unaffected.
	SubIndustries     []string `json:"sub_industries,omitempty"`
	HiringKeywords    []string `json:"hiring_keywords,omitempty"`
	BuyingTriggers    []string `json:"buying_triggers,omitempty"`
	MigrationPatterns []string `json:"migration_patterns,omitempty"`
	Communities       []string `json:"communities,omitempty"`
	UseCases          []string `json:"use_cases,omitempty"`
	Regions           []string `json:"regions,omitempty"`
	Certifications    []string `json:"certifications,omitempty"`
}

// ICPProfile is the rich, structured Ideal Customer Profile produced by the
// Discovery Planner. It is the canonical buying model the platform reasons
// over; downstream engines consume it read-only. Every field is optional so
// the profile degrades gracefully when the planner cannot infer a dimension —
// absence is never fabricated. The Planner is the only component allowed to
// generate this profile (per PRD).
type ICPProfile struct {
	// Segmentation
	PrimaryICP   string `json:"primary_icp,omitempty"`
	SecondaryICP string `json:"secondary_icp,omitempty"`
	ExpansionICP string `json:"expansion_icp,omitempty"`
	NegativeICP  string `json:"negative_icp,omitempty"`

	// Firmographics
	Industries     []string `json:"industries,omitempty"`
	SubIndustries  []string `json:"sub_industries,omitempty"`
	CompanySizes   []string `json:"company_sizes,omitempty"`
	EmployeeRanges []string `json:"employee_ranges,omitempty"`
	RevenueRanges  []string `json:"revenue_ranges,omitempty"`
	FundingStages  []string `json:"funding_stages,omitempty"`
	GrowthStages   []string `json:"growth_stages,omitempty"`
	BusinessModels []string `json:"business_models,omitempty"`

	// Geography
	Regions   []string `json:"regions,omitempty"`
	Countries []string `json:"countries,omitempty"`
	Cities    []string `json:"cities,omitempty"`
	Languages []string `json:"languages,omitempty"`

	// Technographics
	TechStack          []string `json:"tech_stack,omitempty"`
	CloudProviders     []string `json:"cloud_providers,omitempty"`
	CRMSystems         []string `json:"crm_systems,omitempty"`
	MarketingPlatforms []string `json:"marketing_platforms,omitempty"`
	SupportPlatforms   []string `json:"support_platforms,omitempty"`
	CMS                []string `json:"cms,omitempty"`
	PaymentProviders   []string `json:"payment_providers,omitempty"`
	AnalyticsPlatforms []string `json:"analytics_platforms,omitempty"`
	Integrations       []string `json:"integrations,omitempty"`
	DeveloperTools     []string `json:"developer_tools,omitempty"`
	OpenSourceUsage    []string `json:"open_source_usage,omitempty"`

	// Signals & triggers
	HiringPatterns     []string `json:"hiring_patterns,omitempty"`
	HiringKeywords     []string `json:"hiring_keywords,omitempty"`
	ExpansionSignals   []string `json:"expansion_signals,omitempty"`
	FundingSignals     []string `json:"funding_signals,omitempty"`
	LeadershipSignals  []string `json:"leadership_signals,omitempty"`
	TechnologyAdoption []string `json:"technology_adoption,omitempty"`
	BuyingTriggers     []string `json:"buying_triggers,omitempty"`
	PainPoints         []string `json:"pain_points,omitempty"`
	BehavioralSignals  []string `json:"behavioral_signals,omitempty"`
	SearchIntent       []string `json:"search_intent,omitempty"`

	// Competitive
	Competitors         []string `json:"competitors,omitempty"`
	CompetitorCustomers []string `json:"competitor_customers,omitempty"`
	AlternativeProducts []string `json:"alternative_products,omitempty"`
	MigrationPatterns   []string `json:"migration_patterns,omitempty"`

	// Compliance & maturity
	ComplianceRequirements []string `json:"compliance_requirements,omitempty"`
	DigitalMaturity        string   `json:"digital_maturity,omitempty"`
	AIAdoption             string   `json:"ai_adoption,omitempty"`
	AutomationMaturity     string   `json:"automation_maturity,omitempty"`
	WebsiteCharacteristics []string `json:"website_characteristics,omitempty"`

	// Buying committee & people
	Departments     []string `json:"departments,omitempty"`
	BuyingCommittee []string `json:"buying_committee,omitempty"`
	DecisionMakers  []string `json:"decision_makers,omitempty"`
	Influencers     []string `json:"influencers,omitempty"`
	EconomicBuyers  []string `json:"economic_buyers,omitempty"`
	TechnicalBuyers []string `json:"technical_buyers,omitempty"`
	EndUsers        []string `json:"end_users,omitempty"`
	Champions       []string `json:"champions,omitempty"`
	JobTitles       []string `json:"job_titles,omitempty"`
	JobDescriptions []string `json:"job_descriptions,omitempty"`

	// GTM context
	UseCases         []string `json:"use_cases,omitempty"`
	CustomerSegments []string `json:"customer_segments,omitempty"`
	Communities      []string `json:"communities,omitempty"`
	TechKeywords     []string `json:"tech_keywords,omitempty"`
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

type QualificationRules struct {
	Competitors           []string `json:"competitors,omitempty"`
	Partners              []string `json:"partners,omitempty"`
	ExcludedCompanies     []string `json:"excluded_companies,omitempty"`
	ExcludedIndustries    []string `json:"excluded_industries,omitempty"`
	MustHaveSignals       []string `json:"must_have_signals,omitempty"`
	MustNotHaveSignals    []string `json:"must_not_have_signals,omitempty"`
	PreferredTechnologies []string `json:"preferred_technologies,omitempty"`
	Disqualifiers         []string `json:"disqualifiers,omitempty"`
}

type PlannerStrategy struct {
	BusinessUnderstanding BusinessUnderstanding `json:"business_understanding"`
	CustomerUnderstanding CustomerUnderstanding `json:"customer_understanding"`
	// ICPProfile is the rich structured ICP. Optional and additive: the concise
	// CustomerUnderstanding above remains the field downstream engines read
	// today, while ICPProfile carries the full buying model for discovery
	// breadth and future consumers.
	ICPProfile          ICPProfile          `json:"icp_profile,omitempty"`
	DiscoveryDimensions DiscoveryDimensions `json:"discovery_dimensions"`
	DiscoveryHypotheses []Hypothesis        `json:"discovery_hypotheses"`
	CompanyQueryGroups  []QueryGroup        `json:"company_query_groups"`
	PostQueryGroups     []QueryGroup        `json:"post_query_groups"`
	SearchBudget        SearchBudget        `json:"search_budget"`
	Reasoning           string              `json:"reasoning"`
	QualificationRules  QualificationRules  `json:"qualification_rules,omitempty"`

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
	Priority              string   `json:"priority"`               // "High" | "Medium" | "Low"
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
	Category                  string  `json:"category,omitempty"`
	Reason                    string  `json:"reason,omitempty"`
	Confidence                int     `json:"confidence,omitempty"`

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
	NewCompanies       int     `json:"new_companies"`
	UpdatedCompanies   int     `json:"updated_companies"`
	UnchangedCompanies int     `json:"unchanged_companies"`
	StaleCompanies     int     `json:"stale_companies"`
	IncrementalSavings float64 `json:"incremental_savings"`
	CompaniesSkipped   int     `json:"companies_skipped"`
	GraphUpdates       int     `json:"graph_updates"`
	DiscoveryStateSize int     `json:"discovery_state_size"`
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
