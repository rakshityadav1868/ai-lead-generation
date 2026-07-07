package quality

import (
	"fmt"
	"sort"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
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

type ValidationReport struct {
	Passed  bool
	Errors  []string
}

func ValidateGraphBeforeExport(g *graph.KnowledgeGraph) ValidationReport {
	var errors []string

	// Verify nodes
	compNodes := g.GetNodesByType(graph.NodeTypeCandidateCompany)
	for _, n := range compNodes {
		// 1. Canonical Name and LinkedIn URL
		if strings.TrimSpace(n.CanonicalName) == "" {
			errors = append(errors, fmt.Sprintf("Node %s has empty canonical name", n.ID))
		}
		if strings.TrimSpace(n.Value) == "" || !strings.Contains(n.Value, "linkedin.com") {
			errors = append(errors, fmt.Sprintf("Node %s has missing or invalid LinkedIn URL: %q", n.ID, n.Value))
		}

		// 2. Every company must have evidence
		// Find hasEvidence edges
		hasEv := false
		for _, rel := range g.Relationships {
			if rel.SourceID == n.ID && rel.Type == graph.RelTypeHasEvidence {
				hasEv = true
				break
			}
		}
		if !hasEv {
			errors = append(errors, fmt.Sprintf("Company Node %s has no evidence links", n.ID))
		}

		// 3. Every field references evidence (provenance check)
		requiredFields := []string{"name", "website", "employees", "industry", "description"}
		for _, f := range requiredFields {
			val := n.Properties[f]
			if val != "" && val != "unknown" && val != "n/a" {
				provKey := f + "_provenance"
				provJSON := n.Properties[provKey]
				if provJSON == "" {
					errors = append(errors, fmt.Sprintf("Company Node %s field %s is populated but has no provenance metadata", n.ID, f))
				}
			}
		}

		// 4. Source count check
		if n.SourceCount <= 0 {
			errors = append(errors, fmt.Sprintf("Company Node %s has non-positive SourceCount: %d", n.ID, n.SourceCount))
		}

		// 5. Confidence checks
		if n.Confidence < 0 || n.Confidence > 100 {
			errors = append(errors, fmt.Sprintf("Company Node %s has invalid confidence: %d", n.ID, n.Confidence))
		}
	}

	// Verify evidence nodes
	evNodes := g.GetNodesByType(graph.NodeTypeEvidence)
	referencedEvs := make(map[string]bool)

	for _, n := range evNodes {
		// Verify URL, domain, timestamp
		url := n.Properties["url"]
		domain := n.Properties["domain"]
		ts := n.Properties["timestamp"]
		tier := n.Properties["source_tier"]

		if url == "" {
			errors = append(errors, fmt.Sprintf("Evidence Node %s has empty URL", n.ID))
		}
		if domain == "" {
			errors = append(errors, fmt.Sprintf("Evidence Node %s has empty domain", n.ID))
		}
		if ts == "" {
			errors = append(errors, fmt.Sprintf("Evidence Node %s has empty timestamp", n.ID))
		}
		if tier == "" {
			errors = append(errors, fmt.Sprintf("Evidence Node %s has empty source tier", n.ID))
		}

		// Verify deterministic ID
		if !strings.HasPrefix(n.ID, "ev_") {
			errors = append(errors, fmt.Sprintf("Evidence Node %s does not have deterministic ev_ prefix", n.ID))
		}

		// Confidence check
		if n.Confidence < 0 || n.Confidence > 100 {
			errors = append(errors, fmt.Sprintf("Evidence Node %s has invalid confidence: %d", n.ID, n.Confidence))
		}
	}

	// Verify relationships and map references
	for _, rel := range g.Relationships {
		src := g.GetNode(rel.SourceID)
		tgt := g.GetNode(rel.TargetID)

		if src == nil {
			errors = append(errors, fmt.Sprintf("Relationship %s has missing source node ID: %s", rel.ID, rel.SourceID))
			continue
		}
		if tgt == nil {
			errors = append(errors, fmt.Sprintf("Relationship %s has missing target node ID: %s", rel.ID, rel.TargetID))
			continue
		}

		if rel.Type == graph.RelTypeHasEvidence && tgt.Type == graph.NodeTypeEvidence {
			referencedEvs[tgt.ID] = true
		}
		if rel.Type == graph.RelTypeShowsBuyingSignal && tgt.Type == graph.NodeTypeDiscoverySignal {
			// Every signal must reference evidence
			if len(rel.EvidenceIDs) == 0 {
				errors = append(errors, fmt.Sprintf("Relationship %s to signal %s has no evidence links", rel.ID, tgt.ID))
			}
			for _, evID := range rel.EvidenceIDs {
				if g.GetNode(evID) == nil {
					errors = append(errors, fmt.Sprintf("Relationship %s references nonexistent evidence ID: %s", rel.ID, evID))
				}
				referencedEvs[evID] = true
			}
		}
	}

	// Check for orphans
	for _, n := range evNodes {
		if !referencedEvs[n.ID] {
			errors = append(errors, fmt.Sprintf("Orphan Evidence Node %s is not linked to any company or signal", n.ID))
		}
	}

	// Check for duplicates
	nodeSeen := make(map[string]bool)
	for id := range g.Nodes {
		if nodeSeen[id] {
			errors = append(errors, fmt.Sprintf("Duplicate Node ID detected: %s", id))
		}
		nodeSeen[id] = true
	}

	return ValidationReport{
		Passed: len(errors) == 0,
		Errors: errors,
	}
}
