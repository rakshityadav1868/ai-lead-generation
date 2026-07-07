package discovery

import (
	"fmt"
	"testing"
)

// TestDetectRateLimitBlockedPageErrors verifies the soft-block errors the
// company collector emits (via navigator.ReportBlocked) are recognized, so the
// domain circuit breaker opens and workers pause instead of hammering LinkedIn.
func TestDetectRateLimitBlockedPageErrors(t *testing.T) {
	blockedErrs := []string{
		"blocked page detected: 1015",
		"blocked page detected: 429",
		"blocked page detected: captcha",
		"blocked page detected: authwall",
		"blocked page detected: access_denied",
		"company collector: blocked page (1015) at https://www.linkedin.com/company/x",
	}
	for _, msg := range blockedErrs {
		limited, _ := detectRateLimit(fmt.Errorf("%s", msg), "")
		if !limited {
			t.Errorf("detectRateLimit should flag %q as rate limited", msg)
		}
	}

	// Normal errors must not open the circuit.
	for _, msg := range []string{"context canceled", "navigate: timeout"} {
		limited, _ := detectRateLimit(fmt.Errorf("%s", msg), "")
		if limited {
			t.Errorf("detectRateLimit should NOT flag %q", msg)
		}
	}
}


