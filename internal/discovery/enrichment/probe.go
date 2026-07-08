package enrichment

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type LivenessStatus string

const (
	LivenessAlive   LivenessStatus = "ALIVE"
	LivenessUnknown LivenessStatus = "UNKNOWN"
	LivenessDead    LivenessStatus = "DEAD"
)

// ProbeResult reports whether a company's website is alive and real.
type ProbeResult struct {
	Alive      bool           `json:"alive"`
	Liveness   LivenessStatus `json:"liveness"`
	FinalURL   string         `json:"final_url"`
	StatusCode int            `json:"status_code"`
	Reason     string         `json:"reason"` // machine-readable when not alive
}

// Prober checks website liveness. Seam interface for tests.
type Prober interface {
	Probe(ctx context.Context, websiteURL string) ProbeResult
}

// HTTPProber is the production Prober.
type HTTPProber struct {
	Client *http.Client
}

// NewHTTPProber creates an HTTPProber with the given timeout.
func NewHTTPProber(timeout time.Duration) *HTTPProber {
	return &HTTPProber{Client: &http.Client{Timeout: timeout}}
}

// deadMarkers are phrases that identify permanently closed or parked domains.
var deadMarkers = map[string]string{
	"this domain is for sale":     "parked_domain",
	"buy this domain":             "parked_domain",
	"domain is parked":            "parked_domain",
	"parked free, courtesy of":    "parked_domain",
	"permanently closed":          "permanently_closed",
	"business closed":             "permanently_closed",
	"company no longer operating": "permanently_closed",
	"officially dissolved":        "permanently_closed",
	"company no longer exists":    "permanently_closed",
}

// unknownMarkers are phrases that indicate temporary challenges or maintenance placeholders.
var unknownMarkers = map[string]string{
	"cloudflare challenge":  "cloudflare",
	"under maintenance":     "maintenance",
	"scheduled maintenance": "maintenance",
	"down for maintenance":  "maintenance",
	"be back soon":          "maintenance",
	"coming soon":           "coming_soon",
}

// Probe fetches the website root and classifies liveness.
func (p *HTTPProber) Probe(ctx context.Context, websiteURL string) ProbeResult {
	u := strings.TrimSpace(websiteURL)
	if u == "" {
		return ProbeResult{Alive: false, Liveness: LivenessUnknown, Reason: "no_website"}
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "https://" + u
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ProbeResult{Alive: false, Liveness: LivenessUnknown, Reason: "invalid_url"}
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; EnrichmentEngineBot/1.0)")

	resp, err := p.Client.Do(req)
	if err != nil {
		errStr := strings.ToLower(err.Error())
		if strings.Contains(errStr, "no such host") {
			return ProbeResult{
				Alive:    false,
				Liveness: LivenessDead,
				Reason:   "nxdomain",
			}
		}
		if strings.Contains(errStr, "timeout") || strings.Contains(errStr, "deadline exceeded") {
			return ProbeResult{
				Alive:    false,
				Liveness: LivenessUnknown,
				Reason:   "timeout",
			}
		}
		if strings.Contains(errStr, "certificate") || strings.Contains(errStr, "tls") || strings.Contains(errStr, "ssl") || strings.Contains(errStr, "handshake") {
			return ProbeResult{
				Alive:    false,
				Liveness: LivenessUnknown,
				Reason:   "ssl",
			}
		}
		return ProbeResult{
			Alive:    false,
			Liveness: LivenessUnknown,
			Reason:   "network_error",
		}
	}
	defer resp.Body.Close()

	isCF := strings.Contains(strings.ToLower(resp.Header.Get("Server")), "cloudflare")
	if isCF {
		return ProbeResult{
			Alive:      false,
			Liveness:   LivenessUnknown,
			StatusCode: resp.StatusCode,
			FinalURL:   resp.Request.URL.String(),
			Reason:     "cloudflare",
		}
	}

	if resp.StatusCode >= 400 {
		liveness := LivenessUnknown
		reason := fmt.Sprintf("http_%d", resp.StatusCode)
		if resp.StatusCode == 429 {
			reason = "rate_limit"
		} else if resp.StatusCode >= 500 {
			reason = "temporary_5xx"
		}
		return ProbeResult{
			Alive:      false,
			Liveness:   liveness,
			StatusCode: resp.StatusCode,
			FinalURL:   resp.Request.URL.String(),
			Reason:     reason,
		}
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	lower := strings.ToLower(string(body))

	for marker, reason := range deadMarkers {
		if strings.Contains(lower, marker) {
			return ProbeResult{
				Alive:      false,
				Liveness:   LivenessDead,
				StatusCode: resp.StatusCode,
				FinalURL:   resp.Request.URL.String(),
				Reason:     reason,
			}
		}
	}

	for marker, reason := range unknownMarkers {
		if strings.Contains(lower, marker) {
			return ProbeResult{
				Alive:      false,
				Liveness:   LivenessUnknown,
				StatusCode: resp.StatusCode,
				FinalURL:   resp.Request.URL.String(),
				Reason:     reason,
			}
		}
	}

	if len(strings.TrimSpace(lower)) < 200 {
		return ProbeResult{
			Alive:      false,
			Liveness:   LivenessUnknown,
			StatusCode: resp.StatusCode,
			FinalURL:   resp.Request.URL.String(),
			Reason:     "empty_page",
		}
	}

	return ProbeResult{
		Alive:      true,
		Liveness:   LivenessAlive,
		StatusCode: resp.StatusCode,
		FinalURL:   resp.Request.URL.String(),
		Reason:     "alive",
	}
}
