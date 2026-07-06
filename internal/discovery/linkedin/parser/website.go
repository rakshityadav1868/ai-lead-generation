package parser

import (
	"net/url"
	"strings"
)

// DomainOf returns the registrable host of a website URL, lowercased and with a
// leading "www." stripped. It never fabricates a value: an unparseable or empty
// input yields "".
func DomainOf(website string) string {
	w := strings.TrimSpace(website)
	if w == "" {
		return ""
	}
	if !strings.HasPrefix(w, "http://") && !strings.HasPrefix(w, "https://") {
		w = "https://" + w
	}
	u, err := url.Parse(w)
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.ToLower(u.Host)
	if i := strings.Index(host, ":"); i >= 0 {
		host = host[:i] // strip port
	}
	return strings.TrimPrefix(host, "www.")
}

// shortenerHosts are URL-shortener / redirector domains whose links must be
// resolved to their final destination before being stored as a canonical
// website. A shortened URL is never a canonical website.
var shortenerHosts = map[string]bool{
	"bit.ly":      true,
	"lnkd.in":     true,
	"t.co":        true,
	"tinyurl.com": true,
	"ow.ly":       true,
	"buff.ly":     true,
	"rebrand.ly":  true,
	"cutt.ly":     true,
	"is.gd":       true,
	"goo.gl":      true,
	"trib.al":     true,
	"shorturl.at": true,
}

// IsShortenedURL reports whether website points at a known URL shortener /
// redirector and therefore must be resolved before storage.
func IsShortenedURL(website string) bool {
	return shortenerHosts[DomainOf(website)]
}

// RedirectResolver resolves a URL to its final destination after following
// redirects. Implementations perform network I/O; the parser stays pure and
// depends only on this seam so it is testable without a network.
type RedirectResolver interface {
	Resolve(rawURL string) (finalURL string, err error)
}

// ResolveWebsite normalizes a website for canonical storage. When the URL is a
// known shortener and a resolver is supplied, it follows the redirect to the
// final destination. It returns the canonical website and its domain. On any
// resolution failure it falls back to the normalized original (never storing a
// shortened URL's domain as canonical when resolution is possible, but also
// never dropping a usable URL).
func ResolveWebsite(website string, resolver RedirectResolver) (finalURL, domain string) {
	w := cleanWebsite(website)
	if w == "" {
		return "", ""
	}
	if IsShortenedURL(w) && resolver != nil {
		if resolved, err := resolver.Resolve(w); err == nil && strings.TrimSpace(resolved) != "" {
			w = cleanWebsite(resolved)
		}
	}
	return w, DomainOf(w)
}
