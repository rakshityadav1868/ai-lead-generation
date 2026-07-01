package deduplicator

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providers"
)

// DeduplicatedCompany represents a company entity merged across multiple providers.
type DeduplicatedCompany struct {
	Name         string   `json:"name"`
	Website      string   `json:"website"`
	Description  string   `json:"description"`
	Industry     string   `json:"industry"`
	Employees    string   `json:"employees"`
	Funding      string   `json:"funding"`
	Location     string   `json:"location"`
	Confidence   float64  `json:"confidence"`  // Maximum provider confidence
	Providers    []string `json:"providers"`    // List of providers who found it
	ProviderURLs []string `json:"provider_urls"` // List of all provider URLs
	Aliases      []string `json:"aliases"`

	// Enrichment fields (deterministic, extracted from snippets)
	Products     []string `json:"products"`
	Technologies []string `json:"technologies"`
	HiringPages  []string `json:"hiring_pages"`
	GitHub       string   `json:"github"`
	LinkedIn     string   `json:"linkedin"`
	Blog         string   `json:"blog"`
	LatestNews   string   `json:"latest_news"`
	Pricing      string   `json:"pricing"`
	Customers    []string `json:"customers"`
	UseCases     []string `json:"use_cases"`
	Integrations []string `json:"integrations"`
	EvidenceURLs []string `json:"evidence_urls"`
	Snippets     []string `json:"snippets"` // Raw snippets from all provider results

	// Phase 1.6 Entity-centric fields
	Evidences          []providers.EvidenceInfo   `json:"evidences,omitempty"`
	ResolvedDomains    []providers.ResolvedDomain `json:"resolved_domains,omitempty"`
	EntityConfidence   int                        `json:"entity_confidence,omitempty"`
	DiscoveryRelevance int                        `json:"discovery_relevance,omitempty"`
	DiscoveredFrom     []string                   `json:"discovered_from,omitempty"`
	DiscoveryStage     string                     `json:"discovery_stage,omitempty"`
	DiscoveryStatus    string                     `json:"discovery_status,omitempty"`
	RejectionStage     string                     `json:"rejection_stage,omitempty"`
	RejectionReasons   []string                   `json:"rejection_reasons,omitempty"`
	DiscoverySources    []string                   `json:"discovery_sources,omitempty"`
	DiscoveryConfidence int                        `json:"discovery_confidence,omitempty"`
	Signals             []providers.SignalInfo     `json:"signals,omitempty"`
	PublisherCompany     string                     `json:"publisher_company,omitempty"`
	MentionedCompanies   []string                   `json:"mentioned_companies,omitempty"`
	ResolutionConfidence int                        `json:"resolution_confidence,omitempty"`
	CompanyType          string                     `json:"company_type,omitempty"`
	ExplainReason        string                     `json:"explain_reason,omitempty"`
}

// Deduplicate merges duplicate raw CandidateCompany entries by domain or normalized name.
func Deduplicate(raw []providers.CandidateCompany) []DeduplicatedCompany {
	var merged []DeduplicatedCompany

	// Index by domain
	domainMap := make(map[string]int)
	// Index by normalized name
	nameMap := make(map[string]int)

	for _, c := range raw {
		if c.Name == "" {
			continue
		}

		domain := cleanDomain(c.Website)
		normName := normalizeName(c.Name)

		foundIndex := -1
		if domain != "" {
			if idx, ok := domainMap[domain]; ok {
				foundIndex = idx
			}
		}
		if foundIndex == -1 && normName != "" {
			if idx, ok := nameMap[normName]; ok {
				foundIndex = idx
			}
		}

		if foundIndex != -1 {
			// Merge into existing
			existing := &merged[foundIndex]
			merge(existing, c)

			// Update indices just in case website domain or name aliases were added
			if domain != "" {
				domainMap[domain] = foundIndex
			}
			newDomain := cleanDomain(existing.Website)
			if newDomain != "" {
				domainMap[newDomain] = foundIndex
			}
			nameMap[normName] = foundIndex
			nameMap[normalizeName(existing.Name)] = foundIndex
		} else {
			// Create new deduplicated entry
			enrichment := extractEnrichment(c)
			newComp := DeduplicatedCompany{
				Name:         c.Name,
				Website:      c.Website,
				Description:  c.Description,
				Industry:     c.Industry,
				Employees:    c.Employees,
				Funding:      c.Funding,
				Location:     c.Location,
				Confidence:   c.Confidence,
				Providers:    []string{c.Provider},
				ProviderURLs: []string{c.ProviderURL},
				Aliases:      c.Aliases,
				Products:     enrichment.Products,
				Technologies: enrichment.Technologies,
				HiringPages:  enrichment.HiringPages,
				GitHub:       enrichment.GitHub,
				LinkedIn:     enrichment.LinkedIn,
				Blog:         enrichment.Blog,
				Pricing:      enrichment.Pricing,
				Customers:    enrichment.Customers,
				UseCases:     enrichment.UseCases,
				Integrations: enrichment.Integrations,
				EvidenceURLs: enrichment.EvidenceURLs,
				Snippets:     enrichment.Snippets,

				Evidences:          c.Evidences,
				ResolvedDomains:    c.ResolvedDomains,
				EntityConfidence:   c.EntityConfidence,
				DiscoveryRelevance: c.DiscoveryRelevance,
				DiscoveredFrom:     c.DiscoveredFrom,
				DiscoveryStage:     c.DiscoveryStage,
				DiscoveryStatus:    c.DiscoveryStatus,
				RejectionStage:     c.RejectionStage,
				RejectionReasons:   c.RejectionReasons,
				DiscoverySources:   c.DiscoverySources,
				DiscoveryConfidence: c.DiscoveryConfidence,
				Signals:             c.Signals,
				PublisherCompany:     c.PublisherCompany,
				MentionedCompanies:   c.MentionedCompanies,
				ResolutionConfidence: c.ResolutionConfidence,
				CompanyType:          c.CompanyType,
				ExplainReason:        c.ExplainReason,
			}
			merged = append(merged, newComp)
			newIdx := len(merged) - 1

			if domain != "" {
				domainMap[domain] = newIdx
			}
			if normName != "" {
				nameMap[normName] = newIdx
			}
		}
	}

	return merged
}

func merge(existing *DeduplicatedCompany, incoming providers.CandidateCompany) {
	// Add name to aliases if different
	if incoming.Name != "" && incoming.Name != existing.Name {
		addAlias(existing, incoming.Name)
	}
	for _, alias := range incoming.Aliases {
		addAlias(existing, alias)
	}

	// Prefer incoming fields if existing is empty or if incoming provider has higher confidence
	if existing.Website == "" || (incoming.Website != "" && incoming.Confidence > existing.Confidence) {
		existing.Website = incoming.Website
	}
	if existing.Description == "" || (incoming.Description != "" && incoming.Confidence > existing.Confidence) {
		existing.Description = incoming.Description
	}
	if existing.Industry == "" || existing.Industry == "Technology" || (incoming.Industry != "" && incoming.Confidence > existing.Confidence && incoming.Industry != "Technology") {
		existing.Industry = incoming.Industry
	}
	if existing.Employees == "" || existing.Employees == "11-50" || (incoming.Employees != "" && incoming.Confidence > existing.Confidence) {
		existing.Employees = incoming.Employees
	}
	if existing.Funding == "" || existing.Funding == "Seed" || (incoming.Funding != "" && incoming.Confidence > existing.Confidence) {
		existing.Funding = incoming.Funding
	}
	if existing.Location == "" || existing.Location == "United States" || (incoming.Location != "" && incoming.Confidence > existing.Confidence) {
		existing.Location = incoming.Location
	}

	if incoming.Confidence > existing.Confidence {
		existing.Confidence = incoming.Confidence
	}

	// Merge enrichment
	enrichment := extractEnrichment(incoming)
	addUniqueStrings(&existing.Products, enrichment.Products)
	addUniqueStrings(&existing.Technologies, enrichment.Technologies)
	addUniqueStrings(&existing.HiringPages, enrichment.HiringPages)
	if existing.GitHub == "" && enrichment.GitHub != "" {
		existing.GitHub = enrichment.GitHub
	}
	if existing.LinkedIn == "" && enrichment.LinkedIn != "" {
		existing.LinkedIn = enrichment.LinkedIn
	}
	if existing.Blog == "" && enrichment.Blog != "" {
		existing.Blog = enrichment.Blog
	}
	if existing.Pricing == "" && enrichment.Pricing != "" {
		existing.Pricing = enrichment.Pricing
	}
	addUniqueStrings(&existing.Customers, enrichment.Customers)
	addUniqueStrings(&existing.UseCases, enrichment.UseCases)
	addUniqueStrings(&existing.Integrations, enrichment.Integrations)
	addUniqueStrings(&existing.EvidenceURLs, enrichment.EvidenceURLs)
	addUniqueStrings(&existing.Snippets, enrichment.Snippets)

	// Add unique provider
	foundProvider := false
	for _, p := range existing.Providers {
		if p == incoming.Provider {
			foundProvider = true
			break
		}
	}
	if !foundProvider {
		existing.Providers = append(existing.Providers, incoming.Provider)
	}

	// Add unique provider URL
	foundURL := false
	for _, u := range existing.ProviderURLs {
		if u == incoming.ProviderURL {
			foundURL = true
			break
		}
	}
	if !foundURL && incoming.ProviderURL != "" {
		existing.ProviderURLs = append(existing.ProviderURLs, incoming.ProviderURL)
	}

	// Merge candidate domains
	for _, rd := range incoming.ResolvedDomains {
		found := false
		for i, exd := range existing.ResolvedDomains {
			if exd.Domain == rd.Domain {
				found = true
				if rd.Confidence > exd.Confidence {
					existing.ResolvedDomains[i].Confidence = rd.Confidence
				}
				break
			}
		}
		if !found {
			existing.ResolvedDomains = append(existing.ResolvedDomains, rd)
		}
	}

	// Merge evidences
	for _, ev := range incoming.Evidences {
		found := false
		for _, exev := range existing.Evidences {
			if exev.URL == ev.URL {
				found = true
				break
			}
		}
		if !found {
			existing.Evidences = append(existing.Evidences, ev)
		}
	}

	// Merge discovered from
	for _, df := range incoming.DiscoveredFrom {
		found := false
		for _, exdf := range existing.DiscoveredFrom {
			if exdf == df {
				found = true
				break
			}
		}
		if !found {
			existing.DiscoveredFrom = append(existing.DiscoveredFrom, df)
		}
	}

	// Update score confidences / stages
	if incoming.EntityConfidence > existing.EntityConfidence {
		existing.EntityConfidence = incoming.EntityConfidence
	}
	if incoming.DiscoveryRelevance > existing.DiscoveryRelevance {
		existing.DiscoveryRelevance = incoming.DiscoveryRelevance
	}
	if incoming.DiscoveryConfidence > existing.DiscoveryConfidence {
		existing.DiscoveryConfidence = incoming.DiscoveryConfidence
	}

	// Merge discovery sources
	for _, ds := range incoming.DiscoverySources {
		found := false
		for _, exds := range existing.DiscoverySources {
			if exds == ds {
				found = true
				break
			}
		}
		if !found {
			existing.DiscoverySources = append(existing.DiscoverySources, ds)
		}
	}

	// Merge signals
	for _, s := range incoming.Signals {
		found := false
		for _, exs := range existing.Signals {
			if exs.Type == s.Type && exs.Description == s.Description && exs.Date == s.Date {
				found = true
				break
			}
		}
		if !found {
			existing.Signals = append(existing.Signals, s)
		}
	}

	// Keep status: REJECTED is sticky if it is rejected
	if incoming.DiscoveryStatus == "REJECTED" {
		existing.DiscoveryStatus = "REJECTED"
		existing.RejectionStage = incoming.RejectionStage
		existing.RejectionReasons = appendUniqueStrings(existing.RejectionReasons, incoming.RejectionReasons)
	} else if existing.DiscoveryStatus != "REJECTED" && incoming.DiscoveryStatus != "" {
		existing.DiscoveryStatus = incoming.DiscoveryStatus
	}
	if incoming.DiscoveryStage != "" {
		existing.DiscoveryStage = incoming.DiscoveryStage
	}

	if incoming.PublisherCompany != "" {
		existing.PublisherCompany = incoming.PublisherCompany
	}
	for _, mc := range incoming.MentionedCompanies {
		found := false
		for _, exmc := range existing.MentionedCompanies {
			if exmc == mc {
				found = true
				break
			}
		}
		if !found {
			existing.MentionedCompanies = append(existing.MentionedCompanies, mc)
		}
	}
	if incoming.ResolutionConfidence > existing.ResolutionConfidence {
		existing.ResolutionConfidence = incoming.ResolutionConfidence
	}
	if incoming.CompanyType != "" {
		existing.CompanyType = incoming.CompanyType
	}
	if incoming.ExplainReason != "" {
		existing.ExplainReason = incoming.ExplainReason
	}
}

func appendUniqueStrings(slice []string, items []string) []string {
	for _, item := range items {
		found := false
		for _, x := range slice {
			if x == item {
				found = true
				break
			}
		}
		if !found {
			slice = append(slice, item)
		}
	}
	return slice
}

func addAlias(c *DeduplicatedCompany, alias string) {
	for _, a := range c.Aliases {
		if a == alias {
			return
		}
	}
	c.Aliases = append(c.Aliases, alias)
}

func cleanDomain(webURL string) string {
	if webURL == "" {
		return ""
	}
	s := strings.ToLower(webURL)
	if idx := strings.Index(s, "://"); idx >= 0 {
		s = s[idx+3:]
	}
	if idx := strings.Index(s, "/"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimPrefix(s, "www.")
	return s
}

func normalizeName(name string) string {
	name = strings.ToLower(name)
	var sb strings.Builder
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// extractEnrichment deterministically parses enrichment signals from a CandidateCompany.
func extractEnrichment(c providers.CandidateCompany) DeduplicatedCompany {
	var e DeduplicatedCompany
	lower := strings.ToLower(c.Description + " " + c.ProviderURL)

	// GitHub
	if strings.Contains(lower, "github.com") {
		for _, part := range strings.Fields(c.Description + " " + c.ProviderURL) {
			if strings.HasPrefix(strings.ToLower(part), "https://github.com/") || strings.HasPrefix(strings.ToLower(part), "github.com/") {
				e.GitHub = part
				break
			}
		}
		if e.GitHub == "" && strings.HasPrefix(strings.ToLower(c.ProviderURL), "https://github.com/") {
			e.GitHub = c.ProviderURL
		}
	}

	// LinkedIn
	if strings.Contains(lower, "linkedin.com") {
		for _, part := range strings.Fields(c.Description + " " + c.ProviderURL) {
			if strings.Contains(strings.ToLower(part), "linkedin.com/company/") {
				e.LinkedIn = part
				break
			}
		}
	}

	// Blog / news signals
	if strings.Contains(lower, "/blog") || strings.Contains(lower, "/engineering") {
		e.Blog = c.ProviderURL
	}

	// Pricing signals
	pricingKeywords := []string{"pricing", "subscription", "per month", "per year", "free tier", "free plan", "paid plan", "enterprise", "starter plan"}
	for _, kw := range pricingKeywords {
		if strings.Contains(lower, kw) {
			e.Pricing = c.Description
			break
		}
	}

	// Hiring signals — capture hiring URLs
	if strings.Contains(lower, "careers") || strings.Contains(lower, "we're hiring") || strings.Contains(lower, "job opening") || strings.Contains(lower, "join us") {
		e.HiringPages = []string{c.ProviderURL}
	}

	// Technology signals
	techKeywords := []string{
		"openai", "anthropic", "langchain", "llm", "gpt", "vector database", "pinecone", "weaviate",
		"qdrant", "chroma", "elasticsearch", "postgres", "redis", "kafka", "kubernetes", "docker",
		"terraform", "aws", "gcp", "azure", "opentelemetry", "ebpf", "prometheus", "grafana",
		"datadog", "sentry", "clickhouse", "spark", "flink", "pytorch", "tensorflow",
		"react", "typescript", "python", "rust", "golang",
	}
	for _, tech := range techKeywords {
		if strings.Contains(lower, tech) {
			e.Technologies = append(e.Technologies, tech)
		}
	}

	// Evidence URL
	if c.ProviderURL != "" {
		e.EvidenceURLs = []string{c.ProviderURL}
	}

	// Snippet
	if c.Description != "" {
		e.Snippets = []string{c.Description}
	}

	return e
}

// addUniqueStrings appends items from src to dst if they are not already present.
func addUniqueStrings(dst *[]string, src []string) {
	existing := make(map[string]bool, len(*dst))
	for _, v := range *dst {
		existing[v] = true
	}
	for _, v := range src {
		if v != "" && !existing[v] {
			*dst = append(*dst, v)
			existing[v] = true
		}
	}
}
