package discovery

import (
	"strings"
)

func detectRateLimit(err error, html string) (bool, string) {
	if err != nil {
		errStr := strings.ToLower(err.Error())
		if strings.Contains(errStr, "1015") ||
			strings.Contains(errStr, "429") ||
			strings.Contains(errStr, "403") ||
			strings.Contains(errStr, "err_http_response_code_failure") ||
			strings.Contains(errStr, "access denied") ||
			strings.Contains(errStr, "access_denied") ||
			strings.Contains(errStr, "captcha") ||
			strings.Contains(errStr, "authwall") ||
			strings.Contains(errStr, "blocked page detected") {
			return true, "navigation_error: " + errStr
		}
	}

	htmlLower := strings.ToLower(html)
	if strings.Contains(htmlLower, "verify you're human") ||
		strings.Contains(htmlLower, "security check") ||
		strings.Contains(htmlLower, "cloudflare") && strings.Contains(htmlLower, "1015") ||
		strings.Contains(htmlLower, "temporary access denied") ||
		strings.Contains(htmlLower, "please try again later") ||
		strings.Contains(htmlLower, "throttling") ||
		strings.Contains(htmlLower, "too many requests") {
		return true, "rate_limited_html"
	}

	return false, ""
}
