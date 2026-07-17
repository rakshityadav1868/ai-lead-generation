package discovery

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// classifyPathType returns a PageType based on the URL path alone.
// This heuristic runs before the page is fetched, so it enables priority-based
// URL ordering without requiring any HTTP requests.
//
// The classification is intentionally coarse - the parser package performs a
// more accurate classification after the full HTML has been parsed.
func classifyPathType(path string) types.PageType {
	p := strings.ToLower(path)

	// Exact root
	if p == "/" || p == "" {
		return types.PageTypeHomepage
	}

	// Strip leading slash for prefix matching
	p = strings.TrimPrefix(p, "/")

	switch {
	case hasAnyPrefix(p, "pricing", "price", "plans", "plan"):
		return types.PageTypePricing

	case hasAnyPrefix(p, "feature", "product", "platform", "solution", "capability"):
		return types.PageTypeFeatures

	case hasAnyPrefix(p, "customer", "client", "success-story", "success_story"):
		return types.PageTypeCustomers

	case hasAnyPrefix(p, "case-stud", "case_stud", "story", "stories", "usecase", "use-case"):
		return types.PageTypeCaseStudies

	case hasAnyPrefix(p, "about", "company", "team", "who-we-are", "mission"):
		return types.PageTypeAbout

	case hasAnyPrefix(p, "secur"):
		return types.PageTypeSecurity

	case hasAnyPrefix(p, "compliance", "soc2", "gdpr", "hipaa", "trust"):
		return types.PageTypeCompliance

	case hasAnyPrefix(p, "integrat", "connect", "ecosystem", "marketplace", "partner"):
		return types.PageTypeIntegrations

	case hasAnyPrefix(p, "developers/", "dev/", "api/"):
		return types.PageTypeAPIDocs

	case hasAnyPrefix(p, "docs/", "documentation/", "guides/", "guide/", "reference/"):
		return types.PageTypeDocs

	// Blog post: has /blog/ as a prefix AND has further path segments
	case strings.HasPrefix(p, "blog/") && strings.Count(p, "/") >= 1:
		return types.PageTypeBlogPost

	case hasAnyPrefix(p, "blog", "news", "articles", "posts", "insights", "learn"):
		return types.PageTypeBlog

	case hasAnyPrefix(p, "changelog", "releases", "release-notes", "what-s-new", "whats-new", "updates"):
		return types.PageTypeChangelog

	case hasAnyPrefix(p, "career", "job", "jobs", "hiring", "work-with-us", "join-us"):
		return types.PageTypeCareer

	case hasAnyPrefix(p, "faq", "faqs", "help", "support", "kb", "knowledgebase", "knowledge-base"):
		return types.PageTypeFAQ

	case hasAnyPrefix(p, "contact", "get-in-touch", "get-started", "talk-to"):
		return types.PageTypeContact

	case hasAnyPrefix(p, "term", "legal", "tos", "eula"):
		return types.PageTypeTerms

	case hasAnyPrefix(p, "privacy", "cookie"):
		return types.PageTypePrivacy

	case hasAnyPrefix(p, "resource", "library", "toolkit", "templates", "ebook", "whitepaper"):
		return types.PageTypeResources

	default:
		return types.PageTypeUnknown
	}
}

// hasAnyPrefix returns true if s starts with any of the given prefixes.
func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// assignPriority returns the crawl priority score for a URL given the active
// CrawlProfile. It classifies the URL path heuristically and looks up the
// corresponding priority in the profile's PagePriority map.
func assignPriority(rawPath string, profile config.CrawlProfile) int {
	return AssignPriorityWithLabel(rawPath, "", profile)
}

// ClassifyPathType is an exported wrapper around classifyPathType.
func ClassifyPathType(path string) types.PageType {
	return classifyPathType(path)
}

// ClassifyLinkLabel classifies the link based on its anchor text / label.
func ClassifyLinkLabel(label string) types.PageType {
	l := strings.ToLower(strings.TrimSpace(label))
	switch {
	case strings.Contains(l, "pricing") || strings.Contains(l, "price") || strings.Contains(l, "plan"):
		return types.PageTypePricing

	case strings.Contains(l, "how it works") || strings.Contains(l, "how-it-works") || strings.Contains(l, "why us") ||
		strings.Contains(l, "feature") || strings.Contains(l, "platform") || strings.Contains(l, "product") ||
		strings.Contains(l, "solution"):
		return types.PageTypeFeatures

	case strings.Contains(l, "enterprise"):
		return types.PageTypeEnterprise

	case strings.Contains(l, "developers") || strings.Contains(l, "api") || strings.Contains(l, "developer"):
		return types.PageTypeAPIDocs

	case strings.Contains(l, "customer") || strings.Contains(l, "client") || strings.Contains(l, "case stud") ||
		strings.Contains(l, "success stor"):
		return types.PageTypeCustomers

	case strings.Contains(l, "about") || strings.Contains(l, "company") || strings.Contains(l, "team") ||
		strings.Contains(l, "who we are"):
		return types.PageTypeAbout

	case strings.Contains(l, "docs") || strings.Contains(l, "documentation") || strings.Contains(l, "guides"):
		return types.PageTypeDocs

	case strings.Contains(l, "career") || strings.Contains(l, "jobs") || strings.Contains(l, "hiring"):
		return types.PageTypeCareer

	case strings.Contains(l, "blog") || strings.Contains(l, "news") || strings.Contains(l, "articles") ||
		strings.Contains(l, "insights"):
		return types.PageTypeBlog

	case strings.Contains(l, "security") || strings.Contains(l, "compliance") || strings.Contains(l, "trust"):
		return types.PageTypeSecurity

	case strings.Contains(l, "terms") || strings.Contains(l, "tos") || strings.Contains(l, "legal"):
		return types.PageTypeTerms

	case strings.Contains(l, "privacy") || strings.Contains(l, "cookie"):
		return types.PageTypePrivacy
	}
	return types.PageTypeUnknown
}

// AssignPriorityWithLabel computes priority score based on both raw URL path and anchor text label.
func AssignPriorityWithLabel(rawPath string, label string, profile config.CrawlProfile) int {
	pt := ClassifyLinkLabel(label)
	if pt == types.PageTypeUnknown {
		pt = classifyPathType(rawPath)
	}
	return profile.Score(pt)
}
