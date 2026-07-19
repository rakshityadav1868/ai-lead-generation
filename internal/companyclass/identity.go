package companyclass

import (
	"net/url"
	"regexp"
	"strings"
)

var legalSuffixes = regexp.MustCompile(`(?i)\b(inc|incorporated|llc|ltd|limited|corp|corporation|co|gmbh|plc|pty|sa|bv|ag|kk)\b\.?`)
var nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)

// ResolveID picks a stable company_id from platform URL, domain, or name.
// Order: platform company id → primary domain → normalised name.
func ResolveID(sourceURL, domain, name string) string {
	if id := platformCompanyID(sourceURL); id != "" {
		return "plat:" + id
	}
	if d := NormalizeDomain(domain); d != "" {
		return "dom:" + d
	}
	// Fall back to domain extracted from source URL host.
	if d := domainFromURL(sourceURL); d != "" && !strings.Contains(d, "linkedin.com") {
		return "dom:" + d
	}
	if n := NormalizeName(name); n != "" {
		return "name:" + n
	}
	return ""
}

// platformCompanyID extracts LinkedIn (or similar) numeric company id from URL.
// e.g. https://www.linkedin.com/company/123456 → 123456
// or /company/acme-iq → acme-iq (slug still better than bare name).
func platformCompanyID(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return ""
	}
	// linkedin.com/company/{id-or-slug}
	const marker = "linkedin.com/company/"
	if i := strings.Index(raw, marker); i >= 0 {
		rest := raw[i+len(marker):]
		if j := strings.IndexAny(rest, "/?#"); j >= 0 {
			rest = rest[:j]
		}
		rest = strings.Trim(rest, "/")
		if rest != "" && rest != "company" {
			return rest
		}
	}
	return ""
}

// junkDomains are link shorteners / trackers that are never a company homepage.
// Scraping them yields CSS / wrong-product about text (Kula → hubs.ly → HubSpot).
// ResolveScrapableDomain follows redirects from these hosts to the real site
// before FetchAboutFromDomain scrapes.
var junkDomains = map[string]bool{
	"hubs.ly": true, "hs-sites.com": true, "hubspot.com": true,
	"bit.ly": true, "t.co": true, "goo.gl": true, "ow.ly": true,
	"tinyurl.com": true, "buff.ly": true, "lnkd.in": true,
	"rebrand.ly": true, "cutt.ly": true, "rb.gy": true,
	"linktr.ee": true, "bio.link": true,
	"plm.to": true, // brand shortener → resolve then scrape final host
}

// IsJunkDomain reports domains that must never be used for company id / about fetch.
func IsJunkDomain(host string) bool {
	host = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "www.")
	if host == "" {
		return true
	}
	if junkDomains[host] {
		return true
	}
	// Subdomains of known shorteners / HubSpot portals.
	for _, suf := range []string{".hubs.ly", ".hs-sites.com", ".hubspot.com", ".bit.ly"} {
		if strings.HasSuffix(host, suf) {
			return true
		}
	}
	return false
}

// NormalizeDomain strips protocol, www, path, port.
// Returns empty for link shorteners and LinkedIn so we fall back to name id.
func NormalizeDomain(raw string) string {
	raw = strings.TrimSpace(strings.ToLower(raw))
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if host == "" || strings.Contains(host, "linkedin.com") || IsJunkDomain(host) {
		return ""
	}
	return host
}

func domainFromURL(raw string) string {
	return NormalizeDomain(raw)
}

// NormalizeName lowercases, strips punctuation and legal suffixes.
func NormalizeName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	s = legalSuffixes.ReplaceAllString(s, " ")
	s = nonAlnum.ReplaceAllString(s, " ")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

// EmployeeBandFromCount maps headcount to enum bands.
func EmployeeBandFromCount(n int) string {
	switch {
	case n <= 0:
		return ""
	case n <= 10:
		return Emp1_10
	case n <= 50:
		return Emp11_50
	case n <= 200:
		return Emp51_200
	case n <= 1000:
		return Emp201_1000
	default:
		return Emp1000Plus
	}
}

// EmployeeBandFromLabel maps Clay-style size strings.
func EmployeeBandFromLabel(label string) string {
	low := strings.ToLower(strings.TrimSpace(label))
	switch {
	case low == "" || low == "unknown":
		return ""
	case strings.Contains(low, "10,001") || strings.Contains(low, "10001") || strings.HasSuffix(low, "+"):
		if strings.Contains(low, "501") || strings.Contains(low, "1,001") || strings.Contains(low, "5,001") {
			// 501-1,000 etc handled below
		}
	}
	// Clay bands
	if strings.Contains(low, "10,001") || strings.Contains(low, "10001+") {
		return Emp1000Plus
	}
	if strings.Contains(low, "1,001") || strings.Contains(low, "5,001") || strings.Contains(low, "1001") {
		return Emp1000Plus
	}
	if strings.Contains(low, "501") {
		return Emp201_1000
	}
	if strings.Contains(low, "201") {
		return Emp201_1000
	}
	if strings.Contains(low, "51") || strings.Contains(low, "51-200") {
		return Emp51_200
	}
	if strings.Contains(low, "11-50") || strings.Contains(low, "11–50") {
		return Emp11_50
	}
	if low == "1" || strings.Contains(low, "2-10") || strings.Contains(low, "1-10") {
		return Emp1_10
	}
	return ""
}
