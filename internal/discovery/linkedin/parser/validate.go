package parser

import "strings"

// blockSignature maps a lowercased HTML substring to the ParseErrorCode it
// indicates. Order matters only for reporting; any single hit rejects the page.
type blockSignature struct {
	needle string
	code   ParseErrorCode
}

// blockSignatures are interstitial / anti-bot page fingerprints. A page that
// matches any of these is NOT a real company profile and must never become a
// candidate company.
var blockSignatures = []blockSignature{
	// Rate limiting (LinkedIn surfaces Cloudflare error 1015).
	{"error code 1015", ErrRateLimited},
	{"you are being rate limited", ErrRateLimited},
	{"429 too many requests", ErrRateLimited},

	// Cloudflare interstitials.
	{"cf-browser-verification", ErrCloudflare},
	{"attention required! | cloudflare", ErrCloudflare},
	{"checking if the site connection is secure", ErrCloudflare},

	// CAPTCHA / challenge.
	{"g-recaptcha", ErrCaptcha},
	{"h-captcha", ErrCaptcha},
	{"hcaptcha", ErrCaptcha},
	{"recaptcha", ErrCaptcha},
	{"px-captcha", ErrCaptcha},

	// Human verification.
	{"let's do a quick security check", ErrHumanVerify},
	{"security verification", ErrHumanVerify},
	{"verify you are a human", ErrHumanVerify},
	{"please verify you are a human", ErrHumanVerify},

	// Access denied.
	{"access to this page has been denied", ErrAccessDenied},
	{"access denied", ErrAccessDenied},

	// Login / auth wall.
	{"authwall", ErrLoginWall},
	{"join linkedin to see", ErrLoginWall},
	{"sign in to see who you already know", ErrLoginWall},
	{"please log in or sign up to continue", ErrLoginWall},
}

// detectBlockedPage scans the raw HTML for an interstitial/anti-bot fingerprint.
// It returns the matched code and true on the first hit. Empty documents are
// reported as ErrEmptyDocument.
func detectBlockedPage(rawHTML string) (ParseErrorCode, bool) {
	trimmed := strings.TrimSpace(rawHTML)
	if len(trimmed) < 200 { // real LinkedIn company HTML is tens of KB
		return ErrEmptyDocument, true
	}
	lower := strings.ToLower(rawHTML)

	// A logged-in company profile embeds the org schema; if a login/authwall
	// keyword appears but the org schema is also present, it is a real profile
	// with a background prompt — not a block. Guard the auth-wall check.
	hasOrgSchema := strings.Contains(lower, "organization.company") ||
		strings.Contains(lower, `"companypageurl"`) ||
		strings.Contains(lower, "voyager.organization") ||
		strings.Contains(lower, "org-top-card")

	for _, sig := range blockSignatures {
		if !strings.Contains(lower, sig.needle) {
			continue
		}
		if sig.code == ErrLoginWall && hasOrgSchema {
			continue // real profile that merely renders a sign-in nudge
		}
		return sig.code, true
	}
	return "", false
}

// placeholderNames are non-company titles LinkedIn (or an interstitial) can
// leave in the <title>/name slot. A parsed name matching any of these is
// rejected — it is not a real company.
var placeholderNames = map[string]bool{
	"":                      true,
	"linkedin":              true,
	"access denied":         true,
	"sign up":               true,
	"log in":                true,
	"log in or sign up":     true,
	"join linkedin":         true,
	"page not found":        true,
	"404":                   true,
	"unknown":               true,
	"n/a":                   true,
	"post | linkedin":       true,
	"overview":              true,
	"security verification": true,
}

// validateName returns a ParseErrorCode when the parsed name is empty or a
// known placeholder, else ("", false).
func validateName(name string) (ParseErrorCode, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	if n == "" {
		return ErrEmptyName, true
	}
	if placeholderNames[n] {
		return ErrPlaceholderName, true
	}
	return "", false
}
