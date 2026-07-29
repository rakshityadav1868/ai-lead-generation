package companyclass

import "strings"

// RelationOf computes the 2×2 matrix (user-relative — never stored globally):
//
//	same_category && buyer_overlap      → competitor
//	same_category && !buyer_overlap     → different_market (Adjacent)
//	diff_category && buyer_overlap
//	  && complementary products         → partner
//	else                                → normal  (no badge)
//
// CATEGORY-STRICT competitor rule:
// A company is a competitor ONLY when product_category == user product_category
// (e.g. payments_billing == payments_billing). Never tag from shared
// "revenue/monetization" themes, person roles (CRO/Head of Revenue), or vague
// About language. Services agencies, support tools, and vertical SaaS must not
// be competitors of a billing product.
//
// Partner REQUIRES buyer overlap. Diff category alone is never Partner.
// Flag-not-hide: callers must surface competitors, never delete them.
func RelationOf(c Classification, userCategory string, userBuyerIndustries []string) string {
	userCategory = strings.ToLower(strings.TrimSpace(userCategory))
	coCat := strings.ToLower(strings.TrimSpace(c.ProductCategory))
	if userCategory == "" || userCategory == CatOther || coCat == "" || coCat == CatOther {
		return RelationUnknown
	}
	if !allowedProductCategorySet[userCategory] || !allowedProductCategorySet[coCat] {
		return RelationUnknown
	}

	// Services / agencies are never product competitors of a software product
	// category (Ekreative-style false positives).
	if coCat == CatServicesAgency && userCategory != CatServicesAgency {
		return RelationNormal
	}
	// Weak / uncertain product category → never competitor (false positives from
	// "revenue" themes on support tools, agencies, vertical SaaS).
	if c.ProductCategoryConfidence > 0 && c.ProductCategoryConfidence < 0.55 {
		if userCategory != coCat {
			// Already different — continue for partner/normal.
		} else {
			// Same label but low confidence: do not flag competitor.
			return RelationUnknown
		}
	}

	// Resolve who the *user* sells to for this matrix.
	// Prefer explicit industries, else product-category defaults (sales teams / software cos).
	// Never invent "all industries" partner matches.
	userBuyers := normalizeBuyerList(userBuyerIndustries)
	if len(userBuyers) == 0 {
		userBuyers = DefaultUserBuyersForProduct(userCategory)
	} else {
		// Intersect campaign ICP industries with who typically buys this product.
		// Stops "Financial Services" ICP from making every bank-software co a Partner.
		defaults := DefaultUserBuyersForProduct(userCategory)
		if len(defaults) > 0 {
			if inter := intersectBuyers(userBuyers, defaults); len(inter) > 0 {
				userBuyers = inter
			}
		}
	}

	// Category-strict: competitor requires exact product_category equality.
	// Shared themes (revenue, monetization, billing *roles*) are irrelevant.
	sameCategory := userCategory == coCat
	sameBuyer := buyersOverlap(c.SellsToIndustry, userBuyers)

	switch {
	case sameCategory && sameBuyer:
		return RelationCompetitor
	case sameCategory && !sameBuyer:
		return RelationDifferentMarket // Adjacent
	case !sameCategory && sameBuyer && isComplementaryProduct(userCategory, coCat):
		return RelationPartner
	default:
		// diff category + no buyer overlap, or non-complementary product → no badge
		return RelationNormal
	}
}

// DefaultUserBuyersForProduct is who typically buys this product family.
// Used for the relation matrix when the user has not set finer buyer industries.
func DefaultUserBuyersForProduct(cat string) []string {
	switch strings.ToLower(strings.TrimSpace(cat)) {
	case CatLeadGeneration, CatSalesEngagement, CatSalesIntelligence, CatDataEnrichment, CatCRM:
		// GTM tools: sold to revenue teams at software cos — not banks, not ad agencies.
		// (Ad platforms → agencies_services → Adjacent if same category.)
		return []string{"software_tech", "enterprise", "developers"}
	case CatMarketingAutomation:
		return []string{"software_tech", "enterprise", "retail_ecommerce", "agencies_services"}
	case CatRecruitingATS:
		return []string{"software_tech", "enterprise", "hr_recruiting"}
	case CatVerticalSaaS:
		return []string{"finance_banking", "healthcare", "insurance", "legal"}
	default:
		return []string{"software_tech", "enterprise"}
	}
}

// isComplementaryProduct: Partner only for real integration pairs (not every other category).
// lead_generation × sales_engagement = Partner; lead_generation × analytics_bi = Normal.
func isComplementaryProduct(userCat, coCat string) bool {
	if userCat == coCat {
		return false
	}
	complements := map[string][]string{
		CatLeadGeneration: {
			CatSalesEngagement, CatDataEnrichment, CatSalesIntelligence, CatCRM,
		},
		CatSalesEngagement: {
			CatLeadGeneration, CatDataEnrichment, CatSalesIntelligence, CatCRM,
		},
		CatDataEnrichment: {
			CatLeadGeneration, CatSalesEngagement, CatSalesIntelligence, CatCRM,
		},
		CatSalesIntelligence: {
			CatLeadGeneration, CatSalesEngagement, CatDataEnrichment, CatCRM,
		},
		CatCRM: {
			CatLeadGeneration, CatSalesEngagement, CatDataEnrichment, CatMarketingAutomation,
		},
		CatMarketingAutomation: {
			CatCRM, CatDataEnrichment, CatSalesEngagement,
		},
	}
	for _, c := range complements[userCat] {
		if c == coCat {
			return true
		}
	}
	return false
}

func normalizeBuyerList(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, x := range in {
		x = strings.ToLower(strings.TrimSpace(x))
		if x == "" || x == "other" || seen[x] {
			continue
		}
		// Map free labels if needed.
		if !allowedIndustrySet[x] {
			continue
		}
		seen[x] = true
		out = append(out, x)
	}
	return out
}

func intersectBuyers(a, b []string) []string {
	set := map[string]bool{}
	for _, x := range b {
		set[strings.ToLower(x)] = true
	}
	var out []string
	for _, x := range a {
		if set[strings.ToLower(x)] {
			out = append(out, x)
		}
	}
	return out
}

func buyersOverlap(companyBuyers, userBuyers []string) bool {
	if len(companyBuyers) == 0 || len(userBuyers) == 0 {
		return false
	}
	return overlap(companyBuyers, userBuyers)
}

// RelationLabel is a one-line UI string. Empty for normal (no badge).
func RelationLabel(rel string) string {
	switch rel {
	case RelationCompetitor:
		return "Direct competitor — same product, same buyers"
	case RelationDifferentMarket:
		return "Same category, different buyers — adjacent"
	case RelationPartner:
		return "Integration partner — complementary product, same buyers"
	default:
		return ""
	}
}

// InferProductCategoryFromAbout is a conservative fallback when the model
// omits product_category. Uses About + reason text only — never the domain.
func InferProductCategoryFromAbout(about, reason string) (cat string, conf float64) {
	blob := strings.ToLower(about + " " + reason)
	if blob == "" {
		return CatOther, 0
	}
	type rule struct {
		cat  string
		keys []string
		conf float64
	}
	// Order matters: more specific product families before broad lead_gen.
	// lead_generation is LAST among sales tools so GPU/ATS/consent never
	// collapse to Scout's default category.
	// Services / support FIRST so agencies and AI support tools never collapse
	// into payments_billing or lead_gen from shared "revenue" language.
	rules := []rule{
		{CatServicesAgency, []string{
			"digital transformation services", "consultancy", "professional services firm",
			"agency services", "software development agency", "web development agency",
			"design agency", "marketing agency", "it services", "outsourcing services",
			"custom software development", "staff augmentation", "nearshore", "offshore development",
			"we build software for", "client projects", "full-service agency",
		}, 0.85},
		{CatCustomerSupport, []string{
			"customer support", "helpdesk", "customer success platform", "ai support",
			"support automation", "ticket management", "customer service ai",
			"support agent", "conversational support", "cx platform",
		}, 0.82},
		{CatRecruitingATS, []string{"applicant tracking", " ai-native ats", "all-in-one ats", "recruiting platform", "ats for", "talent acquisition platform", "hiring teams", "ai recruiting", "recruit with", "source to hire"}, 0.85},
		{CatSecurityCompliance, []string{"consent management", "cookie consent", "gdpr", "ccpa", "privacy compliance", "kyc and compliance", "compliance platform", "security platform", "data privacy", "consent scope"}, 0.82},
		{CatDevtools, []string{"gpu cloud", "gpu cluster", "model inference", "mlops", "developer tools", "for developers", "api for developers", "devops", "fine-tune models", "train models", "inference api", "cuda", "kubernetes for ai"}, 0.82},
		{CatVerticalSaaS, []string{"road maintenance", "for banks", "credit union", "lending automation", "loan ", "kyc compliance", "for lenders", "investor relations", "for dental", "for clinics", "industry-specific saas", "vertical saas"}, 0.8},
		{CatSalesEngagement, []string{"sales engagement", "dialer", "sequenc", "cold call", "power dial", "follow-up automation", "email follow-up", "ai employees for sales", "sales coaching", "revenue activation", "sales enablement"}, 0.78},
		{CatDataEnrichment, []string{"enrichment", "contact data", "data api", "scraping", "crawl", "email finder"}, 0.75},
		{CatSalesIntelligence, []string{"sales intelligence", "intent data", "buyer signals", "buying signals platform"}, 0.75},
		{CatCRM, []string{"crm platform", "customer relationship management"}, 0.75},
		{CatMarketingAutomation, []string{"marketing automation", "email marketing platform", "ad targeting", "campaign confidence"}, 0.75},
		{CatAnalyticsBI, []string{"business intelligence", "analytics platform", "data warehouse", "data pipeline", "jira add-on"}, 0.72},
		{CatProjectManagement, []string{"project management", "workflow for teams", "jira add-ons for workflow"}, 0.72},
		// Payments/billing: product language only — NOT "revenue", "monetization", or
		// finance job titles (those caused agency/support false competitors).
		{CatPaymentsBilling, []string{
			"payments platform", "billing software", "subscription billing",
			"payment processing", "invoicing platform", "usage-based billing",
			"metered billing", "stripe alternative", "billing api", "payment gateway",
		}, 0.8},
		// Only when clearly prospecting / lead-gen product (not any B2B SaaS).
		{CatLeadGeneration, []string{"lead generation", "finds the companies", "prospecting platform", "pipeline generator", "find companies showing", "identifies buying signals", "outbound lead", "ai outbound", "clay-like", "find decision makers"}, 0.8},
	}
	for _, r := range rules {
		for _, k := range r.keys {
			if strings.Contains(blob, k) {
				return r.cat, r.conf
			}
		}
	}
	return CatOther, 0.2
}

// InferBuyerIndustriesFromAbout tightens sells_to when model is generic.
// e.g. ad targeting → agencies/media, not bare software_tech.
func InferBuyerIndustriesFromAbout(about, reason string, existing []string) []string {
	blob := strings.ToLower(about + " " + reason)
	var add []string
	switch {
	case strings.Contains(blob, "marketer") || strings.Contains(blob, "ad targeting") ||
		strings.Contains(blob, "advertis") || strings.Contains(blob, "agencies"):
		add = []string{"agencies_services", "media_entertainment"}
	case strings.Contains(blob, "bank") || strings.Contains(blob, "credit union") ||
		strings.Contains(blob, "lender") || strings.Contains(blob, "kyc"):
		add = []string{"finance_banking"}
	case strings.Contains(blob, "sales team") || strings.Contains(blob, "b2b sales") ||
		strings.Contains(blob, "revenue team") || strings.Contains(blob, "sdr"):
		add = []string{"software_tech", "enterprise"}
	case strings.Contains(blob, "data team") || strings.Contains(blob, "data engineer") ||
		strings.Contains(blob, "data pipeline"):
		add = []string{"developers", "software_tech"}
	case strings.Contains(blob, "government") || strings.Contains(blob, "defense") ||
		strings.Contains(blob, "osint"):
		add = []string{"government"}
	}
	if len(add) == 0 {
		return existing
	}
	// Prefer inferred when more specific than bare software_tech alone.
	if len(existing) == 1 && existing[0] == "software_tech" && add[0] != "software_tech" {
		return add
	}
	if len(existing) == 0 {
		return add
	}
	// Merge unique.
	seen := map[string]bool{}
	var out []string
	for _, x := range existing {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	for _, x := range add {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// NormalizeProductCategory maps free-form / aliases onto the closed enum.
func NormalizeProductCategory(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	v = strings.ReplaceAll(v, "-", "_")
	v = strings.ReplaceAll(v, " ", "_")
	if allowedProductCategorySet[v] {
		return v
	}
	switch v {
	case "lead_gen", "prospecting", "outbound", "leadgen", "pipeline":
		return CatLeadGeneration
	case "sequencer", "sequences", "dialer", "sales_engagement_platform", "engagement":
		return CatSalesEngagement
	case "enrichment", "contact_data", "data", "clearbit", "apollo_data":
		return CatDataEnrichment
	case "hubspot", "salesforce", "crm_software":
		return CatCRM
	case "intent", "sales_intel", "intelligence":
		return CatSalesIntelligence
	case "map", "marketing", "email_marketing":
		return CatMarketingAutomation
	case "support", "cs", "zendesk", "intercom":
		return CatCustomerSupport
	case "ats", "hr", "recruiting", "hiring":
		return CatRecruitingATS
	case "bi", "analytics", "dashboard":
		return CatAnalyticsBI
	case "payments", "billing", "fintech_payments":
		return CatPaymentsBilling
	case "pm", "project", "asana", "jira_pm":
		return CatProjectManagement
	case "security", "compliance", "soc2":
		return CatSecurityCompliance
	case "dev_tools", "developer_tools", "api":
		return CatDevtools
	case "vertical", "industry_saas":
		return CatVerticalSaaS
	case "agency", "services", "consultancy":
		return CatServicesAgency
	default:
		return CatOther
	}
}
