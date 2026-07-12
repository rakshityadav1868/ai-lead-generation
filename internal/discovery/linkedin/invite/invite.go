// Package invite sends LinkedIn connection invitations through the same headless
// browser + li_at session mechanism the discovery crawler already uses. It drives
// a logged-in profile page: click "Connect", then "Send without a note".
//
// Sending is deliberately conservative — one profile at a time, defensive DOM
// probing via Evaluate (robust against LinkedIn's frequent markup changes), and
// a screenshot captured on failure for debugging. Callers own the pacing (a 30s
// gap between sends) and the weekly cap; this package sends exactly one invite
// per call.
package invite

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
)

// Outcome classifies the result of a single invitation attempt.
type Outcome string

const (
	// Sent — the invitation was submitted this call.
	Sent Outcome = "sent"
	// AlreadyConnected — already connected or a request is pending; nothing to do.
	AlreadyConnected Outcome = "already"
	// NoButton — no Connect control was found (out of network, or LinkedIn hid it).
	NoButton Outcome = "no_button"
	// Failed — an error occurred mid-flow.
	Failed Outcome = "failed"
)

// Sender drives invitation sends against a browser that is already logged in
// (li_at cookie injected by the caller, exactly as the discovery engine does).
type Sender struct {
	logger *slog.Logger
	// mock short-circuits the real DOM interaction for safe dry-run testing
	// (MOCK_LINKEDIN=true). It reports Sent without touching LinkedIn.
	mock bool
}

// NewSender builds a Sender. When MOCK_LINKEDIN=true it runs in dry-run mode.
func NewSender(logger *slog.Logger) *Sender {
	if logger == nil {
		logger = slog.Default()
	}
	return &Sender{
		logger: logger,
		mock:   strings.EqualFold(os.Getenv("MOCK_LINKEDIN"), "true"),
	}
}

// SendInvite navigates to profileURL and attempts to send a connection
// invitation. The browser must already carry a valid LinkedIn session.
func (s *Sender) SendInvite(ctx context.Context, b browser.Browser, profileURL string) (Outcome, error) {
	if s.mock {
		s.logger.Info("invite: MOCK send (no real action)", "profile", profileURL)
		return Sent, nil
	}
	if ctx.Err() != nil {
		return Failed, ctx.Err()
	}

	if err := b.Navigate(profileURL); err != nil {
		return Failed, fmt.Errorf("navigate %s: %w", profileURL, err)
	}
	// Let the profile top-card render.
	time.Sleep(3 * time.Second)

	// Step 1 — find and click Connect. Connect sometimes lives behind the "More"
	// dropdown, so probe the top-card first, then fall back to opening More.
	var clicked string
	if err := b.Evaluate(connectClickJS, &clicked); err != nil {
		s.snapshotOnFailure(b, profileURL, "connect_probe")
		return Failed, fmt.Errorf("connect probe: %w", err)
	}
	switch clicked {
	case "already":
		return AlreadyConnected, nil
	case "no_connect":
		// Try opening the "More" menu, then re-probe for a Connect entry.
		var moreOpened string
		_ = b.Evaluate(openMoreJS, &moreOpened)
		time.Sleep(1 * time.Second)
		if err := b.Evaluate(connectClickJS, &clicked); err != nil || clicked != "connect_clicked" {
			s.snapshotOnFailure(b, profileURL, "no_connect")
			return NoButton, nil
		}
	}

	// The confirm dialog animates in.
	time.Sleep(2 * time.Second)

	// Step 2 — submit "Send without a note" (falls back to "Send"/"Send now").
	var sent string
	if err := b.Evaluate(sendWithoutNoteJS, &sent); err != nil {
		s.snapshotOnFailure(b, profileURL, "send_probe")
		return Failed, fmt.Errorf("send probe: %w", err)
	}
	if sent != "sent" {
		s.snapshotOnFailure(b, profileURL, "no_send_button")
		return Failed, fmt.Errorf("invite dialog did not expose a Send button (%s)", sent)
	}
	time.Sleep(1 * time.Second)
	return Sent, nil
}

// snapshotOnFailure best-effort captures a PNG of the page to the temp dir so a
// broken selector flow can be diagnosed after the fact.
func (s *Sender) snapshotOnFailure(b browser.Browser, profileURL, tag string) {
	png, err := b.Screenshot()
	if err != nil || len(png) == 0 {
		return
	}
	path := filepath.Join(os.TempDir(), fmt.Sprintf("invite_fail_%s_%d.png", tag, time.Now().Unix()))
	if err := os.WriteFile(path, png, 0644); err == nil {
		s.logger.Warn("invite: captured failure screenshot", "profile", profileURL, "tag", tag, "path", path)
	}
}

// connectClickJS probes the profile top card. It returns:
//   - "connect_clicked" when it clicked a Connect control
//   - "already"         when the person is already connected / request pending
//   - "no_connect"      when no Connect control is visible at the top level
const connectClickJS = `(() => {
  const btns = Array.from(document.querySelectorAll('button'));
  const label = (b) => ((b.getAttribute('aria-label') || '') + ' ' + (b.innerText || '')).trim();
  const connect = btns.find(b => {
    const l = label(b);
    return /invite .*to connect/i.test(l) || /^connect$/i.test((b.innerText || '').trim());
  });
  if (connect) { connect.click(); return 'connect_clicked'; }
  const pending = btns.find(b => /^(pending|message|following)$/i.test((b.innerText || '').trim()));
  if (pending) return 'already';
  return 'no_connect';
})()`

// openMoreJS clicks the profile's "More actions" overflow menu so a Connect entry
// tucked inside it becomes clickable on the next probe.
const openMoreJS = `(() => {
  const btns = Array.from(document.querySelectorAll('button'));
  const more = btns.find(b => /more actions/i.test((b.getAttribute('aria-label') || '')) || /^more$/i.test((b.innerText || '').trim()));
  if (more) { more.click(); return 'opened'; }
  return 'no_more';
})()`

// sendWithoutNoteJS submits the invitation confirm dialog without a note.
const sendWithoutNoteJS = `(() => {
  const btns = Array.from(document.querySelectorAll('button'));
  const label = (b) => ((b.getAttribute('aria-label') || '') + ' ' + (b.innerText || '')).trim();
  const send = btns.find(b => /send without a note|send now|^send$/i.test(label(b)));
  if (send) { send.click(); return 'sent'; }
  return 'no_send';
})()`
