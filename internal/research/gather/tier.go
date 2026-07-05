// Package gather executes planned research tasks and produces tiered
// EvidenceRecords. It never fetches or searches anything that is not a
// planned task.
package gather

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/market/evidence"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// TierFor classifies an evidence URL into a quality tier relative to the
// candidate company's own domain.
//
//	Tier 1 — the company's own website (incl. docs/pricing/careers subdomains) and LinkedIn
//	Tier 2 — GitHub, blogs, press releases
//	Tier 3 — investor DBs, news, Reddit, review sites, everything else
func TierFor(companyDomain, rawURL string) research.Tier {
	host := hostOf(rawURL)
	if host == "" {
		return research.Tier3
	}

	companyDomain = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(companyDomain), "www."))
	if companyDomain != "" && (host == companyDomain || strings.HasSuffix(host, "."+companyDomain)) {
		return research.Tier1
	}
	if host == "linkedin.com" || strings.HasSuffix(host, ".linkedin.com") {
		return research.Tier1
	}

	switch {
	case host == "github.com" || strings.HasSuffix(host, ".github.io"):
		return research.Tier2
	case strings.HasPrefix(host, "blog.") || host == "medium.com" || strings.HasSuffix(host, ".medium.com") || strings.HasSuffix(host, ".substack.com"):
		return research.Tier2
	case host == "prnewswire.com" || host == "businesswire.com" || host == "globenewswire.com":
		return research.Tier2
	}
	return research.Tier3
}

func hostOf(rawURL string) string {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		// Tolerate bare domains like "example.com/pricing".
		u, err = url.Parse("https://" + strings.TrimSpace(rawURL))
		if err != nil || u.Host == "" {
			return ""
		}
	}
	return strings.ToLower(strings.TrimPrefix(u.Host, "www."))
}

// NewEvidenceRecord builds a canonical, content-hashed, tiered evidence record.
func NewEvidenceRecord(companyDomain, taskID, pageURL, title, snippet, markdown string, retrieved research.EvidenceRecord) research.EvidenceRecord {
	rec := retrieved
	rec.URL = pageURL
	rec.Domain = hostOf(pageURL)
	rec.Title = title
	rec.Snippet = snippet
	rec.Markdown = markdown
	rec.SourceType = evidence.InferSourceType(pageURL)
	rec.Tier = TierFor(companyDomain, pageURL)
	rec.TaskID = taskID
	rec.ContentHash = HashContent(markdown + "|" + snippet)
	rec.ID = "ev_" + HashContent(pageURL)[:16]
	return rec
}

// HashContent returns the hex SHA-256 of s.
func HashContent(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}
