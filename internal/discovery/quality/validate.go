package quality

import (
	"sort"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
)

// RejectReason is a machine-readable reason a candidate was blocked from the
// graph. Every rejection carries one — Discovery never silently drops a
// candidate.
type RejectReason string

const (
	ReasonInvalidName      RejectReason = "invalid_name"
	ReasonNotCompanyURL    RejectReason = "not_company_url"
	ReasonMissingURL       RejectReason = "missing_linkedin_url"
	ReasonDuplicateURL     RejectReason = "duplicate_linkedin_url"
	ReasonDuplicateName    RejectReason = "duplicate_canonical_name"
	ReasonDuplicateWebsite RejectReason = "duplicate_website"
	ReasonBelowQuality     RejectReason = "below_quality_threshold"
)

// RejectedCandidate records a candidate blocked from the graph, with provenance.
type RejectedCandidate struct {
	Name        string       `json:"name"`
	LinkedInURL string       `json:"linkedin_url"`
	Reason      RejectReason `json:"reason"`
	Detail      string       `json:"detail,omitempty"`
	Quality     int          `json:"quality"`
}

// Thresholds configures the quality gate. A candidate below MinQuality is
// rejected UNLESS it carries strong external evidence (best evidence
// confidence >= StrongEvidence) — Discovery is recall-first and lets strong
// evidence rescue thin metadata.
type Thresholds struct {
	MinQuality     int
	StrongEvidence int
}

// DefaultThresholds returns recall-first defaults: a low quality floor that
// strong evidence can override.
func DefaultThresholds() Thresholds {
	return Thresholds{MinQuality: 25, StrongEvidence: 80}
}

// invalidNames are placeholder / non-company titles that must never enter the
// graph as a company.
var invalidNames = map[string]bool{
	"":                true,
	"linkedin":        true,
	"access denied":   true,
	"sign up":         true,
	"log in":          true,
	"join linkedin":   true,
	"page not found":  true,
	"unknown":         true,
	"n/a":             true,
	"post | linkedin": true,
	"overview":        true,
	"generic author":  true,
}

// ValidateCandidates applies the pre-graph quality gate. It returns the
// accepted candidates (deduped, valid, above threshold) and a rejection list
// with reasons. Deduplication is deterministic: the higher-quality candidate
// wins each collision, ties broken by name. Only real, unique companies are
// accepted.
func ValidateCandidates(cands []merge.CandidateCompany, th Thresholds) (accepted []merge.CandidateCompany, rejected []RejectedCandidate) {
	if th.MinQuality == 0 && th.StrongEvidence == 0 {
		th = DefaultThresholds()
	}

	// Stable input order so dedup winners are deterministic.
	ordered := make([]merge.CandidateCompany, len(cands))
	copy(ordered, cands)

	// Repair legacy records before validating: strip LinkedIn <title>
	// artifacts from names ("(3) Acme: Posts | LinkedIn" → "Acme", entity
	// decoding) and never treat a URL-shortener domain as a canonical website
	// identity (shorturl.at/bit.ly links must not become dedup keys or
	// website_domain values).
	for i := range ordered {
		ordered[i].Name = parser.CleanTitleName(ordered[i].Name)
		if parser.IsShortenedURL(ordered[i].Website) {
			ordered[i].WebsiteDomain = ""
		} else if ordered[i].WebsiteDomain == "" && ordered[i].Website != "" {
			ordered[i].WebsiteDomain = parser.DomainOf(ordered[i].Website)
		}
	}
	sort.SliceStable(ordered, func(i, j int) bool {
		qi, qj := QualityScore(ordered[i]), QualityScore(ordered[j])
		if qi != qj {
			return qi > qj // higher quality first — becomes the dedup winner
		}
		return strings.ToLower(ordered[i].Name) < strings.ToLower(ordered[j].Name)
	})

	seenURL := map[string]bool{}
	seenName := map[string]bool{}
	seenSite := map[string]bool{}

	for _, c := range ordered {
		q := QualityScore(c)
		reject := func(r RejectReason, detail string) {
			rejected = append(rejected, RejectedCandidate{
				Name: c.Name, LinkedInURL: c.LinkedInURL, Reason: r, Detail: detail, Quality: q,
			})
		}

		// 1. Name validity.
		if invalidNames[strings.ToLower(strings.TrimSpace(c.Name))] {
			reject(ReasonInvalidName, "placeholder or non-company name")
			continue
		}

		// 2. URL presence + company-kind.
		if strings.TrimSpace(c.LinkedInURL) == "" {
			reject(ReasonMissingURL, "no canonical LinkedIn company URL")
			continue
		}
		if kind := classifier.ClassifyURL(c.LinkedInURL); !classifier.IsCompanyLike(kind) {
			reject(ReasonNotCompanyURL, "URL classifies as "+string(kind))
			continue
		}

		// 3. Deduplication (URL, canonical name, website).
		urlKey := normalizer.NormalizeURL(c.LinkedInURL)
		if urlKey != "" && seenURL[urlKey] {
			reject(ReasonDuplicateURL, urlKey)
			continue
		}
		nameKey := canonicalNameKey(c.Name)
		if nameKey != "" && seenName[nameKey] {
			reject(ReasonDuplicateName, nameKey)
			continue
		}
		siteKey := websiteKey(c)
		if siteKey != "" && seenSite[siteKey] {
			reject(ReasonDuplicateWebsite, siteKey)
			continue
		}

		// 4. Quality threshold — strong external evidence rescues thin metadata.
		if q < th.MinQuality && bestEvidenceConfidence(c) < th.StrongEvidence {
			reject(ReasonBelowQuality, "quality "+itoa(q)+" < "+itoa(th.MinQuality))
			continue
		}

		if urlKey != "" {
			seenURL[urlKey] = true
		}
		if nameKey != "" {
			seenName[nameKey] = true
		}
		if siteKey != "" {
			seenSite[siteKey] = true
		}
		accepted = append(accepted, c)
	}
	return accepted, rejected
}

// canonicalNameKey lowercases and strips punctuation and common company
// suffixes so "Clerk" and "Clerk, Inc." collide.
func canonicalNameKey(name string) string {
	n := strings.ToLower(strings.TrimSpace(name))
	var b strings.Builder
	for _, r := range n {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == ' ' {
			b.WriteRune(r)
		}
	}
	fields := strings.Fields(b.String())
	suffixes := map[string]bool{"inc": true, "llc": true, "ltd": true, "corp": true, "co": true, "gmbh": true, "the": true}
	var kept []string
	for _, f := range fields {
		if suffixes[f] {
			continue
		}
		kept = append(kept, f)
	}
	return strings.Join(kept, " ")
}

func websiteKey(c merge.CandidateCompany) string {
	if strings.TrimSpace(c.WebsiteDomain) != "" {
		return strings.ToLower(strings.TrimSpace(c.WebsiteDomain))
	}
	return ""
}
