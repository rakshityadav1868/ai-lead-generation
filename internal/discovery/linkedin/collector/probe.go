package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/navigator"
)

// LinkedIn is an SPA: chromedp's Navigate returns on the load event, but the
// page hydrates asynchronously afterwards. Capturing HTML immediately yields an
// empty shell — the root cause of empty name/about/employee fields in the
// discovery graph. Both collectors therefore poll the live DOM until their
// content renders, and simultaneously watch for rate-limit / challenge / auth
// interstitials so blocked pages are never stored or parsed.

const renderWaitTimeout = 12 * time.Second
const renderPollInterval = 400 * time.Millisecond

// probeResult mirrors the JSON produced by the page probe.
type probeResult struct {
	Blocked  string `json:"blocked"`
	Rendered bool   `json:"rendered"`
	Name     string `json:"name"`
}

// probeJSFor builds the in-page probe. renderedExpr is a JS boolean expression
// evaluating on the live document (e.g. a querySelector check) that reports
// whether the expected content has rendered.
func probeJSFor(renderedExpr string) string {
	return `(function() {
	var title = (document.title || '');
	var bodyText = ((document.body && document.body.innerText) || '').slice(0, 2000).toLowerCase();
	var lowTitle = title.toLowerCase();
	var blocked = '';
	if (bodyText.indexOf('error code 1015') !== -1 || bodyText.indexOf('error 1015') !== -1) blocked = '1015';
	else if (bodyText.indexOf('too many requests') !== -1) blocked = '429';
	else if (bodyText.indexOf('security check') !== -1 || bodyText.indexOf('security verification') !== -1 || bodyText.indexOf('verify you') !== -1) blocked = 'captcha';
	else if (document.querySelector('#captcha-internal, .g-recaptcha, iframe[src*="recaptcha"]')) blocked = 'captcha';
	else if (lowTitle.indexOf('access denied') !== -1 || bodyText.indexOf('access to this page has been denied') !== -1) blocked = 'access_denied';
	else if (document.querySelector('.authwall, [data-test-id="authwall"]') || bodyText.indexOf('join linkedin to see') !== -1) blocked = 'authwall';
	var rendered = false;
	try { rendered = !!(` + renderedExpr + `); } catch (e) { rendered = false; }
	var nameEl = document.querySelector('.org-top-card-summary__title, main h1, [data-test-id="org-name"]');
	var name = nameEl ? nameEl.innerText.trim() : '';
	return JSON.stringify({ blocked: blocked, rendered: rendered, name: name });
})()`
}

// waitForPage polls the probe until the content renders, a block is detected,
// the context is cancelled, or the timeout elapses. A timeout with no block is
// reported as rendered=false (retryable upstream). It never panics on JS
// failures — a failed Evaluate simply polls again.
func waitForPage(ctx context.Context, nav *navigator.Navigator, probeJS string) (probeResult, error) {
	deadline := time.Now().Add(renderWaitTimeout)
	var last probeResult
	for {
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		default:
		}

		var raw string
		if err := nav.Browser().Evaluate(probeJS, &raw); err == nil && raw != "" {
			last = parseProbe(raw)
			if last.Blocked != "" || last.Rendered {
				return last, nil
			}
		}
		if time.Now().After(deadline) {
			return last, nil
		}
		time.Sleep(renderPollInterval)
	}
}

// parseProbe decodes the probe JSON defensively (a JS failure returns zero value).
func parseProbe(raw string) probeResult {
	var p probeResult
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return p
	}
	_ = json.Unmarshal([]byte(raw), &p)
	return p
}

// guardPage runs the standard post-navigation guard shared by both collectors:
// wait for render, report blocks to the rate-limit manager, and translate
// block/timeout into typed errors. The error message carries the block keyword
// ("1015", "429", "captcha", …) that detectRateLimit and the retry queue key on.
func guardPage(ctx context.Context, nav *navigator.Navigator, targetURL, kind, renderedExpr string) (probeResult, error) {
	probe, err := waitForPage(ctx, nav, probeJSFor(renderedExpr))
	if err != nil {
		return probe, err
	}
	if probe.Blocked != "" {
		html, _ := nav.GetHTML(ctx)
		navigator.ReportBlocked(targetURL, probe.Blocked, html)
		return probe, fmt.Errorf("%s collector: blocked page (%s) at %s", kind, probe.Blocked, targetURL)
	}
	if !probe.Rendered {
		return probe, fmt.Errorf("%s collector: page never rendered (SPA hydration timeout) at %s", kind, targetURL)
	}
	return probe, nil
}
