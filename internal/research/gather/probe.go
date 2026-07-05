package gather

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ProbeResult reports whether a company's website is alive and real.
type ProbeResult struct {
	Alive      bool   `json:"alive"`
	FinalURL   string `json:"final_url"`
	StatusCode int    `json:"status_code"`
	Reason     string `json:"reason"` // machine-readable when not alive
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

// parkedMarkers are phrases that identify parked / for-sale / placeholder domains.
var parkedMarkers = []string{
	"this domain is for sale",
	"buy this domain",
	"domain is parked",
	"parked free, courtesy of",
	"this site can't be reached",
	"coming soon", // only fatal together with a near-empty body; checked below
}

// Probe fetches the website root and classifies liveness.
func (p *HTTPProber) Probe(ctx context.Context, websiteURL string) ProbeResult {
	u := strings.TrimSpace(websiteURL)
	if u == "" {
		return ProbeResult{Alive: false, Reason: "no_website"}
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "https://" + u
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return ProbeResult{Alive: false, Reason: "invalid_url"}
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; ResearchEngineBot/1.0)")

	resp, err := p.Client.Do(req)
	if err != nil {
		return ProbeResult{Alive: false, Reason: "unreachable"}
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		return ProbeResult{Alive: false, StatusCode: resp.StatusCode, FinalURL: resp.Request.URL.String(), Reason: fmt.Sprintf("http_%d", resp.StatusCode)}
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	lower := strings.ToLower(string(body))
	for _, marker := range parkedMarkers {
		if strings.Contains(lower, marker) {
			if marker == "coming soon" && len(lower) > 4096 {
				continue // real sites may mention "coming soon"; only tiny pages are parked
			}
			return ProbeResult{Alive: false, StatusCode: resp.StatusCode, FinalURL: resp.Request.URL.String(), Reason: "parked_domain"}
		}
	}
	if len(strings.TrimSpace(lower)) < 200 {
		return ProbeResult{Alive: false, StatusCode: resp.StatusCode, FinalURL: resp.Request.URL.String(), Reason: "empty_page"}
	}

	return ProbeResult{Alive: true, StatusCode: resp.StatusCode, FinalURL: resp.Request.URL.String()}
}
