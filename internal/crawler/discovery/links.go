package discovery

import (
	"net"
	"net/url"
	"sort"
	"strings"
)

// normalizeURL returns the canonical form of a raw URL string, resolved
// against the given base URL. Returns an error if the URL cannot be parsed.
//
// Normalization steps (applied in order):
//  1. Parse and resolve against base
//  2. Lowercase scheme and host
//  3. Remove fragment (#...)
//  4. Strip blocked query parameters (tracking params)
//  5. Sort remaining query parameters alphabetically
//  6. Canonicalize trailing slash
func normalizeURL(rawURL string, base *url.URL, blockedParams []string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}

	// Resolve relative URLs against base
	resolved := base.ResolveReference(parsed)

	// Lowercase scheme and host
	resolved.Scheme = strings.ToLower(resolved.Scheme)
	resolved.Host = strings.ToLower(resolved.Host)

	// Remove fragment
	resolved.Fragment = ""

	// Strip blocked query params
	if resolved.RawQuery != "" {
		q := resolved.Query()
		for _, param := range blockedParams {
			q.Del(param)
		}
		// Sort remaining params for canonical ordering
		resolved.RawQuery = sortedQuery(q)
	}

	// Canonicalize trailing slash:
	// - Root path stays as "/"
	// - Non-root paths: remove trailing slash
	if resolved.Path != "/" {
		resolved.Path = strings.TrimRight(resolved.Path, "/")
	}
	if resolved.Path == "" {
		resolved.Path = "/"
	}

	return resolved.String(), nil
}

// sortedQuery serializes url.Values with keys in sorted order, producing a
// deterministic query string regardless of the original parameter order.
func sortedQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var sb strings.Builder
	first := true
	for _, k := range keys {
		for _, v := range q[k] {
			if !first {
				sb.WriteByte('&')
			}
			sb.WriteString(url.QueryEscape(k))
			sb.WriteByte('=')
			sb.WriteString(url.QueryEscape(v))
			first = false
		}
	}
	return sb.String()
}

// getRegisteredDomain extracts the base registered domain (e.g. "usekairo.in"
// from "app.usekairo.in" or "company.co.uk" from "www.company.co.uk").
func getRegisteredDomain(host string) string {
	host = strings.ToLower(host)
	// Strip port if present
	if idx := strings.LastIndex(host, ":"); idx >= 0 {
		host = host[:idx]
	}

	// If it's a raw IP address, return it as-is
	if ip := net.ParseIP(host); ip != nil {
		return host
	}

	parts := strings.Split(host, ".")
	n := len(parts)
	if n <= 2 {
		return host
	}

	// List of common double-segment public suffixes (ccTLD second level domains)
	// e.g. co.uk, com.au, co.in, org.in, net.in
	ccTLDSuffixes := map[string]bool{
		"co.uk":   true,
		"org.uk":  true,
		"me.uk":   true,
		"ltd.uk":  true,
		"plc.uk":  true,
		"com.au":  true,
		"net.au":  true,
		"org.au":  true,
		"co.in":   true,
		"net.in":  true,
		"org.in":  true,
		"gen.in":  true,
		"firm.in": true,
		"ind.in":  true,
		"com.br":  true,
		"co.jp":   true,
		"or.jp":   true,
		"ne.jp":   true,
		"com.sg":  true,
		"org.sg":  true,
		"com.my":  true,
		"co.za":   true,
		"org.za":  true,
	}

	// Check the last two parts
	lastTwo := parts[n-2] + "." + parts[n-1]
	if ccTLDSuffixes[lastTwo] {
		if n >= 3 {
			return parts[n-3] + "." + lastTwo
		}
	}

	// Default: return last two parts
	return lastTwo
}

// isSameDomain returns true if the target URL is on the same registered
// domain as the base URL, allowing subdomain crawling.
func isSameDomain(target *url.URL, base *url.URL) bool {
	return getRegisteredDomain(target.Host) == getRegisteredDomain(base.Host)
}

// extractLinks returns all href values from anchor tags in the given HTML.
// It does not filter or normalize - that is the Discoverer's responsibility.
func extractLinks(doc interface {
	Find(string) interface {
		Each(func(int, interface{ AttrOr(string, string) string }))
	}
}) []string {
	// This signature is illustrative; the actual implementation uses goquery.
	// The real implementation is in discoverer.go using *goquery.Document.
	return nil
}
