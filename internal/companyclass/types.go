// Package companyclass implements the Company Classification Layer:
// user-agnostic buyer-side company descriptors stored once and matched
// deterministically against each user's ICP (see product spec 18 Jul 2026).
package companyclass

import "time"

// Closed enums — model must not invent free-form industry labels.
const (
	SellsToB2B   = "b2b"
	SellsToB2C   = "b2c"
	SellsToB2G   = "b2g"
	SellsToMixed = "mixed"

	MarketUnder1k   = "under_1k"
	Market1kTo10k   = "1k_to_10k"
	Market10kTo100k = "10k_to_100k"
	MarketOver100k  = "over_100k"

	OrgSMB        = "smb"
	OrgMidMarket  = "mid_market"
	OrgEnterprise = "enterprise"
	OrgMixed      = "mixed"

	MotionSelfServe       = "self_serve"
	MotionSalesLed        = "sales_led"
	MotionProcurement     = "procurement_tender"
	MotionChannelPartner  = "channel_partner"
	MotionUnknown         = "unknown"

	Emp1_10      = "1_10"
	Emp11_50     = "11_50"
	Emp51_200    = "51_200"
	Emp201_1000  = "201_1000"
	Emp1000Plus  = "1000_plus"
)

// AllowedSellsToIndustry is the closed vertical enum (buyer side).
var AllowedSellsToIndustry = []string{
	"software_tech", "developers", "agencies_services",
	"smb_local", "enterprise", "government",
	"healthcare", "finance_banking", "insurance",
	"education", "retail_ecommerce", "manufacturing",
	"logistics_supply", "real_estate", "construction",
	"hospitality_travel", "legal", "nonprofit",
	"media_entertainment", "energy_utilities", "agriculture",
	"automotive", "telecom", "hr_recruiting",
	"other",
}

var allowedIndustrySet = func() map[string]bool {
	m := make(map[string]bool, len(AllowedSellsToIndustry))
	for _, v := range AllowedSellsToIndustry {
		m[v] = true
	}
	return m
}()

// Product category = WHAT the company sells (seller product), closed enum.
// Used with the user's declared category for competitor/partner detection.
// Competitor is USER-RELATIVE — never store "is_competitor" globally.
const (
	CatLeadGeneration       = "lead_generation"
	CatSalesEngagement      = "sales_engagement"
	CatDataEnrichment       = "data_enrichment"
	CatCRM                  = "crm"
	CatSalesIntelligence    = "sales_intelligence"
	CatMarketingAutomation  = "marketing_automation"
	CatCustomerSupport      = "customer_support"
	CatRecruitingATS        = "recruiting_ats"
	CatAnalyticsBI          = "analytics_bi"
	CatPaymentsBilling      = "payments_billing"
	CatProjectManagement    = "project_management"
	CatSecurityCompliance   = "security_compliance"
	CatDevtools             = "devtools"
	CatVerticalSaaS         = "vertical_saas"
	CatServicesAgency       = "services_agency"
	CatOther                = "other"
)

// AllowedProductCategories is the closed product-category enum.
var AllowedProductCategories = []string{
	CatLeadGeneration, CatSalesEngagement, CatDataEnrichment, CatCRM,
	CatSalesIntelligence, CatMarketingAutomation, CatCustomerSupport,
	CatRecruitingATS, CatAnalyticsBI, CatPaymentsBilling,
	CatProjectManagement, CatSecurityCompliance, CatDevtools,
	CatVerticalSaaS, CatServicesAgency, CatOther,
}

var allowedProductCategorySet = func() map[string]bool {
	m := make(map[string]bool, len(AllowedProductCategories))
	for _, v := range AllowedProductCategories {
		m[v] = true
	}
	return m
}()

// ProductCategoryLabels are human labels for onboarding dropdowns.
var ProductCategoryLabels = map[string]string{
	CatLeadGeneration:      "Lead generation / prospecting",
	CatSalesEngagement:     "Sales engagement / dialer / sequences",
	CatDataEnrichment:      "Data enrichment / contact data",
	CatCRM:                 "CRM",
	CatSalesIntelligence:   "Sales intelligence / intent",
	CatMarketingAutomation: "Marketing automation",
	CatCustomerSupport:     "Customer support / success",
	CatRecruitingATS:       "Recruiting / ATS",
	CatAnalyticsBI:         "Analytics / BI",
	CatPaymentsBilling:     "Payments / billing",
	CatProjectManagement:   "Project management",
	CatSecurityCompliance:  "Security / compliance",
	CatDevtools:            "Developer tools",
	CatVerticalSaaS:        "Vertical SaaS (industry-specific)",
	CatServicesAgency:      "Services / agency",
	CatOther:               "Other",
}

// Relation verdicts (user-relative — never stored on company_classification).
const (
	RelationCompetitor         = "competitor"          // same category + overlapping buyers
	RelationDifferentMarket    = "different_market"    // same category, different buyers
	RelationPartner            = "partner"             // different category, same buyers
	RelationNormal             = "normal"              // different category, different buyers
	RelationUnknown            = "unknown"             // missing user or company category
)

// ModelVersion tags classifications produced by the current prompt.
const ModelVersion = "company-class-v2"

// DefaultStaleAfter is how long a classification stays "fresh" before re-run.
const DefaultStaleAfter = 180 * 24 * time.Hour // ~6 months

// IsFresh reports whether c is usable without re-classification.
func IsFresh(c Classification, now time.Time, staleAfter time.Duration) bool {
	if c.CompanyID == "" || c.Confidence <= 0 || c.ClassifiedAt.IsZero() {
		return false
	}
	if staleAfter <= 0 {
		staleAfter = DefaultStaleAfter
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return now.Sub(c.ClassifiedAt) < staleAfter
}

// Input is the thin firmographic blob fed to the classifier.
type Input struct {
	CompanyID   string
	Name        string
	Domain      string
	SourceURL   string
	Description string
	Industry    string // source platform industry label (display only for model)
	EmployeeBand string
	HQRegion    string
}

// Classification is the user-agnostic description of a company.
// Competitor status is NEVER stored here — it is computed per user.
type Classification struct {
	CompanyID             string    `json:"company_id"`
	SellsToType           string    `json:"sells_to_type"`
	SellsToIndustry       []string  `json:"sells_to_industry"`
	SellsToIndustryOther  string    `json:"sells_to_industry_other,omitempty"`
	BuyerMarketSize       string    `json:"buyer_market_size"`
	BuyerOrgSize          string    `json:"buyer_org_size"`
	SalesMotion           string    `json:"sales_motion"`
	IsSoftware            bool      `json:"is_software"`
	BuildsOwnDataTooling  bool      `json:"builds_own_data_tooling"`
	// ProductCategory = WHAT they sell (seller product), closed enum.
	ProductCategory           string  `json:"product_category,omitempty"`
	ProductCategoryConfidence float64 `json:"product_category_confidence,omitempty"`
	// Confidence is buyer-side (sells_to_*) confidence.
	Confidence   float64   `json:"confidence"`
	Reason       string    `json:"reason"`
	ModelVersion string    `json:"model_version,omitempty"`
	ClassifiedAt time.Time `json:"classified_at,omitempty"`
}

// ICPFilter is the optional per-user matching config (all dimensions optional).
// Empty slices / zero values mean "do not filter on this dimension".
type ICPFilter struct {
	TargetSellsToType       []string // e.g. b2b
	TargetIndustries        []string // sells_to_industry enum values
	MinBuyerMarketSize      string   // under_1k … over_100k; empty = no min
	ExcludeSalesMotion      []string
	ExcludeBuildsOwnTooling bool
	MinConfidence           float64 // 0 = no threshold; typical 0.5 for flags only
	// HideLowConfidence when true treats confidence < MinConfidence as hide.
	// When false (default), low confidence only Flag.
	HideLowConfidence bool
	// UserProductCategory is the user's own product (onboarding). Used only for
	// relation matrix (competitor/partner) — never stored on the company.
	UserProductCategory string
	// UserBuyerIndustries optional: user's target buyer verticals for "same buyer"
	// partner/competitor detection. When empty, same-category alone → competitor flag.
	UserBuyerIndustries []string
}

// MatchResult is the deterministic match outcome for one company vs one ICP.
type MatchResult struct {
	Surface bool
	// Flag means surface but mark for review (low confidence, tooling, competitor).
	Flag   bool
	Reason string // one sentence for UI
	Rule   string // machine rule id for unhide analytics
	// Relation is user-relative: competitor | partner | different_market | normal.
	// Never used to hide — flag only on competitor / borderline.
	Relation string `json:"relation,omitempty"`
}

// HideMinConfidence is the floor for strict ICP hides (market size, sales motion).
// Below this, Match surfaces + flags "verify" instead of auto-hiding — wrong
// classifications must not silently bury strong leads.
const HideMinConfidence = 0.7

// marketSizeRank orders market sizes for min comparisons.
func marketSizeRank(s string) int {
	switch s {
	case MarketUnder1k:
		return 1
	case Market1kTo10k:
		return 2
	case Market10kTo100k:
		return 3
	case MarketOver100k:
		return 4
	default:
		return 0
	}
}
