package linkedin

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/invite"
)

// BrowserProvider is the legacy chromedp/Firefox path: drives a logged-in
// profile page for Connect / Message. Prefer Unipile when credentials exist.
type BrowserProvider struct {
	sender *invite.Sender
	b      browser.Browser
	logger *slog.Logger
	owns   bool // Close() closes b when true
}

// NewBrowserProvider wraps an already-open, session-validated browser.
// owns=true means Close will call b.Close().
func NewBrowserProvider(b browser.Browser, logger *slog.Logger, owns bool) *BrowserProvider {
	if logger == nil {
		logger = slog.Default()
	}
	return &BrowserProvider{
		sender: invite.NewSender(logger),
		b:      b,
		logger: logger,
		owns:   owns,
	}
}

func (p *BrowserProvider) Name() string { return "browser" }

func (p *BrowserProvider) SendInvite(ctx context.Context, _ Account, profileURL, _, _ string) (InviteOutcome, error) {
	if p.b == nil {
		return InviteFailed, fmt.Errorf("browser provider: no session")
	}
	out, err := p.sender.SendInvite(ctx, p.b, profileURL)
	return mapInvite(out), err
}

func (p *BrowserProvider) SendMessage(ctx context.Context, _ Account, profileURL, body, _ string) (MessageOutcome, error) {
	if p.b == nil {
		return MessageFailed, fmt.Errorf("browser provider: no session")
	}
	out, err := p.sender.SendMessage(ctx, p.b, profileURL, body)
	return mapMessage(out), err
}

func (p *BrowserProvider) CheckConnection(ctx context.Context, _ Account, profileURL string) (ConnectionStatus, error) {
	if p.b == nil {
		return Unknown, fmt.Errorf("browser provider: no session")
	}
	st, err := p.sender.CheckConnection(ctx, p.b, profileURL)
	return mapConn(st), err
}

func (p *BrowserProvider) Health(_ context.Context, _ Account) (HealthStatus, error) {
	if p.b == nil {
		return HealthUnknown, nil
	}
	return HealthOK, nil
}

func (p *BrowserProvider) Close() error {
	if p.owns && p.b != nil {
		p.b.Close()
		p.b = nil
	}
	return nil
}

func mapInvite(o invite.Outcome) InviteOutcome {
	switch o {
	case invite.Sent:
		return InviteSent
	case invite.AlreadyConnected:
		return InviteAlreadyConnected
	case invite.NoButton:
		return InviteNoButton
	default:
		return InviteFailed
	}
}

func mapMessage(o invite.MessageOutcome) MessageOutcome {
	switch o {
	case invite.MessageSent:
		return MessageSent
	case invite.MessageNoButton:
		return MessageNoButton
	default:
		return MessageFailed
	}
}

func mapConn(s invite.ConnectionStatus) ConnectionStatus {
	switch s {
	case invite.Connected:
		return Connected
	case invite.Pending:
		return Pending
	case invite.NotConnected:
		return NotConnected
	default:
		return Unknown
	}
}
