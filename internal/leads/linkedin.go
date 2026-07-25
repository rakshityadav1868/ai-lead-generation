package leads

import (
	"net/url"
	"strings"
	"unicode"
)

// NormalizeLinkedInProfileURL returns a canonical https://www.linkedin.com/in/{slug}/
// form, or "" if not a plausible person profile URL.
func NormalizeLinkedInProfileURL(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	// Fix common provider junk.
	raw = strings.ReplaceAll(raw, " ", "")
	if strings.HasPrefix(strings.ToLower(raw), "linkedin.com/") {
		raw = "https://www." + raw
	}
	if strings.HasPrefix(strings.ToLower(raw), "www.linkedin.com/") {
		raw = "https://" + raw
	}
	slug := linkedInPublicID(raw)
	if slug == "" {
		return ""
	}
	// Reject company pages mistaken as people.
	low := strings.ToLower(raw)
	if strings.Contains(low, "/company/") || strings.Contains(low, "/school/") {
		return ""
	}
	return "https://www.linkedin.com/in/" + strings.ToLower(slug) + "/"
}

// ValidLinkedInProfileURL is true when URL is a usable /in/ profile link.
func ValidLinkedInProfileURL(raw string) bool {
	return NormalizeLinkedInProfileURL(raw) != ""
}

// LinkedInIdentityKey is stable across vanity renames that keep LinkedIn's
// trailing id (e.g. femi-i-b48404156 vs oluwafemi-ipinlaiye-b48404156 → same key).
func LinkedInIdentityKey(raw string) string {
	slug := strings.ToLower(linkedInPublicID(raw))
	if slug == "" {
		if n := NormalizeLinkedInProfileURL(raw); n != "" {
			slug = strings.ToLower(linkedInPublicID(n))
		}
	}
	if slug == "" {
		return ""
	}
	// Prefer trailing member id when present (common LinkedIn vanity pattern).
	if id := linkedInTrailingMemberID(slug); id != "" {
		return "lid:" + id
	}
	return "slug:" + slug
}

// linkedInTrailingMemberID extracts the stable tail of a vanity slug when it
// looks like LinkedIn's auto id (alphanumeric, 6–14 chars, often hex-ish).
func linkedInTrailingMemberID(slug string) string {
	slug = strings.Trim(strings.ToLower(slug), "/")
	if slug == "" {
		return ""
	}
	// Decode %xx if any
	if u, err := url.PathUnescape(slug); err == nil {
		slug = u
	}
	parts := strings.Split(slug, "-")
	if len(parts) < 2 {
		return ""
	}
	last := parts[len(parts)-1]
	if len(last) < 6 || len(last) > 16 {
		return ""
	}
	// Must be alphanumeric; prefer mostly digits/hex tails (LinkedIn style).
	letters, digits := 0, 0
	for _, r := range last {
		if unicode.IsDigit(r) {
			digits++
		} else if (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') {
			digits++ // hex letter counts toward id-ish
		} else if unicode.IsLetter(r) {
			letters++
		} else {
			return ""
		}
	}
	// Real names as last token (e.g. "smith") have many letters; member ids are denser.
	if digits >= 4 && letters <= 4 {
		return last
	}
	// Pure alnum tails of length >= 8 that are not dictionary-ish short words
	if len(last) >= 8 && digits+letters == len(last) && digits >= 2 {
		return last
	}
	return ""
}

// LinkedInIdentityKeyForTest / NormalizeLinkedInProfileURLForTest — test hooks.
func LinkedInIdentityKeyForTest(u string) string         { return LinkedInIdentityKey(u) }
func NormalizeLinkedInProfileURLForTest(u string) string { return NormalizeLinkedInProfileURL(u) }

// PhotoURLFromLinkedIn returns a public avatar URL derived from a LinkedIn
// profile slug, or "" when the URL carries no slug.
//
// This replaces the Clay photo resolver, which also dug through Clay's own
// response shapes for an embedded image. Every caller passed a nil response, so
// only this slug path was ever exercised. The UI cascades to a ui-avatars
// monogram when unavatar rate-limits (429).
func PhotoURLFromLinkedIn(linkedinURL string) string {
	slug := linkedInPublicID(linkedinURL)
	if slug == "" {
		return ""
	}
	return "https://unavatar.io/linkedin/" + slug
}
