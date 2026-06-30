// Package evidence defines the canonical Evidence type that flows through the
// entire Market Understanding Engine pipeline. Every research module produces
// and consumes []evidence.Evidence — never raw HTML, never ad-hoc structs.
package evidence

import (
	"net/url"
	"strings"
	"time"
)

// SourceType classifies the origin of a piece of evidence. Higher-authority
// sources are scored more heavily by the processor.
type SourceType string

const (
	// SourceTypeOfficialDoc is primary documentation from the company or product itself.
	SourceTypeOfficialDoc SourceType = "official_doc"
	// SourceTypeReviewSite is G2, Capterra, or similar software review aggregators.
	SourceTypeReviewSite SourceType = "review_site"
	// SourceTypeTechNews is TechCrunch, VentureBeat, The Information, etc.
	SourceTypeTechNews SourceType = "tech_news"
	// SourceTypeInvestorDB is Crunchbase, PitchBook, or CB Insights.
	SourceTypeInvestorDB SourceType = "investor_db"
	// SourceTypeProfessionalNetwork is LinkedIn or similar professional networks.
	SourceTypeProfessionalNetwork SourceType = "professional_network"
	// SourceTypeGitHub is GitHub repositories, issues, or wikis.
	SourceTypeGitHub SourceType = "github"
	// SourceTypeBlog is company blogs, personal blogs, or Medium posts.
	SourceTypeBlog SourceType = "blog"
	// SourceTypeJobBoard is job postings from LinkedIn Jobs, Indeed, Greenhouse, etc.
	SourceTypeJobBoard SourceType = "job_board"
	// SourceTypeAcademic is arXiv, Google Scholar, or similar academic sources.
	SourceTypeAcademic SourceType = "academic"
	// SourceTypeUnknown is any source that does not match known patterns.
	SourceTypeUnknown SourceType = "unknown"
)

// Evidence is the canonical representation of a single downloaded web page.
// It is produced by the collector and consumed by the processor and all research modules.
type Evidence struct {
	// URL is the canonical, normalised URL of the page.
	URL string
	// Domain is the bare host (e.g. "techcrunch.com") extracted from URL.
	Domain string
	// Title is the page title extracted from the <title> tag or first H1.
	Title string
	// Markdown is the cleaned, markdown-converted body text. Capped at 8 000 chars.
	Markdown string
	// Snippet is the short excerpt shown in the search result that led to this page.
	Snippet string
	// SourceType classifies the origin for authority scoring.
	SourceType SourceType
	// RetrievedAt is the wall-clock time when this page was fetched.
	RetrievedAt time.Time
	// Relevance is the normalised relevance score (0.0–1.0) assigned by the processor.
	Relevance float64
	// Confidence is the overall quality score (0.0–1.0) assigned by the processor.
	Confidence float64
	// ClusterID is assigned by the topic clusterer. Pages in the same cluster
	// share the same dominant keyword set.
	ClusterID int
}

// ────────────────────────────────────────────────────────────────────────────
// Authority weights — used by the processor for scoring.
// ────────────────────────────────────────────────────────────────────────────

// AuthorityScore returns a domain-based authority weight in [0.0, 1.0].
// Higher weight = more trusted source.
func AuthorityScore(domain string) float64 {
	d := strings.ToLower(strings.TrimPrefix(domain, "www."))

	// Exact-match high-authority sources.
	switch d {
	case "crunchbase.com":
		return 0.90
	case "pitchbook.com", "cbinsights.com":
		return 0.88
	case "techcrunch.com", "venturebeat.com", "theinformation.com":
		return 0.80
	case "g2.com", "capterra.com", "getapp.com", "trustradius.com":
		return 0.82
	case "linkedin.com":
		return 0.75
	case "github.com":
		return 0.78
	case "arxiv.org", "papers.ssrn.com":
		return 0.70
	case "producthunt.com":
		return 0.65
	}

	// Pattern-based.
	switch {
	case strings.HasPrefix(d, "docs.") || strings.Contains(d, ".docs."):
		return 0.88
	case strings.HasPrefix(d, "developer.") || strings.HasPrefix(d, "dev."):
		return 0.85
	case strings.HasPrefix(d, "blog.") || strings.Contains(d, ".blog."):
		return 0.55
	case strings.HasSuffix(d, ".substack.com"):
		return 0.58
	case strings.HasSuffix(d, ".medium.com") || d == "medium.com":
		return 0.52
	case strings.HasPrefix(d, "jobs.") || strings.HasPrefix(d, "careers."):
		return 0.60
	case strings.HasSuffix(d, ".edu"):
		return 0.72
	case strings.HasSuffix(d, ".gov"):
		return 0.68
	}

	return 0.50 // unknown source
}

// InferSourceType classifies a domain into a SourceType.
func InferSourceType(rawURL string) SourceType {
	u, err := url.Parse(rawURL)
	if err != nil {
		return SourceTypeUnknown
	}
	d := strings.ToLower(strings.TrimPrefix(u.Host, "www."))

	switch {
	case d == "github.com":
		return SourceTypeGitHub
	case d == "linkedin.com":
		return SourceTypeProfessionalNetwork
	case d == "crunchbase.com" || d == "pitchbook.com" || d == "cbinsights.com":
		return SourceTypeInvestorDB
	case d == "techcrunch.com" || d == "venturebeat.com" || d == "theinformation.com" ||
		d == "wired.com" || d == "forbes.com" || d == "businessinsider.com":
		return SourceTypeTechNews
	case d == "g2.com" || d == "capterra.com" || d == "getapp.com" || d == "trustradius.com":
		return SourceTypeReviewSite
	case strings.HasPrefix(d, "docs.") || strings.Contains(d, ".docs.") || strings.HasPrefix(d, "developer."):
		return SourceTypeOfficialDoc
	case strings.HasSuffix(d, ".edu") || d == "arxiv.org":
		return SourceTypeAcademic
	case strings.HasPrefix(d, "blog.") || strings.Contains(d, ".blog.") ||
		strings.HasSuffix(d, ".substack.com") || d == "medium.com" || strings.HasSuffix(d, ".medium.com"):
		return SourceTypeBlog
	case strings.HasPrefix(d, "jobs.") || strings.HasPrefix(d, "careers.") ||
		d == "greenhouse.io" || d == "lever.co" || d == "indeed.com" || d == "glassdoor.com":
		return SourceTypeJobBoard
	}

	return SourceTypeUnknown
}

// ExtractDomain returns the bare host from a URL (strips www., lowercased).
func ExtractDomain(rawURL string) string {
	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	host := strings.ToLower(u.Host)
	host = strings.TrimPrefix(host, "www.")
	// Strip port.
	if idx := strings.LastIndex(host, ":"); idx > 0 {
		host = host[:idx]
	}
	return host
}

// NormalizeURL returns a canonical form of a URL suitable for deduplication:
// - lowercased scheme + host
// - path kept as-is
// - tracking query parameters stripped (utm_*, fbclid, gclid, etc.)
func NormalizeURL(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return strings.ToLower(rawURL)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Fragment = "" // fragments are client-side only

	// Strip known tracking params.
	q := u.Query()
	for key := range q {
		lower := strings.ToLower(key)
		if strings.HasPrefix(lower, "utm_") ||
			lower == "fbclid" || lower == "gclid" || lower == "mc_cid" ||
			lower == "mc_eid" || lower == "ref" || lower == "source" {
			q.Del(key)
		}
	}
	if len(q) > 0 {
		u.RawQuery = q.Encode()
	} else {
		u.RawQuery = ""
	}

	return u.String()
}
