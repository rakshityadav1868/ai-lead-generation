package invite

import (
	"context"
	"fmt"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
)

// ConnectionStatus is the observable relationship with a profile.
type ConnectionStatus string

const (
	// Connected - the invite was accepted (Message button, no Pending/Connect).
	Connected ConnectionStatus = "connected"
	// Pending - the invitation is still awaiting a response.
	Pending ConnectionStatus = "pending"
	// NotConnected - no invite pending and not connected (withdrawn/expired/never sent).
	NotConnected ConnectionStatus = "not_connected"
	// Unknown - the top card did not render anything recognizable.
	Unknown ConnectionStatus = "unknown"
)

// CheckConnection probes a profile's top card to see whether a previously sent
// invitation has been accepted. Same defensive DOM probing as SendInvite.
//
// In mock mode (MOCK_LINKEDIN=true) every probe reports Connected so the whole
// accept → delayed-message loop can be exercised end-to-end without LinkedIn.
func (s *Sender) CheckConnection(ctx context.Context, b browser.Browser, profileURL string) (ConnectionStatus, error) {
	if s.mock {
		s.logger.Info("invite: MOCK connection check (reports connected)", "profile", profileURL)
		return Connected, nil
	}
	if ctx.Err() != nil {
		return Unknown, ctx.Err()
	}
	if err := b.Navigate(profileURL); err != nil {
		return Unknown, fmt.Errorf("navigate %s: %w", profileURL, err)
	}
	time.Sleep(3 * time.Second)

	var state string
	if err := b.Evaluate(connectionStateJS, &state); err != nil {
		s.snapshotOnFailure(b, profileURL, "connection_probe")
		return Unknown, fmt.Errorf("connection probe: %w", err)
	}
	switch state {
	case "connected":
		return Connected, nil
	case "pending":
		return Pending, nil
	case "not_connected":
		return NotConnected, nil
	default:
		return Unknown, nil
	}
}

// connectionStateJS classifies the profile top card:
//   - "pending"       a Pending button exists (invite not yet answered)
//   - "connected"     a 1st-degree badge or a top-card Message button without
//     any Connect/Pending control (accepted)
//   - "not_connected" a Connect control is back (invite gone), or Follow-only
//   - "unknown"       nothing recognizable rendered
const connectionStateJS = `(() => {
  const txt = (el) => ((el.getAttribute('aria-label') || '') + ' ' + (el.innerText || '')).trim();
  const btns = Array.from(document.querySelectorAll('main button, main a[role="button"], main a'));
  if (btns.some(b => /^pending$/i.test((b.innerText || '').trim()))) return 'pending';
  const badge = document.querySelector('.dist-value, span.distance-badge');
  if (badge && /1st/i.test(badge.innerText || '')) return 'connected';
  const hasConnect = btns.some(b => /invite .*to connect/i.test(txt(b)) || /^connect$/i.test((b.innerText || '').trim()));
  const hasMessage = btns.some(b => /^message$/i.test((b.innerText || '').trim()) || /^message /i.test((b.getAttribute('aria-label') || '').trim().toLowerCase()));
  if (hasMessage && !hasConnect) return 'connected';
  if (hasConnect) return 'not_connected';
  if (btns.length > 0) return 'unknown';
  return 'unknown';
})()`
