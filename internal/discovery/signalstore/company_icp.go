package signalstore

import (
	"strings"
)

// DefaultB2BICPIndustries is the company-side ICP for B2B SaaS / sales-tech /
// developer tools products. Person title alone is not enough - company must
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
		// HSE / industrial safety content (not software buyers)
		"workplace safety", "health and safety", "safety culture", "safety first",
		"safety toolbox", " riskassesment", "hse ", " ehs ",
		// Consumer electronics / telco / paints / hotels (not B2B SaaS buyers)
		" oppo", "oppo ", "jsw paint", "paints", "marriott", "courtyard by",
		"hotel ", "palace", "airtel", "tata capital", "jsw ",
		"theka", "aakash", "beyond snack",
	}
}

// fakeEmployerTokens - LinkedIn often puts these in company/occupation when
// there is no real employer. Never promote these as warm leads.
func fakeEmployerTokens() []string {
	return []string{
		"self-employed", "self employed", "selfemployed",
		"freelance", "freelancer", "independent consultant", "independent",
		"open to work", "looking for opportunities", "seeking opportunities",
		"not employed", "unemployed", "between jobs", "career break",
		"student", "retired", "homemaker",
		"n/a", "na", "none", "null", "undefined",
		"warm lead", "prospect", "personal brand", "myself", "self",
		"owner operator", // often sole prop without a real ICP company
	}
}

// ResolveEmployer returns a real employer name from company field or title
// patterns ("at Acme", "@ Acme", " | Acme"). Empty if only self-employed noise.
func ResolveEmployer(personTitle, companyName string) string {
	co := strings.TrimSpace(companyName)
	if co != "" && !IsFakeEmployer(co) {
		return co
	}
	// Parse common LinkedIn title shapes for employer.
	title := strings.TrimSpace(personTitle)
	low := strings.ToLower(title)
	// "VP Sales at Acme Corp"
	if i := strings.LastIndex(low, " at "); i >= 0 {
		cand := strings.TrimSpace(title[i+4:])
		// strip trailing pipes / locations
		if j := strings.IndexAny(cand, "|·•"); j >= 0 {
			cand = strings.TrimSpace(cand[:j])
		}
		if cand != "" && !IsFakeEmployer(cand) && !looksLikeLocationOnly(cand) {
			return cand
		}
	}
	// "VP Sales @ Acme"
	if i := strings.LastIndex(low, " @ "); i >= 0 {
		cand := strings.TrimSpace(title[i+3:])
		if j := strings.IndexAny(cand, "|·•"); j >= 0 {
			cand = strings.TrimSpace(cand[:j])
		}
		if cand != "" && !IsFakeEmployer(cand) && !looksLikeLocationOnly(cand) {
			return cand
		}
	}
	// "VP Sales | Acme Software"
	if i := strings.Index(title, "|"); i >= 0 {
		right := strings.TrimSpace(title[i+1:])
		// often "B2B SaaS" not a company - skip if looks like industry tag only
		if right != "" && !IsFakeEmployer(right) && !looksLikeIndustryTagOnly(right) && !looksLikeLocationOnly(right) {
			// Prefer right side if it has 2+ words or a known brand shape
			if len(strings.Fields(right)) >= 1 && len(right) >= 3 {
				return right
			}
		}
	}
	if co != "" && !IsFakeEmployer(co) {
		return co
	}
	return ""
}

// IsFakeEmployer is true for self-employed / empty / placeholder employers.
// Uses whole-token / phrase match - never bare "na"/"self" substring (false-positive on "Avighna").
func IsFakeEmployer(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	if low == "" {
		return true
	}
	// Exact placeholders only.
	switch low {
	case "n/a", "na", "none", "null", "undefined", "self", "myself", "personal":
		return true
	}
	// Multi-word / distinctive phrases (safe as substring).
	phrases := []string{
		"self-employed", "self employed", "selfemployed",
		"freelance", "freelancer",
		"independent consultant",
		"open to work", "looking for opportunities", "seeking opportunities",
		"not employed", "unemployed", "between jobs", "career break",
		"warm lead", "personal brand", "owner operator",
	}
	for _, f := range phrases {
		if strings.Contains(low, f) {
			return true
		}
	}
	// Single-token exact (not substring of company names).
	for _, tok := range strings.Fields(strings.ReplaceAll(low, "-", " ")) {
		switch tok {
		case "freelance", "freelancer", "student", "retired", "homemaker",
			"unemployed", "independent", "prospect":
			return true
		}
	}
	return false
}

func looksLikeLocationOnly(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	// "Jaipur, Rajasthan, India" style
	if strings.Contains(low, "india") || strings.Contains(low, "remote") {
		return true
	}
	locs := []string{"jaipur", "mumbai", "delhi", "bangalore", "bengaluru", "hyderabad",
		"chennai", "pune", "gurgaon", "gurugram", "noida", "london", "new york", "california"}
	for _, l := range locs {
		if strings.Contains(low, l) {
			return true
		}
	}
	return false
}

func looksLikeIndustryTagOnly(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	tags := []string{"b2b saas", "saas", "b2b", "fintech", "ai", "gtm", "sales",
		"growth", "marketing", "technology", "software"}
	for _, t := range tags {
		if low == t {
			return true
		}
	}
	return false
}

// HasRealEmployer requires a non-fake company (field or parsed from title).
func HasRealEmployer(personTitle, companyName string) (ok bool, reason string) {
	emp := ResolveEmployer(personTitle, companyName)
	if emp == "" {
		return false, "no real company - self-employed/missing employer not allowed"
	}
	if IsFakeEmployer(emp) {
		return false, "no real company (" + emp + ")"
	}
	// Reject pure location masquerading as company.
	if looksLikeLocationOnly(emp) {
		return false, "employer looks like a location, not a company"
	}
	return true, emp
}

// positiveB2BCompanyMarkers - if present, treat as ICP-friendly even when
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
//  0. Real employer required (reject self-employed / empty company).
//  1. Hard-block known non-ICP verticals (real estate, bank, hospital, …).
//  2. If allowlist (industries) is set (or defaults), require either:
//     - a positive allowlist / B2B marker hit, OR
//     - no clear industry signal at all (unknown company → don't invent reject).
//  3. If blob has clear industry words that only match blocklist → reject (1).
func CompanyICPFit(personTitle, companyName, companyDomain string, industries []string) (ok bool, reason string) {
	// 0) Must work at a real company - never self-employed / blank employer.
	if okEmp, why := HasRealEmployer(personTitle, companyName); !okEmp {
		return false, why
	}
	employer := ResolveEmployer(personTitle, companyName)

	blob := strings.ToLower(strings.Join([]string{
		strings.TrimSpace(personTitle),
		employer,
		strings.TrimSpace(companyName),
		strings.TrimSpace(companyDomain),
	}, " "))
	blob = " " + blob + " "

	// Self-employed noise in title/company (phrase match, not whole-blob fake check).
	if strings.Contains(blob, "self-employed") || strings.Contains(blob, "self employed") ||
		strings.Contains(blob, "freelancer") || strings.Contains(blob, "freelance ") {
		return false, "no real company - self-employed/freelance not allowed"
	}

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

	// Positive hit on campaign industries or generic B2B SaaS markers.
	// Short tokens (ai, api, ml, …) require word boundaries so "ai" does not
	// match inside "container" / "retail" / "payment".
	for _, ind := range allowToks {
		if ind != "" && tokenInBlob(blob, ind) {
			return true, "company matches ICP industry"
		}
	}
	for _, m := range positiveB2BCompanyMarkers() {
		if tokenInBlob(blob, m) {
			return true, "company looks B2B/tech ICP"
		}
	}

	// Unknown short brand ("Acme", "ScaleCo") - cannot judge industry from name alone;
	// title gate already ran. Multi-word descriptive employer context without any
	// B2B/tech signal → reject (e.g. long consumer/agency bios).
	if !hasJudgableEmployerContext(blob) {
		return true, "company industry unknown - title gate only"
	}

	return false, "company does not match ICP industries (no SaaS/tech/B2B signal)"
}

// tokenInBlob matches needle in blob. Tokens longer than 3 chars keep
// substring match (e.g. "software" in "software development"). Short tokens
// require a word boundary on both sides to avoid "ai" ⊂ "container".
func tokenInBlob(blob, needle string) bool {
	needle = strings.ToLower(strings.TrimSpace(needle))
	if needle == "" {
		return false
	}
	// Multi-word phrases and longer tokens: plain contains is fine.
	if len(needle) > 3 || strings.Contains(needle, " ") {
		return strings.Contains(blob, needle)
	}
	// Short token: scan as whole word.
	for _, w := range strings.FieldsFunc(blob, func(r rune) bool {
		return r == ' ' || r == '/' || r == '|' || r == ',' || r == '-' || r == '_' || r == '.' || r == '(' || r == ')'
	}) {
		if w == needle {
			return true
		}
	}
	return false
}

func stripRoleNoise(blob string) string {
	b := strings.ToLower(blob)
	for _, w := range []string{
		"vp", "vice", "president", "sales", "head", "director", "chief", "officer",
		"manager", "revenue", "growth", "cro", "gtm", "of", "at", "the", "and",
		"assistant", "associate", "senior", "junior", "global", "enterprise",
		"|", "@", "-", "-", "-",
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
