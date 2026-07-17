// Package linkedin defines the outbound LinkedIn send surface used by invite
// windows, accept checks, and first-message dispatch. Callers never talk to
// chromedp or Unipile directly - they hold a Provider selected at boot.
//
// Product model:
//   - Unipile API key + DSN live only on the platform (server env).
//   - End users never create a Unipile account; they only "Connect LinkedIn"
//     in Agent Settings (Hosted Auth). We store their unipile_account_id.
//   - Onboarding never asks for LinkedIn.
package linkedin

import (
	"context"
	"log/slog"
	"os"
	"strings"
)

// Account is the LinkedIn identity we send as. For Unipile this is the
// per-user provider account_id from Hosted Auth.
type Account struct {
	// ProviderRef is the Unipile account_id for this user.
	ProviderRef string
}

// InviteOutcome classifies one connection-request attempt.
type InviteOutcome string

const (
	InviteSent             InviteOutcome = "sent"
	InviteAlreadyConnected InviteOutcome = "already"
	InviteNoButton         InviteOutcome = "no_button"
	InviteFailed           InviteOutcome = "failed"
)

// MessageOutcome classifies one DM attempt.
type MessageOutcome string

const (
	MessageSent     MessageOutcome = "sent"
	MessageNoButton MessageOutcome = "no_button"
	MessageFailed   MessageOutcome = "failed"
)

// ConnectionStatus is the observable relationship with a profile.
type ConnectionStatus string

const (
	Connected    ConnectionStatus = "connected"
	Pending      ConnectionStatus = "pending"
	NotConnected ConnectionStatus = "not_connected"
	Unknown      ConnectionStatus = "unknown"
)

// HealthStatus reports whether the linked account can still send.
type HealthStatus string

const (
	HealthOK         HealthStatus = "ok"
	HealthCheckpoint HealthStatus = "checkpoint"
	HealthRestricted HealthStatus = "restricted"
	HealthLoggedOut  HealthStatus = "logged_out"
	HealthUnknown    HealthStatus = "unknown"
)

// Provider is the LinkedInOutbound contract from docs/13-outbound-automation.md.
// Implementations: unipile (preferred), browser/chromedp (legacy), mock.
type Provider interface {
	Name() string
	// SendInvite sends a connection request. note may be empty.
	SendInvite(ctx context.Context, acct Account, profileURL, note, idempotencyKey string) (InviteOutcome, error)
	// SendMessage sends a DM to an accepted connection.
	SendMessage(ctx context.Context, acct Account, profileURL, body, idempotencyKey string) (MessageOutcome, error)
	// CheckConnection reports whether a previously sent invite was accepted.
	CheckConnection(ctx context.Context, acct Account, profileURL string) (ConnectionStatus, error)
	// Health reports session state for kill-switch / UI.
	Health(ctx context.Context, acct Account) (HealthStatus, error)
	// Close releases any held resources (browser sessions). Safe to call twice.
	Close() error
}

// ConfigFromEnv reads platform Unipile / mock selection from the process env.
// Account IDs are per-user in the DB - not required in env for multi-tenant.
type ConfigFromEnv struct {
	// PlatformUnipile is true when UNIPILE_API_KEY + DSN are set (our keys).
	PlatformUnipile bool
	APIKey          string
	DSN             string // e.g. https://api1.unipile.com:13111
	// FallbackAccountID is optional single-tenant UNIPILE_ACCOUNT_ID.
	FallbackAccountID string
	Mock              bool
	// PreferUnipile kept for callers that used the old name.
	PreferUnipile bool
	AccountID     string
}

// LoadConfig reads outbound provider env vars.
func LoadConfig() ConfigFromEnv {
	key := strings.TrimSpace(os.Getenv("UNIPILE_API_KEY"))
	dsn := strings.TrimSpace(os.Getenv("UNIPILE_DSN"))
	if dsn == "" {
		dsn = strings.TrimSpace(os.Getenv("UNIPILE_BASE_URL"))
	}
	acct := strings.TrimSpace(os.Getenv("UNIPILE_ACCOUNT_ID"))
	mock := strings.EqualFold(os.Getenv("MOCK_LINKEDIN"), "true")
	platform := key != "" && dsn != "" && !mock
	return ConfigFromEnv{
		PlatformUnipile:   platform,
		APIKey:            key,
		DSN:               dsn,
		FallbackAccountID: acct,
		Mock:              mock,
		PreferUnipile:     platform,
		AccountID:         acct,
	}
}

// DefaultAccount returns the env fallback account only (dev single-tenant).
func DefaultAccount() Account {
	return Account{ProviderRef: strings.TrimSpace(os.Getenv("UNIPILE_ACCOUNT_ID"))}
}

// LogProviderSelection emits one boot line so operators know which path is live.
func LogProviderSelection(log *slog.Logger, name string) {
	if log == nil {
		log = slog.Default()
	}
	log.Info("linkedin outbound provider", "provider", name)
}
