// Package providers defines interfaces and structures for candidate company data source providers.
package providers

import (
	"context"
	"regexp"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
)

// CandidateCompany represents raw metadata about a discovered company.
type CandidateCompany struct {
	Name        string   `json:"name"`
	Website     string   `json:"website"`
	Description string   `json:"description"`
	Industry    string   `json:"industry"`
	Employees   string   `json:"employees"`
	Funding     string   `json:"funding"`
	Location    string   `json:"location"`
	Confidence  float64  `json:"confidence"`
	Provider    string   `json:"provider"`
	ProviderURL string   `json:"provider_url"`
	Aliases     []string `json:"aliases,omitempty"`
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

