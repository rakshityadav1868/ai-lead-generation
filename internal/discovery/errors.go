package discovery

import (
	"context"
	"strings"
)

// ErrorClass indicates whether an error is recoverable (retry) or permanent (fail).
type ErrorClass int

const (
	// Recoverable means the company should be moved to the retry queue.
	// Causes: rate limit, budget exhaustion, browser crash, context cancel, network, timeout.
	Recoverable ErrorClass = iota

	// Permanent means the company should be marked as permanently failed.
	// Causes: 404 / deleted company, invalid LinkedIn URL, malformed profile, unsupported page.
	Permanent
)

// permanentErrSignals are lower-case substrings that indicate a permanent error.
var permanentErrSignals = []string{
	"not found",
	"profile_not_found",
	"company_deleted",
	"page not found",
	"this page doesn't exist",
	"the linkedin page you requested does not exist",
	"invalid linkedin url",
	"unsupported page",
	"malformed profile",
	"404",
}

// permanentHTMLSignals are lower-case HTML fragments that indicate the company/page is gone.
var permanentHTMLSignals = []string{
	"this linkedin page isn't available",
	"this page doesn't exist",
	"the linkedin company page you are looking for cannot be found",
	"page not found",
	"404 - page not found",
}

// recoverableErrSignals are lower-case substrings that always indicate a recoverable error,
// checked before the permanent list so they take precedence.
var recoverableErrSignals = []string{
	"safety_scheduler",
	"insufficient risk budget",
	"account health",
	"rate_limited",
	"captcha",
	"authwall",
	"access denied",
	"access_denied",
	"blocked page detected",
	"1015",
	"429",
	"403",
	"err_http_response_code_failure",
	"channel is closed",
	"lost connection",
	"invalid target",
	"connection reset",
	"context canceled",
	"context deadline exceeded",
	"connection refused",
	"connection timed out",
	"no such host",
	"network unreachable",
	"timeout",
	"temporary failure",
	"i/o timeout",
	"eof",
}

// classifyError returns Recoverable or Permanent for the given error and optional HTML body.
// The default for unknown errors is Recoverable to avoid permanently losing companies.
func classifyError(err error, html string) ErrorClass {
	if err == nil {
		return Recoverable
	}

	// context.Canceled / context.DeadlineExceeded are always recoverable.
	if err == context.Canceled || err == context.DeadlineExceeded {
		return Recoverable
	}

	errStr := strings.ToLower(err.Error())

	// Check recoverable signals first — they take precedence.
	for _, sig := range recoverableErrSignals {
		if strings.Contains(errStr, sig) {
			return Recoverable
		}
	}

	// Check permanent signals in the error message.
	for _, sig := range permanentErrSignals {
		if strings.Contains(errStr, sig) {
			return Permanent
		}
	}

	// Check permanent signals in the HTML body.
	if html != "" {
		htmlLower := strings.ToLower(html)
		for _, sig := range permanentHTMLSignals {
			if strings.Contains(htmlLower, sig) {
				return Permanent
			}
		}
	}

	// Unknown errors default to Recoverable to avoid silent data loss.
	return Recoverable
}

// isBudgetExhaustion returns true when the error came from the safety scheduler
// reporting an insufficient risk budget.
func isBudgetExhaustion(err error) bool {
	if err == nil {
		return false
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "safety_scheduler") &&
		(strings.Contains(s, "insufficient risk budget") || strings.Contains(s, "account health"))
}
