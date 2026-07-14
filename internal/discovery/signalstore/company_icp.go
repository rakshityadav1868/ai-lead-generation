package signalstore

import (
	"strings"
)

// DefaultB2BICPIndustries is the company-side ICP for B2B SaaS / sales-tech /
// developer tools products. Person title alone is not enough — company must
// look like a buyer in these spaces (or not look like a hard-blocked vertical).
func DefaultB2BICPIndustries() []string {
	return []string{
		"saas", "software", "b2b", "technology", "tech", "ai", "artificial intelligence",
		"machine learning", "mlops", "developer tools", "devtool", "devtools",
		"enterprise software", "cloud", "cybersecurity", "security software",
		"fintech", "martech", "salestech", "sales tech", "hrtech", "edtech",
		"healthtech", "biotech", "data infrastructure", "analytics", "platform",
		"api", "automation", "crm", "erp", "it services", "information technology",
		"computer software", "internet", "marketplace", "marketplace software",
		"startup", "venture", "product-led", "product led",
	}
}

// nonICPB2BIndustryMarkers are clear employer verticals that are NOT B2B SaaS
// buyers for a sales-intel / outbound / developer-tools product.
// Matched against title + company + domain (LinkedIn often puts employer in title).
func nonICPB2BIndustryMarkers() []string {
	return []string{
		// Real estate / construction
		"real estate", "real-estate", "realty", "realtor", "property developer",
		"realestate", "housing", "residential", "commercial real estate",
		"construction", "builder", "builders", "infra developer", "infra development",
		// Banks / traditional finance (not fintech product cos)
		" bank", "bank ", "banking", "private bank", "cooperative bank",
		"nbfc", "insurance company", "life insurance", "general insurance",
		// Consumer / retail / hospitality
		"fmcg", "supermarket", "hypermarket", "fashion retail", "apparel brand",
		"jewelry", "jewellery", "hotel ", "hotels", "hospitality", "restaurant",
		"cafe ", "resort", "airline", "aviation",
		// Healthcare providers (not healthtech software)
		"hospital", "clinic", "nursing home", "diagnostic centre", "diagnostic center",
		// Education offline / schools
		"school", "college", "university", "coaching institute",
		// Heavy industry / logistics pure
		"mining", "oil & gas", "oil and gas", "cement ", "steel plant",
		"textile mill", "garment factory",
		// Government
		"government of", "ministry of", "municipal corporation",
		// Pure D2C consumer brands (not B2B SaaS)
		"d2c brand", "d2c ", "direct to consumer",
		// Sports / entertainment pure
		"professional badminton", "film production", "movie production",
	}
}

// positiveB2BCompanyMarkers — if present, treat as ICP-friendly even when
// industry list is sparse (e.g. "VP Sales | B2B SaaS").
func positiveB2BCompanyMarkers() []string {
	return []string{
		"saas", "b2b", "software", "cloud", "ai ", " ai", "fintech", "martech",
		"startup", "series a", "series b", "yc ", "y combinator", "product-led",
		"arr", "mrr", "gtm", "developer", "platform", "api ", "devops", "mlops",
		"cybersecurity", "data infrastructure", "tech consulting", "it services",
		"enterprise software", "digital transformation",
	}
}

// CompanyICPFit decides if employer looks inside the campaign ICP industries.
// blob = person title + company name + domain (title often carries employer).
//
// Rules:
//  1. Hard-block known non-ICP verticals (real estate, bank, hospital, …).
//  2. If allowlist (industries) is set (or defaults), require either:
//     - a positive allowlist / B2B marker hit, OR
//     - no clear industry signal at all (unknown company → don't invent reject).
//  3. If blob has clear industry words that only match blocklist → reject (1).
func CompanyICPFit(personTitle, companyName, companyDomain string, industries []string) (ok bool, reason string) {
	blob := strings.ToLower(strings.Join([]string{
		strings.TrimSpace(personTitle),
		strings.TrimSpace(companyName),
		strings.TrimSpace(companyDomain),
	}, " "))
	blob = " " + blob + " "

	// 1) Hard non-ICP verticals
	for _, m := range nonICPB2BIndustryMarkers() {
		if m == "" {
			continue
		}
		if strings.Contains(blob, strings.ToLower(m)) {
			return false, "company outside ICP industries (" + strings.TrimSpace(m) + ")"
		}
	}

	allow := industries
	if len(allow) == 0 {
		allow = DefaultB2BICPIndustries()
	}

	// Normalize allow tokens
	var allowToks []string
	for _, ind := range allow {
		ind = strings.ToLower(strings.TrimSpace(ind))
		if ind == "" {
			continue
		}
		allowToks = append(allowToks, ind)
		// expand short campaign labels
		switch ind {
		case "ai infrastructure", "ai infra":
			allowToks = append(allowToks, "ai", "infrastructure", "mlops", "machine learning")
		case "developer tools", "dev tools":
			allowToks = append(allowToks, "developer", "devtools", "devtool", "software")
		case "enterprise software":
			allowToks = append(allowToks, "enterprise", "software", "saas")
		case "saas":
			allowToks = append(allowToks, "software", "b2b")
		}
	}

	// Positive hit on campaign industries or generic B2B SaaS markers
	for _, ind := range allowToks {
		if ind != "" && strings.Contains(blob, ind) {
			return true, "company matches ICP industry"
		}
	}
	for _, m := range positiveB2BCompanyMarkers() {
		if strings.Contains(blob, m) {
			return true, "company looks B2B/tech ICP"
		}
	}

	// Unknown short brand ("Acme", "ScaleCo") — cannot judge industry from name alone;
	// title gate already ran. Multi-word descriptive employer context without any
	// B2B/tech signal → reject (e.g. long consumer/agency bios).
	if !hasJudgableEmployerContext(blob) {
		return true, "company industry unknown — title gate only"
	}

	return false, "company does not match ICP industries (no SaaS/tech/B2B signal)"
}

func stripRoleNoise(blob string) string {
	b := strings.ToLower(blob)
	for _, w := range []string{
		"vp", "vice", "president", "sales", "head", "director", "chief", "officer",
		"manager", "revenue", "growth", "cro", "gtm", "of", "at", "the", "and",
		"assistant", "associate", "senior", "junior", "global", "enterprise",
		"|", "@", "-", "–", "—",
	} {
		b = strings.ReplaceAll(b, w, " ")
	}
	return strings.Join(strings.Fields(b), " ")
}

// hasJudgableEmployerContext is true when title/company text is rich enough that
// missing ICP industry markers is a real negative signal (not just "VP @ Acme").
func hasJudgableEmployerContext(blob string) bool {
	leftover := stripRoleNoise(blob)
	// Dedupe tokens (title + company often repeat the same brand).
	seen := map[string]struct{}{}
	var words []string
	for _, w := range strings.Fields(leftover) {
		if len(w) < 2 {
			continue
		}
		if _, ok := seen[w]; ok {
			continue
		}
		seen[w] = struct{}{}
		words = append(words, w)
	}
	unique := strings.Join(words, " ")
	// Single short brand ("scaleco", "acme") → cannot judge industry.
	if len(words) <= 1 {
		return false
	}
	// Two+ distinct tokens with enough text (descriptive employer / multi-word name).
	if len(words) >= 2 && len(unique) >= 14 {
		return true
	}
	if len(words) >= 3 && len(unique) >= 12 {
		return true
	}
	return false
}
