package reasoning

import (
	"strings"
	"unicode"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// NormalizeEntities performs Pass 1 of the reasoning pipeline. It normalizes
// entity names (case, whitespace, common abbreviations, URL→brand conversion)
// and applies type-specific quality filters. This pass is purely deterministic -
// no AI.
func NormalizeEntities(entities []extractor.Entity) []extractor.Entity {
	// Collect all company names first so the technology filter can reference them.
	companyNames := extractCompanyNames(entities)

	normalized := make([]extractor.Entity, 0, len(entities))
	for _, e := range entities {
		e.Value = normalizeEntityValue(e.Value, e.Type)
		if e.Value == "" {
			continue
		}

		// Apply property value whitespace trimming.
		if e.Properties != nil {
			for k, v := range e.Properties {
				e.Properties[k] = strings.TrimSpace(v)
			}
		}

		// Type-specific quality filters.
		switch e.Type {
		case graph.NodeTypeTechnology:
			if !isValidTechnology(e.Value, companyNames) {
				continue
			}
		case graph.NodeTypeCustomer:
			if !isValidCustomer(e) {
				continue
			}
		case graph.NodeTypeCompetitor:
			if !isValidCompetitor(e.Value) {
				continue
			}
		}

		normalized = append(normalized, e)
	}

	return normalized
}

// extractCompanyNames returns a lowercase set of all company names in the
// entity list, used to filter false-positive technology entries.
func extractCompanyNames(entities []extractor.Entity) map[string]bool {
	names := make(map[string]bool)
	for _, e := range entities {
		if e.Type == graph.NodeTypeCompany {
			names[strings.ToLower(strings.TrimSpace(e.Value))] = true
		}
	}
	return names
}

// normalizeEntityValue cleans up an entity name for consistent comparison
// and storage. The nodeType influences title-casing rules.
func normalizeEntityValue(value string, nodeType graph.NodeType) string {
	// Trim whitespace.
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	// Detect and convert URL-like values to brand names (e.g. "make.design" →
	// "Make Design", "www.stripe.com" → "Stripe").
	if looksLikeURL(value) {
		value = urlToBrandName(value)
	}

	// Collapse multiple spaces.
	parts := strings.Fields(value)
	value = strings.Join(parts, " ")

	// Apply common abbreviation normalization (AI, API, SaaS, etc.).
	value = applyAbbreviations(value)

	// Apply singular normalization - strip trailing "s" for multi-word terms.
	// Only for feature and use_case nodes where plural variants are common.
	if nodeType == graph.NodeTypeFeature || nodeType == graph.NodeTypeUseCase {
		value = singularize(value)
	}

	// Normalize punctuation - trim leading/trailing hyphens and underscores.
	value = strings.Trim(value, "-_")
	value = strings.TrimSpace(value)

	return value
}

// looksLikeURL returns true if the value looks like a bare domain or URL.
// It must contain a dot, no spaces, and look like a hostname.
func looksLikeURL(s string) bool {
	if strings.Contains(s, " ") {
		return false
	}
	// Strip scheme.
	stripped := s
	if i := strings.Index(stripped, "://"); i >= 0 {
		stripped = stripped[i+3:]
	}
	// Must still contain a dot to be a domain.
	if !strings.Contains(stripped, ".") {
		return false
	}
	// Must not look like a version string (e.g. "v1.2.3").
	if len(stripped) > 0 && (stripped[0] == 'v' || stripped[0] == 'V') {
		return false
	}
	// Reject values that are just numeric (IP addresses, versions).
	allNumericOrDot := true
	for _, r := range stripped {
		if !unicode.IsDigit(r) && r != '.' {
			allNumericOrDot = false
			break
		}
	}
	return !allNumericOrDot
}

// urlToBrandName converts a bare domain/URL into a Title-Cased brand name.
// Examples:
//
//	"make.design"          → "Make Design"
//	"www.stripe.com"       → "Stripe"
//	"https://parallel.ai"  → "Parallel AI"
func urlToBrandName(raw string) string {
	// Strip scheme.
	s := raw
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	// Strip path, query, fragment.
	for _, sep := range []string{"/", "?", "#"} {
		if i := strings.Index(s, sep); i >= 0 {
			s = s[:i]
		}
	}
	// Strip www prefix.
	s = strings.TrimPrefix(s, "www.")

	// Split by dots and common TLDs.
	knownTLDs := map[string]bool{
		"com": true, "io": true, "co": true, "net": true, "org": true,
		"ai":     false, // "ai" kept - it's meaningful (Parallel AI, etc.)
		"design": false, "app": false, "dev": false, "cloud": false,
	}

	parts := strings.Split(s, ".")
	words := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			continue
		}
		lower := strings.ToLower(p)
		if isTLD, ok := knownTLDs[lower]; ok && isTLD {
			continue // skip known TLDs like .com, .net
		}
		// Keep meaningful TLDs / extensions as words (e.g. "design", "ai").
		words = append(words, strings.Title(strings.ToLower(p))) //nolint:staticcheck
	}
	if len(words) == 0 {
		return raw
	}

	result := strings.Join(words, " ")
	// Re-apply abbreviations so "Ai" → "AI", "Api" → "API" etc.
	return applyAbbreviations(result)
}

// singularize removes a trailing "s" from the last word of a multi-character
// phrase when the word is longer than 4 characters. This handles common
// plural variants like "Refinements" → "Refinement".
func singularize(value string) string {
	words := strings.Fields(value)
	if len(words) == 0 {
		return value
	}
	last := words[len(words)-1]
	// Only strip if the word ends in "s" but not "ss", "us", "is" and is long enough.
	if len(last) > 5 &&
		strings.HasSuffix(last, "s") &&
		!strings.HasSuffix(last, "ss") &&
		!strings.HasSuffix(last, "us") &&
		!strings.HasSuffix(last, "is") &&
		!strings.HasSuffix(last, "ies") { // already singular form
		// Simple strip - handles "Refinements" → "Refinement", "Integrations" → "Integration"
		words[len(words)-1] = last[:len(last)-1]
	}
	return strings.Join(words, " ")
}

// isValidTechnology returns false for technology entities that are clearly not
// technologies - e.g. company names, bare URLs, or blocklisted generic terms.
func isValidTechnology(value string, companyNames map[string]bool) bool {
	lower := strings.ToLower(value)

	// Reject if it matches a known company name.
	if companyNames[lower] {
		return false
	}

	// Reject bare URLs (contains a dot but no spaces, looks like a domain).
	if looksLikeURL(value) {
		return false
	}

	// Reject generic non-technology terms.
	genericTerms := map[string]bool{
		"email": true, "web": true, "mobile": true, "platform": true,
		"online": true, "digital": true, "internet": true, "website": true,
		"social media": true, "browser": true, "desktop": true,
	}
	if genericTerms[lower] {
		return false
	}

	// Must be at least 2 characters and contain a letter.
	hasLetter := false
	for _, r := range value {
		if unicode.IsLetter(r) {
			hasLetter = true
			break
		}
	}
	return hasLetter && len(strings.TrimSpace(value)) >= 2
}

// isValidCustomer returns false for customer entities that look like generic
// content or showcase template examples rather than real paying customers.
func isValidCustomer(e extractor.Entity) bool {
	// Low-confidence customers are often incorrectly inferred from showcase content.
	if e.Confidence < 35 {
		return false
	}

	lower := strings.ToLower(e.Value)

	// Reject generic segment noise.
	genericCustomers := map[string]bool{
		"users":     true,
		"everyone":  true,
		"anyone":    true,
		"people":    true,
		"customers": true,
		"clients":   true,
		"unknown":   true,
		"example":   true,
		"sample":    true,
		"demo":      true,
		"showcase":  true,
		"template":  true,
	}
	if genericCustomers[lower] {
		return false
	}

	// Reject very short values - likely noise.
	if len(strings.TrimSpace(e.Value)) < 3 {
		return false
	}

	return true
}

// isValidCompetitor returns false if the value represents an LLM model, deep research feature,
// or general technology name rather than a competing platform/company.
func isValidCompetitor(value string) bool {
	lower := strings.ToLower(value)

	// Block specific model name keywords.
	modelKeywords := []string{
		"gpt-", "gpt3", "gpt4", "gpt5", "claude", "gemini", "llama", "mistral",
		"deepseek", "deep research", "deep-research", "deep_research",
		"gemma", "phi-3", "chatgpt", "gpt 5", "gpt 4", "gpt 3",
	}
	for _, kw := range modelKeywords {
		if strings.Contains(lower, kw) {
			return false
		}
	}

	// Reject if it matches common helper technologies.
	techKeywords := []string{
		"langchain", "llamaindex", "vector database", "chromadb", "pinecone",
		"milvus", "qdrant", "weaviate", "redis", "elasticsearch", "postgres",
	}
	for _, kw := range techKeywords {
		if strings.Contains(lower, kw) {
			return false
		}
	}

	// Reject very short values - likely noise.
	if len(strings.TrimSpace(value)) < 3 {
		return false
	}

	return true
}

// applyAbbreviations expands or normalizes common business abbreviations.
var abbreviationMap = map[string]string{
	"ai":      "AI",
	"api":     "API",
	"apis":    "APIs",
	"inc":     "Inc",
	"co":      "Co",
	"ltd":     "Ltd",
	"corp":    "Corp",
	"saas":    "SaaS",
	"paas":    "PaaS",
	"iaas":    "IaaS",
	"crm":     "CRM",
	"erp":     "ERP",
	"sdk":     "SDK",
	"sdks":    "SDKs",
	"b2b":     "B2B",
	"b2c":     "B2C",
	"ml":      "ML",
	"llm":     "LLM",
	"devops":  "DevOps",
	"ci/cd":   "CI/CD",
	"aws":     "AWS",
	"gcp":     "GCP",
	"ui":      "UI",
	"ux":      "UX",
	"sso":     "SSO",
	"oauth":   "OAuth",
	"gdpr":    "GDPR",
	"hipaa":   "HIPAA",
	"soc2":    "SOC2",
	"sql":     "SQL",
	"nosql":   "NoSQL",
	"cdn":     "CDN",
	"dns":     "DNS",
	"http":    "HTTP",
	"https":   "HTTPS",
	"rest":    "REST",
	"grpc":    "gRPC",
	"graphql": "GraphQL",
}

func applyAbbreviations(value string) string {
	words := strings.Fields(value)
	for i, w := range words {
		lower := strings.ToLower(w)
		if replacement, ok := abbreviationMap[lower]; ok {
			words[i] = replacement
		}
	}
	return strings.Join(words, " ")
}

// normalizeString lowercases and trims for comparison keys.
func normalizeString(s string) string {
	return strings.ToLower(strings.TrimSpace(s))
}
