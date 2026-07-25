package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// UserUnipileAccountID returns the Unipile-linked LinkedIn account for this user
// (from Hosted Auth). Empty when the user has not connected LinkedIn yet.
func (s *Store) UserUnipileAccountID(ctx context.Context, userID string) (string, error) {
	if s == nil || s.pool == nil || strings.TrimSpace(userID) == "" {
		return "", nil
	}
	var id *string
	err := s.pool.QueryRow(ctx, `
		select nullif(btrim(unipile_account_id), '')
		from onboarding_states
		where user_id = $1::uuid
		limit 1`, userID).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("store: unipile account: %w", err)
	}
	if id == nil {
		return "", nil
	}
	return *id, nil
}

// UserOutboundLocale is per-user clock + proxy country for safe automation.
// Never share one TZ/IP across tenants.
type UserOutboundLocale struct {
	Timezone     string // IANA, e.g. America/New_York
	ProxyCountry string // ISO-3166 alpha-2, e.g. US, IN
}

// GetUserOutboundLocale returns timezone + proxy country for send pacing / Unipile proxy.
func (s *Store) GetUserOutboundLocale(ctx context.Context, userID string) (UserOutboundLocale, error) {
	var out UserOutboundLocale
	if s == nil || strings.TrimSpace(userID) == "" {
		return out, nil
	}
	var tz, country *string
	err := s.pool.QueryRow(ctx, `
		select nullif(btrim(outbound_timezone), ''),
		       nullif(btrim(proxy_country), '')
		from onboarding_states
		where user_id = $1::uuid
		limit 1`, userID).Scan(&tz, &country)
	if err != nil {
		return out, fmt.Errorf("store: outbound locale: %w", err)
	}
	if tz != nil {
		out.Timezone = *tz
	}
	if country != nil {
		out.ProxyCountry = strings.ToUpper(*country)
	}
	return out, nil
}

// SetUserOutboundLocale stores browser timezone + optional country before/at connect.
func (s *Store) SetUserOutboundLocale(ctx context.Context, userID, timezone, country string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return fmt.Errorf("store: user_id required")
	}
	timezone = strings.TrimSpace(timezone)
	country = strings.ToUpper(strings.TrimSpace(country))
	if len(country) != 2 {
		country = ""
	}
	_, err := s.pool.Exec(ctx, `
		update onboarding_states set
			outbound_timezone = coalesce(nullif($2, ''), outbound_timezone),
			proxy_country = coalesce(nullif($3, ''), proxy_country),
			updated_at = now()
		where user_id = $1::uuid`, userID, timezone, country)
	if err != nil {
		return fmt.Errorf("store: set outbound locale: %w", err)
	}
	return nil
}

// SetUserClientIPHint stores the user's public IP at Connect (for Unipile proxy geo).
// Never reused as a shared send IP for other users.
func (s *Store) SetUserClientIPHint(ctx context.Context, userID, ip string) error {
	userID = strings.TrimSpace(userID)
	ip = strings.TrimSpace(ip)
	if userID == "" || ip == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		update onboarding_states set
			client_ip_hint = $2,
			updated_at = now()
		where user_id = $1::uuid`, userID, ip)
	if err != nil {
		return fmt.Errorf("store: client ip hint: %w", err)
	}
	return nil
}

// UserClientIPHint returns the connect-time IP for this user only.
func (s *Store) UserClientIPHint(ctx context.Context, userID string) (string, error) {
	if s == nil || strings.TrimSpace(userID) == "" {
		return "", nil
	}
	var ip *string
	err := s.pool.QueryRow(ctx, `
		select nullif(btrim(client_ip_hint), '')
		from onboarding_states where user_id = $1::uuid limit 1`, userID).Scan(&ip)
	if err != nil {
		return "", err
	}
	if ip == nil {
		return "", nil
	}
	return *ip, nil
}

// SetUserUnipileAccount binds a Unipile account_id to the user after Hosted Auth.
// name on the notify webhook is our user_id.
func (s *Store) SetUserUnipileAccount(ctx context.Context, userID, accountID string) error {
	userID = strings.TrimSpace(userID)
	accountID = strings.TrimSpace(accountID)
	if userID == "" || accountID == "" {
		return fmt.Errorf("store: user_id and account_id required")
	}
	tag, err := s.pool.Exec(ctx, `
		update onboarding_states set
			unipile_account_id = $2,
			unipile_connected_at = now(),
			updated_at = now()
		where user_id = $1::uuid`, userID, accountID)
	if err != nil {
		return fmt.Errorf("store: set unipile account: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("store: no onboarding row for user %s", userID)
	}
	return nil
}

// ClearUserUnipileAccount disconnects LinkedIn send (platform keeps Unipile keys).
func (s *Store) ClearUserUnipileAccount(ctx context.Context, userID string) error {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return fmt.Errorf("store: user_id required")
	}
	_, err := s.pool.Exec(ctx, `
		update onboarding_states set
			unipile_account_id = null,
			unipile_connected_at = null,
			updated_at = now()
		where user_id = $1::uuid`, userID)
	if err != nil {
		return fmt.Errorf("store: clear unipile account: %w", err)
	}
	return nil
}

// LinkedInConnectStatus is what Agent Settings shows (no secrets).
type LinkedInConnectStatus struct {
	Connected   bool       `json:"connected"`
	AccountHint string     `json:"account_hint,omitempty"`
	Email       string     `json:"email,omitempty"`
	ConnectedAt *time.Time `json:"connected_at,omitempty"`
	// LegacyCookie is true when only li_at is present (old path).
	LegacyCookie bool `json:"legacy_cookie,omitempty"`
}

// GetLinkedInConnectStatus returns connection state for UI.
func (s *Store) GetLinkedInConnectStatus(ctx context.Context, userID string) (LinkedInConnectStatus, error) {
	var st LinkedInConnectStatus
	if s == nil || strings.TrimSpace(userID) == "" {
		return st, nil
	}
	var acct, email, liAt *string
	var at *time.Time
	err := s.pool.QueryRow(ctx, `
		select nullif(btrim(unipile_account_id), ''),
		       nullif(btrim(coalesce(linkedin_email,'')), ''),
		       nullif(btrim(coalesce(linkedin_li_at,'')), ''),
		       unipile_connected_at
		from onboarding_states
		where user_id = $1::uuid
		limit 1`, userID).Scan(&acct, &email, &liAt, &at)
	if err != nil {
		return st, fmt.Errorf("store: connect status: %w", err)
	}
	if email != nil {
		st.Email = *email
	}
	if acct != nil && *acct != "" {
		st.Connected = true
		st.AccountHint = maskID(*acct)
		st.ConnectedAt = at
		return st, nil
	}
	if liAt != nil && *liAt != "" {
		st.Connected = true
		st.LegacyCookie = true
		st.AccountHint = "legacy session"
	}
	return st, nil
}

func maskID(id string) string {
	id = strings.TrimSpace(id)
	if len(id) <= 6 {
		return "••••"
	}
	return id[:3] + "…" + id[len(id)-3:]
}

// UnipileSourceCursor returns the campaign's people-search rotation position.
// A missing column (migration 018 not yet applied on this database) or any read
// error yields 0, which just means "start at the top" — rotation is an
// optimisation, never a correctness requirement.
func (s *Store) UnipileSourceCursor(ctx context.Context, campaignID string) int {
	if s == nil || s.pool == nil || strings.TrimSpace(campaignID) == "" {
		return 0
	}
	var cursor int
	err := s.pool.QueryRow(ctx, `
		select coalesce(unipile_source_cursor, 0)
		from campaigns where id = $1`, campaignID).Scan(&cursor)
	if err != nil || cursor < 0 {
		return 0
	}
	return cursor
}

// SaveUnipileSourceCursor advances the campaign's rotation position so the next
// run leads with different queries. Best-effort: a failure costs freshness on
// the next run, never correctness of this one.
func (s *Store) SaveUnipileSourceCursor(ctx context.Context, campaignID string, cursor int) error {
	if s == nil || s.pool == nil || strings.TrimSpace(campaignID) == "" {
		return nil
	}
	if cursor < 0 {
		cursor = 0
	}
	_, err := s.pool.Exec(ctx, `
		update campaigns set unipile_source_cursor = $2 where id = $1`,
		campaignID, cursor)
	if err != nil {
		return fmt.Errorf("store: save unipile cursor: %w", err)
	}
	return nil
}
