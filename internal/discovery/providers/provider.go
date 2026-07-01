// Package providers defines interfaces and structures for candidate company data source providers.
package providers

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

// ResolvedDomain represents a domain with a resolution confidence.
type ResolvedDomain struct {
	Domain     string `json:"domain"`
	Confidence int    `json:"confidence"`
}

// SignalInfo represents GTM timeline signals extracted from posts or sites.
type SignalInfo struct {
	Type        string `json:"type"`        // e.g. "Migration", "Hiring", "Funding" etc.
	Description string `json:"description"` // e.g. "Migrated from Auth0"
	Date        string `json:"date"`        // e.g. "June", "2026-07"
}

// EvidenceInfo represents rich metadata about a piece of evidence.
type EvidenceInfo struct {
	URL                 string       `json:"url"`
	Title               string       `json:"title"`
	Snippet             string       `json:"snippet"`
	Provider            string       `json:"provider"`
	PageType            string       `json:"page_type"`
	Timestamp           time.Time    `json:"timestamp"`
	Authority           int          `json:"authority"`
	Confidence          int          `json:"confidence"`
	ExtractedEntities   []string     `json:"extracted_entities"`
	QueryString         string       `json:"query_string"`
	Author              string       `json:"author,omitempty"`
	PostDate            string       `json:"post_date,omitempty"`
	ReactionCount       int          `json:"reaction_count,omitempty"`
	CommentCount        int          `json:"comment_count,omitempty"`
	CompanyLinkedInURL  string       `json:"company_linkedin_url,omitempty"`
	ReferencedCompanies []string     `json:"referenced_companies,omitempty"`
	Signals             []SignalInfo `json:"signals,omitempty"`
	PublisherCompany    string       `json:"publisher_company,omitempty"`
	MentionedCompanies  []string     `json:"mentioned_companies,omitempty"`
}

// CandidateCompany represents raw metadata about a discovered company.
type CandidateCompany struct {
	Name                 string           `json:"name"`
	Website              string           `json:"website"`
	Description          string           `json:"description"`
	Industry             string           `json:"industry"`
	Employees            string           `json:"employees"`
	Funding              string           `json:"funding"`
	Location             string           `json:"location"`
	Confidence           float64          `json:"confidence"`
	Provider             string           `json:"provider"`
	ProviderURL          string           `json:"provider_url"`
	Aliases              []string         `json:"aliases,omitempty"`
	Evidences            []EvidenceInfo   `json:"evidences,omitempty"`
	ResolvedDomains      []ResolvedDomain `json:"resolved_domains,omitempty"`
	EntityConfidence     int              `json:"entity_confidence,omitempty"`
	DiscoveryRelevance   int              `json:"discovery_relevance,omitempty"`
	DiscoveredFrom       []string         `json:"discovered_from,omitempty"`
	DiscoveryStage       string           `json:"discovery_stage,omitempty"`
	DiscoveryStatus      string           `json:"discovery_status,omitempty"`
	RejectionStage       string           `json:"rejection_stage,omitempty"`
	RejectionReasons     []string         `json:"rejection_reasons,omitempty"`
	DiscoverySources     []string         `json:"discovery_sources,omitempty"`
	DiscoveryConfidence  int              `json:"discovery_confidence,omitempty"`
	Signals              []SignalInfo     `json:"signals,omitempty"`
	PublisherCompany     string           `json:"publisher_company,omitempty"`
	MentionedCompanies   []string         `json:"mentioned_companies,omitempty"`
	ResolutionConfidence int              `json:"resolution_confidence,omitempty"`
	CompanyType          string           `json:"company_type,omitempty"`
	ExplainReason        string           `json:"explain_reason,omitempty"`
}

// CandidateProvider defines the parsing capability for each source platform.
type CandidateProvider interface {
	Name() string
	Confidence() float64
	Parse(ctx context.Context, results []search.Result) ([]CandidateCompany, error)
}

var (
	domainRegex   = regexp.MustCompile(`(?i)\b(?:https?://)?(?:www\.)?([a-zA-Z0-9-]+\.(?:com|io|ai|net|org|co|dev|sh|app|us|ca|uk|eu|tech|global))\b`)
	employeeRegex = regexp.MustCompile(`(?i)\b(\d+-\d+|\d+–\d+|\d+\s*to\s*\d+|\d+\+)\s*(?:employees|people|members|staff)\b`)
	fundingRegex  = regexp.MustCompile(`(?i)\b(Pre-Seed|Seed|Series A|Series B|Series C|Series D|Series E|Angel|Grant|Debt|Venture)\b`)
)

// ExtractWebsite extracts a domain from snippet or falls back to name-based domain.
func ExtractWebsite(title, snippet, slug string) string {
	// First try to find any domain in the snippet
	matches := domainRegex.FindStringSubmatch(snippet)
	if len(matches) > 1 {
		return "https://" + strings.ToLower(matches[1])
	}
	// Try the title
	matches = domainRegex.FindStringSubmatch(title)
	if len(matches) > 1 {
		return "https://" + strings.ToLower(matches[1])
	}
	// Fallback to slug
	if slug != "" {
		return "https://" + strings.ToLower(slug) + ".com"
	}
	return ""
}

// ExtractEmployees extracts employee count from snippet text.
func ExtractEmployees(snippet string) string {
	matches := employeeRegex.FindStringSubmatch(snippet)
	if len(matches) > 1 {
		return strings.TrimSpace(matches[1])
	}
	// Check standard ranges
	lower := strings.ToLower(snippet)
	ranges := []string{"1-10", "11-50", "51-200", "201-500", "501-1000", "1000-5000", "5000-10000", "10000+"}
	for _, r := range ranges {
		if strings.Contains(lower, r) {
			return r
		}
	}
	return "11-50" // default candidate size
}

// ExtractFunding extracts funding round keywords from snippet.
func ExtractFunding(snippet string) string {
	match := fundingRegex.FindString(snippet)
	if match != "" {
		// Capitalize
		return strings.Title(strings.ToLower(match))
	}
	return "Seed" // default fallback
}

// CleanName cleans trailing provider branding from titles.
func CleanName(title string, suffixes []string) string {
	name := title
	// Strip after pipes or dashes
	if idx := strings.Index(name, " | "); idx >= 0 {
		name = name[:idx]
	} else if idx := strings.Index(name, " - "); idx >= 0 {
		name = name[:idx]
	} else if idx := strings.Index(name, " : "); idx >= 0 {
		name = name[:idx]
	}

	for _, suff := range suffixes {
		name = strings.ReplaceAll(name, suff, "")
	}
	return strings.TrimSpace(name)
}

// CleanNameFromSlug formats a slug (e.g. parallel-ai -> Parallel AI) as a clean company name.
func CleanNameFromSlug(slug string) string {
	slug = strings.ReplaceAll(slug, "-", " ")
	slug = strings.ReplaceAll(slug, "_", " ")
	parts := strings.Fields(slug)
	for i, p := range parts {
		if len(p) > 0 {
			// Title case each word
			parts[i] = strings.Title(strings.ToLower(p))
		}
	}
	return strings.Join(parts, " ")
}

// CleanNameFromDomain extracts a clean company name from a domain name.
func CleanNameFromDomain(domain string) string {
	domain = strings.ToLower(strings.TrimPrefix(domain, "www."))
	subdomains := []string{"docs.", "blog.", "app.", "api.", "status.", "support.", "help.", "docs-beta.", "dev."}
	for _, sub := range subdomains {
		if strings.HasPrefix(domain, sub) {
			domain = strings.TrimPrefix(domain, sub)
			break
		}
	}
	if idx := strings.Index(domain, "."); idx >= 0 {
		domain = domain[:idx]
	}
	return CleanNameFromSlug(domain)
}

