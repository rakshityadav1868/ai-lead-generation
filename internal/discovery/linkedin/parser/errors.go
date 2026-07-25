package parser

import "fmt"

// ParseErrorCode is a machine-readable reason a page was rejected before any
// candidate_company could be created. Callers switch on the code to decide
// whether to retry, re-auth, drop the URL, or route it elsewhere.
type ParseErrorCode string

const (
	// ErrNotCompanyLike - the URL classified as a non-company kind (person,
	// post, group, school-tab, etc.). Never becomes a candidate company.
	ErrNotCompanyLike ParseErrorCode = "not_company_like"

	// Blocked / interstitial pages - the HTML is not a real company profile.
	ErrLoginWall          ParseErrorCode = "login_wall"
	ErrAccessDenied       ParseErrorCode = "access_denied"
	ErrCloudflare         ParseErrorCode = "cloudflare"
	ErrRateLimited        ParseErrorCode = "rate_limited" // LinkedIn error 1015 / 429
	ErrCaptcha            ParseErrorCode = "captcha"
	ErrHumanVerify        ParseErrorCode = "human_verification"
	ErrEmptyDocument      ParseErrorCode = "empty_document"
	ErrAccountRestriction ParseErrorCode = "account_restricted"
	ErrEmptyCompanyPage   ParseErrorCode = "empty_company_page"
	ErrUnexpectedRedirect ParseErrorCode = "unexpected_redirect"

	// Content present but not a valid company record.
	ErrEmptyName       ParseErrorCode = "empty_name"
	ErrPlaceholderName ParseErrorCode = "placeholder_name"
	ErrMissingOrgID    ParseErrorCode = "missing_org_id"
)

// ParseError is a typed parser rejection. It never carries a partially-built
// company: a page that fails validation produces an error, not a candidate.
type ParseError struct {
	Code   ParseErrorCode
	URL    string
	Detail string
}

func (e *ParseError) Error() string {
	if e.Detail != "" {
		return fmt.Sprintf("parser: %s (%s): %s", e.Code, e.URL, e.Detail)
	}
	return fmt.Sprintf("parser: %s (%s)", e.Code, e.URL)
}

// Code returns the ParseErrorCode of err, or "" if err is not a *ParseError.
func Code(err error) ParseErrorCode {
	if pe, ok := err.(*ParseError); ok {
		return pe.Code
	}
	return ""
}

// IsParseError reports whether err is a *ParseError.
func IsParseError(err error) bool {
	_, ok := err.(*ParseError)
	return ok
}

func newParseError(code ParseErrorCode, url, detail string) *ParseError {
	return &ParseError{Code: code, URL: url, Detail: detail}
}
