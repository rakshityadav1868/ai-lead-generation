package linkedin

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/linkedin/unipile"
)

// UnipileProvider implements Provider over the Unipile HTTP API.
type UnipileProvider struct {
	client    *unipile.Client
	accountID string
	logger    *slog.Logger
}

// NewUnipile builds an Unipile-backed outbound provider.
func NewUnipile(client *unipile.Client, accountID string, logger *slog.Logger) *UnipileProvider {
	if logger == nil {
		logger = slog.Default()
	}
	return &UnipileProvider{
		client:    client,
		accountID: strings.TrimSpace(accountID),
		logger:    logger,
	}
}

func (p *UnipileProvider) Name() string { return "unipile" }

func (p *UnipileProvider) resolveAccount(acct Account) string {
	if ref := strings.TrimSpace(acct.ProviderRef); ref != "" {
		return ref
	}
	return p.accountID
}

// SendInvite: resolve public slug → provider_id, then POST /users/invite.
func (p *UnipileProvider) SendInvite(ctx context.Context, acct Account, profileURL, note, _ string) (InviteOutcome, error) {
	accountID := p.resolveAccount(acct)
	if accountID == "" {
		return InviteFailed, fmt.Errorf("unipile: missing account_id")
	}
	ident := unipile.PublicIdentifier(profileURL)
	if ident == "" {
		return InviteFailed, fmt.Errorf("unipile: cannot parse LinkedIn URL %q", profileURL)
	}

	prof, err := p.client.GetProfile(ctx, accountID, ident)
	if err != nil {
		return InviteFailed, err
	}
	if prof.IsRelationship || strings.EqualFold(prof.NetworkDistance, "FIRST_DEGREE") {
		return InviteAlreadyConnected, nil
	}
	if prof.Invitation != nil &&
		strings.EqualFold(prof.Invitation.Type, "SENT") &&
		strings.EqualFold(prof.Invitation.Status, "PENDING") {
		return InviteAlreadyConnected, nil
	}

	note = strings.TrimSpace(note)
	if len(note) > 300 {
		note = note[:300]
	}
	err = p.client.SendInvite(ctx, unipile.InviteRequest{
		ProviderID: prof.ProviderID,
		AccountID:  accountID,
		Message:    note,
	})
	if err != nil {
		if already, ok := classifyUnipileInviteError(err); ok {
			return already, nil
		}
		return InviteFailed, err
	}
	p.logger.Info("unipile: invite sent", "profile", ident, "provider_id", prof.ProviderID)
	return InviteSent, nil
}

// SendMessage: resolve profile → start chat with attendee provider_id.
func (p *UnipileProvider) SendMessage(ctx context.Context, acct Account, profileURL, body, _ string) (MessageOutcome, error) {
	accountID := p.resolveAccount(acct)
	if accountID == "" {
		return MessageFailed, fmt.Errorf("unipile: missing account_id")
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return MessageFailed, fmt.Errorf("unipile: empty message body")
	}
	ident := unipile.PublicIdentifier(profileURL)
	if ident == "" {
		return MessageFailed, fmt.Errorf("unipile: cannot parse LinkedIn URL %q", profileURL)
	}

	prof, err := p.client.GetProfile(ctx, accountID, ident)
	if err != nil {
		return MessageFailed, err
	}
	if !prof.IsRelationship && !strings.EqualFold(prof.NetworkDistance, "FIRST_DEGREE") {
		return MessageNoButton, fmt.Errorf("unipile: not a 1st-degree connection (%s)", prof.NetworkDistance)
	}

	if err := p.client.StartChat(ctx, accountID, prof.ProviderID, body); err != nil {
		return MessageFailed, err
	}
	p.logger.Info("unipile: message sent", "profile", ident, "provider_id", prof.ProviderID)
	return MessageSent, nil
}

// CheckConnection uses GetProfile is_relationship / invitation status.
func (p *UnipileProvider) CheckConnection(ctx context.Context, acct Account, profileURL string) (ConnectionStatus, error) {
	accountID := p.resolveAccount(acct)
	if accountID == "" {
		return Unknown, fmt.Errorf("unipile: missing account_id")
	}
	ident := unipile.PublicIdentifier(profileURL)
	if ident == "" {
		return Unknown, fmt.Errorf("unipile: cannot parse LinkedIn URL %q", profileURL)
	}

	prof, err := p.client.GetProfile(ctx, accountID, ident)
	if err != nil {
		return Unknown, err
	}
	if prof.IsRelationship || strings.EqualFold(prof.NetworkDistance, "FIRST_DEGREE") {
		return Connected, nil
	}
	if prof.Invitation != nil &&
		strings.EqualFold(prof.Invitation.Type, "SENT") &&
		strings.EqualFold(prof.Invitation.Status, "PENDING") {
		return Pending, nil
	}
	return NotConnected, nil
}

// Health maps Unipile account status.
func (p *UnipileProvider) Health(ctx context.Context, acct Account) (HealthStatus, error) {
	accountID := p.resolveAccount(acct)
	if accountID == "" {
		return HealthUnknown, fmt.Errorf("unipile: missing account_id")
	}
	a, err := p.client.GetAccount(ctx, accountID)
	if err != nil {
		if ae, ok := err.(*unipile.APIError); ok && ae.Status == 401 {
			return HealthLoggedOut, nil
		}
		return HealthUnknown, err
	}
	switch strings.ToUpper(strings.TrimSpace(a.Status)) {
	case "OK", "RUNNING", "CONNECTED", "ACTIVE", "":
		return HealthOK, nil
	case "CREDENTIALS", "ERROR", "STOPPED", "DISCONNECTED":
		return HealthLoggedOut, nil
	case "CHECKPOINT", "RESTRICTED":
		return HealthCheckpoint, nil
	default:
		if a.ID != "" {
			return HealthOK, nil
		}
		return HealthUnknown, nil
	}
}

func (p *UnipileProvider) Close() error { return nil }

func classifyUnipileInviteError(err error) (InviteOutcome, bool) {
	ae, ok := err.(*unipile.APIError)
	if !ok {
		return "", false
	}
	blob := strings.ToLower(ae.Body + " " + ae.Message + " " + ae.Type)
	switch {
	case strings.Contains(blob, "already") && (strings.Contains(blob, "connect") || strings.Contains(blob, "pending") || strings.Contains(blob, "invitation")):
		return InviteAlreadyConnected, true
	case strings.Contains(blob, "pending"):
		return InviteAlreadyConnected, true
	case strings.Contains(blob, "cannot invite") || strings.Contains(blob, "not allowed"):
		return InviteNoButton, true
	}
	return "", false
}
