// Package classifier classifies LinkedIn URLs into entity kinds (PageKind)
// using only path-pattern matching — zero network calls, zero LLM usage.
package classifier

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// ClassifyURL returns the PageKind for the given LinkedIn URL.
// The classification is purely based on the URL path structure; it never
// fetches the page or calls an LLM.
//
// Rules (first match wins):
//
//	/company/<slug>/posts         → PageKindPost    (Posts tab, NOT a company)
//	/company/<slug>               → PageKindCompany
//	/showcase/<slug>              → PageKindShowcase
//	/school/<slug>                → PageKindSchool
//	/posts/<slug>                 → PageKindPost
//	/pulse/<slug>                 → PageKindArticle
//	/in/<slug>                    → PageKindPerson
//	/events/<id>                  → PageKindEvent
//	/jobs/view/<id>               → PageKindJob
//	/groups/<id>                  → PageKindGroup
//	/newsletters/<id>             → PageKindNewsletter
//	/learning/…                   → PageKindLearning
//	(anything else)               → PageKindUnknown
func ClassifyURL(rawURL string) types.PageKind {
	// Strip scheme, host, query, and fragment so we only look at the path.
	path := extractPath(rawURL)

	// Normalize: lowercase, strip trailing slash.
	path = strings.ToLower(strings.TrimRight(path, "/"))

	switch {
	// -----------------------------------------------------------------------
	// Company-like pages — all feed through ParseCompany.
	// -----------------------------------------------------------------------

	// /company/<slug>/posts is the Posts *tab* on a company profile.
	// It must be classified as Post, not Company.
	case hasSegment(path, "company") && (strings.HasSuffix(path, "/posts") ||
		strings.Contains(path, "/posts/") ||
		strings.HasSuffix(path, "/jobs") ||
		strings.HasSuffix(path, "/people") ||
		strings.HasSuffix(path, "/about") ||
		strings.HasSuffix(path, "/life") ||
		strings.HasSuffix(path, "/videos") ||
		strings.HasSuffix(path, "/events") ||
		strings.HasSuffix(path, "/insights") ||
		strings.HasSuffix(path, "/products")):
		// Tabs other than Overview are post-like content pages.
		// Company tabs that carry sub-content (/posts, /jobs, etc.) are NOT
		// the canonical company page — discard them.
		return types.PageKindPost

	case hasSegment(path, "company"):
		return types.PageKindCompany

	case hasSegment(path, "showcase"):
		return types.PageKindShowcase

	case hasSegment(path, "school"):
		return types.PageKindSchool

	// -----------------------------------------------------------------------
	// Post / article pages.
	// -----------------------------------------------------------------------

	case hasSegment(path, "posts"):
		return types.PageKindPost

	case hasSegment(path, "pulse"):
		return types.PageKindArticle

	// -----------------------------------------------------------------------
	// Non-company entity pages.
	// -----------------------------------------------------------------------

	case hasSegment(path, "in"):
		return types.PageKindPerson

	case hasSegment(path, "events"):
		return types.PageKindEvent

	case pathStartsWith(path, "/jobs"):
		return types.PageKindJob

	case hasSegment(path, "groups"):
		return types.PageKindGroup

	case hasSegment(path, "newsletters"):
		return types.PageKindNewsletter

	case pathStartsWith(path, "/learning"):
		return types.PageKindLearning

	default:
		return types.PageKindUnknown
	}
}

// IsCompanyLike reports whether the given PageKind should be routed through
// ParseCompany().  Company, Showcase, and School pages all share the LinkedIn
// Voyager Organization schema and can be parsed by the same parser.
func IsCompanyLike(kind types.PageKind) bool {
	return kind == types.PageKindCompany ||
		kind == types.PageKindShowcase ||
		kind == types.PageKindSchool
}

// IsPostLike reports whether the given PageKind represents a post or article
// that should be routed through the post-resolution pipeline.
func IsPostLike(kind types.PageKind) bool {
	return kind == types.PageKindPost || kind == types.PageKindArticle
}

// ---------------------------------------------------------------------------
// Internal helpers
// ---------------------------------------------------------------------------

// extractPath strips the scheme, host, query string, and fragment from a URL,
// returning only the path component.  Works without importing net/url to keep
// this package dependency-free.
func extractPath(raw string) string {
	// Strip scheme (https://, http://)
	s := raw
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	// Strip host (everything up to first '/')
	if i := strings.Index(s, "/"); i >= 0 {
		s = s[i:]
	} else {
		return "/"
	}
	// Strip query string and fragment
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		s = s[:i]
	}
	return s
}

// hasSegment reports whether path contains /segment/ or /segment at end,
// as the *first meaningful segment* after the root.
// e.g. hasSegment("/company/acme", "company") == true
//
// We only check first-level segments to avoid false positives like
// /in/someone/company/something.
func hasSegment(path, segment string) bool {
	// path is already lowercase with no trailing slash.
	prefix := "/" + segment + "/"
	return strings.HasPrefix(path, prefix) || path == "/"+segment
}

// pathStartsWith checks whether path starts with the given prefix
// (after lowercase normalization).
func pathStartsWith(path, prefix string) bool {
	return strings.HasPrefix(path, prefix)
}
