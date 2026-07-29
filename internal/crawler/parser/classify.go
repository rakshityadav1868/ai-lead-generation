package parser

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
)

// classifyByURL returns a PageType based on the URL path using prefix heuristics.
// This is the primary classification signal.
func classifyByURL(path string) types.PageType {
	p := strings.ToLower(strings.TrimPrefix(path, "/"))
	p = stripLocale(p)

	if p == "" {
		return types.PageTypeHomepage
	}

	switch {
	case hasAnyPrefix(p, "pricing", "price", "plans", "plan"):
		return types.PageTypePricing
	case hasAnyPrefix(p, "feature", "product", "platform", "capability", "capabilities"):
		return types.PageTypeFeatures
	// Solutions pages describe who the product is for → treat as customers signal.
	case hasAnyPrefix(p, "solution"):
		return types.PageTypeCustomers
	case hasAnyPrefix(p, "customer", "client", "success-stor", "success_stor"):
		return types.PageTypeCustomers
	case hasAnyPrefix(p, "case-stud", "case_stud", "usecase", "use-case", "stories", "story"):
		return types.PageTypeCaseStudies
	case hasAnyPrefix(p, "about", "company", "team", "who-we-are", "mission", "our-story"):
		return types.PageTypeAbout
	case hasAnyPrefix(p, "secur"):
		return types.PageTypeSecurity
	case hasAnyPrefix(p, "compliance", "soc2", "gdpr", "hipaa", "trust-center", "trust/"):
		return types.PageTypeCompliance
	case hasAnyPrefix(p, "integrat", "connect", "ecosystem", "marketplace", "partner", "app-store"):
		return types.PageTypeIntegrations
	case hasAnyPrefix(p, "developers/", "dev/", "api-reference", "api-docs"):
		return types.PageTypeAPIDocs
	case hasAnyPrefix(p, "docs/", "documentation/", "guides/", "guide/", "reference/", "help/"):
		return types.PageTypeDocs
	// Blog post: has blog as prefix AND deeper path
	case strings.HasPrefix(p, "blog/") && strings.Count(p, "/") >= 1 && !strings.HasSuffix(p, "blog/"):
		return types.PageTypeBlogPost
	case hasAnyPrefix(p, "blog", "news", "articles", "posts", "insights", "journal"):
		return types.PageTypeBlog
	case hasAnyPrefix(p, "changelog", "releases", "release-notes", "whats-new", "what-s-new", "updates"):
		return types.PageTypeChangelog
	case hasAnyPrefix(p, "career", "job", "jobs", "hiring", "work-with-us", "join-us", "join"):
		return types.PageTypeCareer
	case hasAnyPrefix(p, "faq", "faqs", "help", "support", "kb/", "knowledgebase"):
		return types.PageTypeFAQ
	case hasAnyPrefix(p, "contact", "get-in-touch", "talk-to", "get-started", "demo"):
		return types.PageTypeContact
	case hasAnyPrefix(p, "term", "legal/", "tos", "eula"):
		return types.PageTypeTerms
	case hasAnyPrefix(p, "privacy", "cookie"):
		return types.PageTypePrivacy
	case hasAnyPrefix(p, "resource", "library", "toolkit", "templates", "ebook", "whitepaper"):
		return types.PageTypeResources
	default:
		return types.PageTypeUnknown
	}
}

// classifyByH1 refines a classification using the page's first h1 heading.
// Only called when URL-based classification returns Unknown.
func classifyByH1(h1 string) types.PageType {
	lower := strings.ToLower(h1)
	switch {
	case containsAny(lower, "pricing", "plans", "cost"):
		return types.PageTypePricing
	case containsAny(lower, "about", "our story", "who we are", "our mission"):
		return types.PageTypeAbout
	case containsAny(lower, "feature", "capability", "capabilities"):
		return types.PageTypeFeatures
	case containsAny(lower, "customer", "case stud", "success stor"):
		return types.PageTypeCustomers
	case containsAny(lower, "integration", "connect", "ecosystem"):
		return types.PageTypeIntegrations
	case containsAny(lower, "career", "job opening", "we're hiring"):
		return types.PageTypeCareer
	case containsAny(lower, "contact", "get in touch", "talk to"):
		return types.PageTypeContact
	case containsAny(lower, "faq", "f.a.q.", "frequently asked"):
		return types.PageTypeFAQ
	case containsAny(lower, "security", "compliance"):
		return types.PageTypeSecurity
	case containsAny(lower, "privacy policy"):
		return types.PageTypePrivacy
	case containsAny(lower, "terms of service", "terms of use"):
		return types.PageTypeTerms
	default:
		return types.PageTypeUnknown
	}
}

// ClassifyPage returns the PageType for a given URL path and optional h1 text.
// URL classification takes priority; h1 is used as a fallback.
func ClassifyPage(urlPath string, h1 string) types.PageType {
	pt := classifyByURL(urlPath)
	if pt != types.PageTypeUnknown {
		return pt
	}
	return classifyByH1(h1)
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

// containsAny returns true if s contains any of the given substrings.
func containsAny(s string, substrings ...string) bool {
	for _, sub := range substrings {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func stripLocale(p string) string {
	parts := strings.Split(p, "/")
	if len(parts) == 0 {
		return p
	}
	first := parts[0]
	if isLocalePart(first) {
		return strings.Join(parts[1:], "/")
	}
	return p
}

func isLocalePart(s string) bool {
	if len(s) == 2 {
		return isLetter(s[0]) && isLetter(s[1])
	}
	if len(s) == 5 && s[2] == '-' {
		return isLetter(s[0]) && isLetter(s[1]) && isLetter(s[3]) && isLetter(s[4])
	}
	return false
}

func isLetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
