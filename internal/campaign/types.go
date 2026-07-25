package campaign

import "time"

// Goal represents the campaign goal ID.
type Goal string

const (
	GoalFindNewCustomers Goal = "find_new_customers"
	GoalBookDemos        Goal = "book_demos"
	GoalSellProduct      Goal = "sell_product"
	GoalFindAgencies     Goal = "find_agencies"
	GoalFindPartners     Goal = "find_partners"
	GoalOther            Goal = "other"
)

// GoalLabels maps Goal IDs to their display labels.
var GoalLabels = map[Goal]string{
	GoalFindNewCustomers: "Find new customers",
	GoalBookDemos:        "Book demos",
	GoalSellProduct:      "Sell a product",
	GoalFindAgencies:     "Find agencies",
	GoalFindPartners:     "Find partners",
	GoalOther:            "Other",
}

// CompanySize represents target business sizes.
type CompanySize string

const (
	CompanySizeStartup    CompanySize = "Startup"
	CompanySizeSMB        CompanySize = "SMB"
	CompanySizeMidMarket  CompanySize = "Mid Market"
	CompanySizeEnterprise CompanySize = "Enterprise"
)

// DefaultJobChangeMaxDays is the strategic window for job-change intent
// (aligned with VOYAGER_JOB_CHANGE_MAX_DAYS / product docs).
const DefaultJobChangeMaxDays = 150

// IndustryEntry is one ICP industry with buyer-framing metadata.
// Sector labels alone cause false positives (e.g. "Financial Services" matches
// both fintech software vendors and pure loan servicers). requires_software_buyer
// tells the company-fit gate to require a software/tech buyer signal when the
// sector matches.
type IndustryEntry struct {
	// Industry is the sector label used for Clay filters / string matching
	// (e.g. "Financial Services", "B2B SaaS").
	Industry string `json:"industry"`
	// BuyerFraming describes who in that sector is actually a fit
	// (e.g. "Financial Services companies looking to adopt SaaS/automation tools").
	BuyerFraming string `json:"buyer_framing,omitempty"`
	// RequiresSoftwareBuyer is true when the target must BUY software/tech,
	// not merely operate in the sector. Default true when omitted for pure
	// verticals; false for software-native labels (SaaS, Developer Tools).
	RequiresSoftwareBuyer *bool `json:"requires_software_buyer,omitempty"`
	// Note explains ambiguity when the flag is a judgment call.
	Note string `json:"note,omitempty"`
}

// IdealCustomer represents target customer demographics.
// For Clay / lead export, industries, concrete regions, buyer titles (on
// CampaignConfig), and company size or employee band are required.
type IdealCustomer struct {
	// Industries are flat sector labels for search filters and matching.
	Industries []string `json:"industries"`
	// IndustryEntries carry per-industry buyer framing (optional, additive).
	// When present, the company-fit gate uses requires_software_buyer.
	IndustryEntries []IndustryEntry `json:"industry_entries,omitempty"`
	Countries       []string        `json:"countries"`
	CompanySizes    []CompanySize   `json:"company_sizes"`
	// EndMarkets = who the ideal *company* sells to / serves (not job titles).
	// e.g. "enterprises training own ML models", "agencies building client websites".
	EndMarkets []string `json:"end_markets,omitempty"`
	// NeedTriggers = company conditions that make them an actual product buyer.
	// e.g. "trains or hosts own models (GPU)", "builds client websites for customers".
	// Title match alone is never enough without at least one trigger when present.
	NeedTriggers []string `json:"need_triggers,omitempty"`
	// EmployeeMin/Max are deprecated — product uses company_sizes labels only
	// (SMB / Mid Market / Enterprise). Kept for JSON compat; always zeroed on export.
	EmployeeMin int `json:"employee_min,omitempty"`
	EmployeeMax int `json:"employee_max,omitempty"`

	// ── People discovery ────────────────────────────────────────────────────
	// Everything above gates which *companies* qualify. The fields below decide
	// which *people* a LinkedIn search goes and finds, and are tuned for recall
	// because the company gates are what remove wrong-fit. Written by ICP
	// generation (see hardenBuyerDiscovery in cmd/server/strategy_job.go).

	// TargetBuyers are persona summaries: economic buyer, day-to-day owner of
	// the problem, and champion.
	TargetBuyers []string `json:"target_buyers,omitempty"`
	// BuyerTitles are real LinkedIn job titles for people whose job needs the
	// product, including seniority variants. Deliberately wider than
	// DecisionMakerRoles (the 4-8 budget holders used for company gating): a
	// narrow title list is the main reason a people search returns nobody.
	BuyerTitles []string `json:"buyer_titles,omitempty"`
	// PainPoints are pains phrased the way a prospect posts them on LinkedIn,
	// not the way we describe the product.
	PainPoints []string `json:"pain_points,omitempty"`
	// SearchKeywords are LinkedIn people-search phrases, 1-3 words each.
	SearchKeywords []string `json:"search_keywords,omitempty"`
}

// SearchFilters represents search-specific parameters.
type SearchFilters struct {
	RevenueRange  string `json:"revenue_range,omitempty"`
	FundingStage  string `json:"funding_stage,omitempty"`
	EmployeeCount string `json:"employee_count,omitempty"`
}

// BuyingSignal represents prioritize-able hiring or funding signal IDs.
type BuyingSignal string

const (
	SignalJobChange             BuyingSignal = "job_change"
	SignalRecentlyRaisedFunding BuyingSignal = "recent_funding"
	SignalHiring                BuyingSignal = "hiring"
	// SignalICPMatch is people who fit ICP without a job-change/hiring event.
	SignalICPMatch             BuyingSignal = "icp_match"
	SignalProductLaunch        BuyingSignal = "product_launch"
	SignalGrowingEngTeam       BuyingSignal = "growing_eng_team"
	SignalGrowingSalesTeam     BuyingSignal = "growing_sales_team"
	SignalHiringSDRs           BuyingSignal = "hiring_sdrs"
	SignalHiringCS             BuyingSignal = "hiring_cs"
	SignalAIAdoption           BuyingSignal = "ai_adoption"
	SignalLookingForAutomation BuyingSignal = "looking_for_automation"
	SignalActiveOnLinkedIn     BuyingSignal = "active_on_linkedin"
	SignalNewExecutiveHired    BuyingSignal = "new_executive"
	SignalRecentExpansion      BuyingSignal = "recent_expansion"
	SignalTechnologyMigration  BuyingSignal = "tech_migration"
	SignalCompetitorEngagement BuyingSignal = "competitor_engagement"
)

// BuyingSignalLabels maps BuyingSignal IDs to their display labels.
var BuyingSignalLabels = map[BuyingSignal]string{
	SignalJobChange:             "Job change (≤150 days)",
	SignalRecentlyRaisedFunding: "Recently raised funding",
	SignalHiring:                "Hiring",
	SignalProductLaunch:         "Product launch",
	SignalGrowingEngTeam:        "Growing engineering team",
	SignalGrowingSalesTeam:      "Growing sales team",
	SignalHiringSDRs:            "Hiring SDRs",
	SignalHiringCS:              "Hiring Customer Success",
	SignalAIAdoption:            "AI adoption",
	SignalLookingForAutomation:  "Looking for automation",
	SignalActiveOnLinkedIn:      "Active on LinkedIn",
	SignalNewExecutiveHired:     "New executive hired",
	SignalRecentExpansion:       "Recent expansion",
	SignalTechnologyMigration:   "Technology migration",
	SignalCompetitorEngagement:  "Competitor engagement",
}

// Exclusions contains targets that should be filtered out.
type Exclusions struct {
	Competitors       []string      `json:"competitors,omitempty"`
	ExistingCustomers []string      `json:"existing_customers,omitempty"`
	Companies         []string      `json:"companies,omitempty"`
	Industries        []string      `json:"industries,omitempty"`
	Countries         []string      `json:"countries,omitempty"`
	CompanySizes      []CompanySize `json:"company_sizes,omitempty"`
	Technologies      []string      `json:"technologies,omitempty"`
	Keywords          []string      `json:"keywords,omitempty"`
}

// CommunicationStyle defines outreach message tone IDs.
type CommunicationStyle string

const (
	StyleProfessional      CommunicationStyle = "professional"
	StyleFriendly          CommunicationStyle = "friendly"
	StyleConsultative      CommunicationStyle = "consultative"
	StylePersonalized      CommunicationStyle = "personalized"
	StyleDirect            CommunicationStyle = "direct"
	StyleAggressive        CommunicationStyle = "aggressive"
	StyleRelationshipFirst CommunicationStyle = "relationship_first"
)

// CommunicationStyleLabels maps CommunicationStyle IDs to their display labels.
var CommunicationStyleLabels = map[CommunicationStyle]string{
	StyleProfessional:      "Professional",
	StyleFriendly:          "Friendly",
	StyleConsultative:      "Consultative",
	StylePersonalized:      "Personalized",
	StyleDirect:            "Direct",
	StyleAggressive:        "Aggressive",
	StyleRelationshipFirst: "Relationship First",
}

// Metadata describes the campaign configuration provenance and version.
type Metadata struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Version   string    `json:"version"`
}

// CampaignConfig represents the complete structured output of the campaign configuration onboarding.
type CampaignConfig struct {
	CampaignID         string             `json:"campaign_id"`
	Metadata           Metadata           `json:"metadata"`
	Goal               Goal               `json:"goal"`
	IdealCustomer      IdealCustomer      `json:"ideal_customer"`
	DecisionMakerRoles []string           `json:"decision_maker_roles"`
	BuyingSignals      []BuyingSignal     `json:"buying_signals"`
	SearchFilters      SearchFilters      `json:"search_filters"`
	Exclusions         Exclusions         `json:"exclusions"`
	CommunicationStyle CommunicationStyle `json:"communication_style"`
	ReferenceCompanies []string           `json:"reference_companies,omitempty"`
	CustomInstructions string             `json:"custom_instructions,omitempty"`
	// JobChangeMaxDays is the strategic job-change window (default 150).
	// Used by Clay export and aligned with VOYAGER_JOB_CHANGE_MAX_DAYS.
	JobChangeMaxDays int `json:"job_change_max_days,omitempty"`
	// CompetitorURLs are LinkedIn company pages for competitor-engagement signals.
	CompetitorURLs []string `json:"competitor_urls,omitempty"`
}
