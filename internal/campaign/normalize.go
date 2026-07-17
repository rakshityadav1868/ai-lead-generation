package campaign

import (
	"strings"
)

// Normalize cleans up and standardizes the CampaignConfig values.
func (c *CampaignConfig) Normalize() {
	// Normalize goal text if it is other
	if strings.HasPrefix(string(c.Goal), "Other:") {
		c.Goal = Goal("Other: " + titleCase(strings.TrimSpace(strings.TrimPrefix(string(c.Goal), "Other:"))))
	}

	// 1. Normalize IdealCustomer
	c.IdealCustomer.Industries = normalizeSlice(c.IdealCustomer.Industries, normalizeIndustry)
	c.IdealCustomer.Countries = normalizeSlice(c.IdealCustomer.Countries, normalizeCountry)
	c.IdealCustomer.CompanySizes = deduplicateCompanySizes(c.IdealCustomer.CompanySizes)
	if c.IdealCustomer.EmployeeMin < 0 {
		c.IdealCustomer.EmployeeMin = 0
	}
	if c.IdealCustomer.EmployeeMax < 0 {
		c.IdealCustomer.EmployeeMax = 0
	}

	// 2. Normalize SearchFilters
	c.SearchFilters.RevenueRange = strings.TrimSpace(c.SearchFilters.RevenueRange)
	c.SearchFilters.FundingStage = normalizeFundingStage(c.SearchFilters.FundingStage)
	c.SearchFilters.EmployeeCount = strings.TrimSpace(c.SearchFilters.EmployeeCount)

	// 3. Normalize DecisionMakerRoles
	c.DecisionMakerRoles = normalizeSlice(c.DecisionMakerRoles, normalizeRole)

	// 4. Normalize BuyingSignals - ensure priority signals present when empty
	c.BuyingSignals = deduplicateBuyingSignals(c.BuyingSignals)
	if len(c.BuyingSignals) == 0 {
		c.BuyingSignals = []BuyingSignal{SignalJobChange, SignalHiring, SignalCompetitorEngagement}
	}

	// 5. Normalize Exclusions
	c.Exclusions.Competitors = normalizeSlice(c.Exclusions.Competitors, strings.ToLower) // Domain names are lowercase
	c.Exclusions.ExistingCustomers = normalizeSlice(c.Exclusions.ExistingCustomers, strings.ToLower)
	c.Exclusions.Companies = normalizeSlice(c.Exclusions.Companies, titleCase)
	c.Exclusions.Industries = normalizeSlice(c.Exclusions.Industries, normalizeIndustry)
	c.Exclusions.Countries = normalizeSlice(c.Exclusions.Countries, normalizeCountry)
	c.Exclusions.CompanySizes = deduplicateCompanySizes(c.Exclusions.CompanySizes)
	c.Exclusions.Technologies = normalizeSlice(c.Exclusions.Technologies, normalizeTech)
	c.Exclusions.Keywords = normalizeSlice(c.Exclusions.Keywords, strings.ToLower) // Keywords lowercase for match flexibility

	// 6. Normalize Reference Companies
	c.ReferenceCompanies = normalizeSlice(c.ReferenceCompanies, titleCase)

	// 7. Normalize CustomInstructions
	c.CustomInstructions = strings.TrimSpace(c.CustomInstructions)

	// 8. Metadata
	c.Metadata.Name = strings.TrimSpace(c.Metadata.Name)

	// 9. Job-change window default (aligned with VOYAGER_JOB_CHANGE_MAX_DAYS)
	if c.JobChangeMaxDays <= 0 {
		c.JobChangeMaxDays = DefaultJobChangeMaxDays
	}
	if c.JobChangeMaxDays > 365 {
		c.JobChangeMaxDays = 365
	}

	// 10. Competitor URLs
	c.CompetitorURLs = normalizeSlice(c.CompetitorURLs, strings.TrimSpace)
}

func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		if len(w) > 0 {
			words[i] = strings.ToUpper(w[0:1]) + strings.ToLower(w[1:])
		}
	}
	return strings.Join(words, " ")
}

func normalizeIndustry(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	switch lower {
	case "saas":
		return "SaaS"
	case "fintech":
		return "FinTech"
	case "healthtech":
		return "HealthTech"
	case "edtech":
		return "EdTech"
	case "ecommerce", "e-commerce":
		return "Ecommerce"
	case "adtech":
		return "AdTech"
	case "proptech":
		return "PropTech"
	case "martech":
		return "MarTech"
	case "hrtech":
		return "HRTech"
	default:
		return titleCase(lower)
	}
}

func normalizeCountry(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	switch lower {
	case "us", "usa", "united states", "united states of america":
		return "United States"
	case "uk", "united kingdom", "gb", "great britain":
		return "United Kingdom"
	case "ca":
		return "Canada"
	case "au":
		return "Australia"
	case "de":
		return "Germany"
	case "fr":
		return "France"
	case "in":
		return "India"
	case "jp":
		return "Japan"
	default:
		return titleCase(lower)
	}
}

func normalizeRole(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	switch lower {
	case "ceo":
		return "CEO"
	case "cto":
		return "CTO"
	case "coo":
		return "COO"
	case "cfo":
		return "CFO"
	case "cmo":
		return "CMO"
	case "cro":
		return "CRO"
	case "cpo":
		return "CPO"
	case "vp":
		return "VP"
	case "vp engineering":
		return "VP Engineering"
	case "vp product":
		return "VP Product"
	case "engineering manager":
		return "Engineering Manager"
	case "product manager":
		return "Product Manager"
	case "head of marketing":
		return "Head of Marketing"
	case "head of sales":
		return "Head of Sales"
	case "hr":
		return "HR"
	case "sdr":
		return "SDR"
	case "cs":
		return "CS"
	default:
		return titleCase(lower)
	}
}

func normalizeTech(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	switch lower {
	case "php":
		return "PHP"
	case "js", "javascript":
		return "JavaScript"
	case "node", "nodejs", "node.js":
		return "Node.js"
	case "ts", "typescript":
		return "TypeScript"
	case "py", "python":
		return "Python"
	case "go", "golang":
		return "Go"
	case "aws":
		return "AWS"
	case "gcp":
		return "GCP"
	case "db":
		return "DB"
	case "sql":
		return "SQL"
	case "nosql":
		return "NoSQL"
	case "html":
		return "HTML"
	case "css":
		return "CSS"
	default:
		return titleCase(lower)
	}
}

func normalizeFundingStage(s string) string {
	lower := strings.ToLower(strings.TrimSpace(s))
	switch lower {
	case "seed":
		return "Seed"
	case "series a":
		return "Series A"
	case "series b":
		return "Series B"
	case "series c":
		return "Series C"
	case "series d":
		return "Series D"
	case "pre-seed", "pre seed":
		return "Pre-Seed"
	case "ipo":
		return "IPO"
	case "bootstrapped":
		return "Bootstrapped"
	default:
		return titleCase(lower)
	}
}

// normalizeSlice trims space, ignores empty entries, deduplicates case-insensitively, and runs custom normalizer.
func normalizeSlice(in []string, norm func(string) string) []string {
	if len(in) == 0 {
		return nil
	}
	var out []string
	seen := make(map[string]bool)
	for _, s := range in {
		cleaned := norm(s)
		if cleaned == "" {
			continue
		}
		key := strings.ToLower(cleaned)
		if !seen[key] {
			seen[key] = true
			out = append(out, cleaned)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func deduplicateCompanySizes(in []CompanySize) []CompanySize {
	if len(in) == 0 {
		return nil
	}
	var out []CompanySize
	seen := make(map[CompanySize]bool)
	for _, sz := range in {
		if sz == "" {
			continue
		}
		if !seen[sz] {
			seen[sz] = true
			out = append(out, sz)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func deduplicateBuyingSignals(in []BuyingSignal) []BuyingSignal {
	if len(in) == 0 {
		return nil
	}
	var out []BuyingSignal
	seen := make(map[BuyingSignal]bool)
	for _, sig := range in {
		if sig == "" {
			continue
		}
		if !seen[sig] {
			seen[sig] = true
			out = append(out, sig)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
