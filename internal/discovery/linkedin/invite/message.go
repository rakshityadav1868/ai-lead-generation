package invite

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
)

// MessageOutcome classifies one direct-message attempt.
type MessageOutcome string

const (
	// MessageSent - the DM was submitted this call.
	MessageSent MessageOutcome = "sent"
	// MessageNoButton - no Message control on the profile (not connected?).
	MessageNoButton MessageOutcome = "no_button"
	// MessageFailed - an error occurred mid-flow.
	MessageFailed MessageOutcome = "failed"
)

// SendMessage opens the profile's message composer and sends body as one DM.
// The caller guarantees the connection is accepted, the draft is user-approved,
// and the rolling message cap has budget - this sends exactly what it is given,
// once. In mock mode it reports MessageSent without touching LinkedIn.
func (s *Sender) SendMessage(ctx context.Context, b browser.Browser, profileURL, body string) (MessageOutcome, error) {
	if s.mock {
		s.logger.Info("invite: MOCK message send (no real action)", "profile", profileURL)
		return MessageSent, nil
	}
	if ctx.Err() != nil {
		return MessageFailed, ctx.Err()
	}
	if err := b.Navigate(profileURL); err != nil {
		return MessageFailed, fmt.Errorf("navigate %s: %w", profileURL, err)
	}
	time.Sleep(3 * time.Second)

	// Step 1 - open the composer from the profile top card.
	var opened string
	if err := b.Evaluate(openComposerJS, &opened); err != nil {
		s.snapshotOnFailure(b, profileURL, "composer_probe")
		return MessageFailed, fmt.Errorf("composer probe: %w", err)
	}
	if opened != "opened" {
		s.snapshotOnFailure(b, profileURL, "no_message_button")
		return MessageNoButton, nil
	}
	time.Sleep(2 * time.Second)

	// Step 2 - type the body into the contenteditable composer.
	payload, _ := json.Marshal(body)
	var typed string
	if err := b.Evaluate(fmt.Sprintf(typeMessageJS, string(payload)), &typed); err != nil || typed != "typed" {
		s.snapshotOnFailure(b, profileURL, "type_message")
		return MessageFailed, fmt.Errorf("type message: %v (%s)", err, typed)
	}
	time.Sleep(1 * time.Second)

	// Step 3 - submit.
	var sent string
	if err := b.Evaluate(sendMessageJS, &sent); err != nil {
		s.snapshotOnFailure(b, profileURL, "send_message_probe")
		return MessageFailed, fmt.Errorf("send probe: %w", err)
	}
	if sent != "sent" {
		s.snapshotOnFailure(b, profileURL, "no_send_message_button")
		return MessageFailed, fmt.Errorf("composer did not expose a Send button (%s)", sent)
	}
	time.Sleep(1 * time.Second)
	return MessageSent, nil
}

// openComposerJS clicks the top-card Message button.
const openComposerJS = `(() => {
  const btns = Array.from(document.querySelectorAll('main button, main a[role="button"], main a'));
  const msg = btns.find(b => /^message$/i.test((b.innerText || '').trim()) || /^message /i.test((b.getAttribute('aria-label') || '').trim().toLowerCase()));
  if (msg) { msg.click(); return 'opened'; }
  return 'no_message';
})()`

// typeMessageJS inserts the body into the message composer contenteditable.
// %s is a JSON-encoded string literal (safe against quotes/newlines).
const typeMessageJS = `(() => {
  const body = %s;
  const box = document.querySelector('div.msg-form__contenteditable[contenteditable="true"], div[role="textbox"][contenteditable="true"]');
  if (!box) return 'no_composer';
  box.focus();
  document.execCommand('insertText', false, body);
  box.dispatchEvent(new InputEvent('input', { bubbles: true }));
  return 'typed';
})()`

// sendMessageJS submits the composer.
const sendMessageJS = `(() => {
  const btns = Array.from(document.querySelectorAll('button'));
  const send = btns.find(b => {
    const t = (b.innerText || '').trim();
    const cls = b.className || '';
    return (/^send$/i.test(t) || /msg-form__send-button/.test(cls)) && !b.disabled;
  });
  if (send) { send.click(); return 'sent'; }
  return 'no_send';
})()`
