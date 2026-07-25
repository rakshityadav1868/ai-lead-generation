package main

// Platform Unipile + user LinkedIn connect (Hosted Auth).
//
// Users never create a Unipile account or paste API keys. They only click
// "Connect LinkedIn" in Agent Settings. Our server holds UNIPILE_API_KEY/DSN
// and stores the resulting unipile_account_id on onboarding_states.
//
// Per-user identity (critical for LinkedIn safety):
//   - outbound_timezone from the user's browser (work hours in THEIR clock)
//   - proxy_country / client IP so Unipile assigns a residential proxy near
//     THAT user - never force Asia/Kolkata (or any region) for everyone, and
//     never one shared exit IP for all accounts.

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/linkedin"
	"github.com/rakshityadav1868/ai-lead-generation/internal/linkedin/unipile"
)

// handleLinkedInConnectLink creates a Unipile Hosted Auth URL for this user.
// POST /v1/linkedin/connect/link
//
//	body: {
//	  "user_id", "success_url", "failure_url",
//	  "timezone": "America/New_York",   // IANA from browser
//	  "country": "US",                  // optional ISO-2
//	  "client_ip": "…"                  // optional; used to pin proxy geo
//	}
func (s *server) handleLinkedInConnectLink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID     string `json:"user_id"`
		SuccessURL string `json:"success_url"`
		FailureURL string `json:"failure_url"`
		Timezone   string `json:"timezone"`
		Country    string `json:"country"`
		ClientIP   string `json:"client_ip"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.UserID) == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}

	client, err := linkedin.NewUnipileClient()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, "LinkedIn connect is not configured on the server yet")
		return
	}

	// Persist this user's clock + geo BEFORE Hosted Auth completes so notify
	// can pin the Unipile proxy to their region (not ours).
	clientIP := firstPublicIP(req.ClientIP, clientIPFromRequest(r))
	if s.store != nil {
		if err := s.store.SetUserOutboundLocale(r.Context(), req.UserID, req.Timezone, req.Country); err != nil {
			s.logger.Warn("save outbound locale failed", "user", req.UserID, "error", err)
		}
		// Stash client IP in proxy_country path via country if only IP known -
		// country may still be empty; we pass IP on PatchAccountProxy after notify.
		if clientIP != "" && strings.TrimSpace(req.Country) == "" {
			// Keep IP for post-connect proxy pin (stored transiently via country field? no).
			// Re-read locale after notify uses DB; store IP in a side channel:
			// we re-read X-Forwarded on notify is wrong (Unipile server IP).
			// So store client IP in proxy_country only if it looks like a country... don't.
			// Instead append to a lightweight note: use SetUserOutboundLocale with empty country
			// and keep client IP in memory is wrong multi-instance.
			// Store as proxy_country only when 2-letter; for IP use a dedicated update.
			_ = s.store.SetUserClientIPHint(r.Context(), req.UserID, clientIP)
		}
	}

	notify := strings.TrimSpace(os.Getenv("UNIPILE_NOTIFY_URL"))
	if notify == "" {
		scheme := "http"
		if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
			scheme = "https"
		}
		host := r.Header.Get("X-Forwarded-Host")
		if host == "" {
			host = r.Host
		}
		notify = scheme + "://" + host + "/v1/linkedin/connect/notify"
	}

	success := strings.TrimSpace(req.SuccessURL)
	if success == "" {
		success = strings.TrimSpace(os.Getenv("APP_URL")) + "/agents?linkedin=connected"
	}
	failure := strings.TrimSpace(req.FailureURL)
	if failure == "" {
		failure = strings.TrimSpace(os.Getenv("APP_URL")) + "/agents?linkedin=failed"
	}

	typ := "create"
	reconnect := ""
	if s.store != nil {
		if id, err := s.store.UserUnipileAccountID(r.Context(), req.UserID); err == nil && id != "" {
			typ = "reconnect"
			reconnect = id
		}
	}

	link, err := client.CreateHostedAuthLink(r.Context(), unipile.HostedAuthRequest{
		Type:               typ,
		Providers:          []string{"LINKEDIN"},
		NotifyURL:          notify,
		Name:               req.UserID,
		SuccessRedirectURL: success,
		FailureRedirectURL: failure,
		ReconnectAccount:   reconnect,
		ExpiresOn:          time.Now().UTC().Add(45 * time.Minute).Format(time.RFC3339),
	})
	if err != nil {
		s.logger.Warn("unipile hosted auth link failed", "user", req.UserID, "error", err)
		writeError(w, http.StatusBadGateway, "could not start LinkedIn connect: %v", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"url":    link.URL,
		"notify": notify,
	})
}

// handleLinkedInConnectNotify receives Unipile Hosted Auth success webhook.
// POST /v1/linkedin/connect/notify
func (s *server) handleLinkedInConnectNotify(w http.ResponseWriter, r *http.Request) {
	var payload struct {
		Status    string `json:"status"`
		AccountID string `json:"account_id"`
		Name      string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	userID := strings.TrimSpace(payload.Name)
	accountID := strings.TrimSpace(payload.AccountID)
	if userID == "" || accountID == "" {
		writeError(w, http.StatusBadRequest, "name (user_id) and account_id required")
		return
	}
	status := strings.ToUpper(strings.TrimSpace(payload.Status))
	if status != "" && status != "CREATION_SUCCESS" && status != "RECONNECTED" {
		s.logger.Info("unipile notify ignored status", "status", payload.Status, "user", userID)
		writeJSON(w, http.StatusOK, map[string]string{"ok": "ignored"})
		return
	}
	if s.store == nil {
		writeError(w, http.StatusServiceUnavailable, "store unavailable")
		return
	}
	if err := s.store.SetUserUnipileAccount(r.Context(), userID, accountID); err != nil {
		s.logger.Error("unipile notify save failed", "user", userID, "error", err)
		writeError(w, http.StatusInternalServerError, "save failed: %v", err)
		return
	}

	// Pin residential proxy to THIS user's country/IP - not a global region.
	if client, err := linkedin.NewUnipileClient(); err == nil {
		locale, _ := s.store.GetUserOutboundLocale(r.Context(), userID)
		hintIP, _ := s.store.UserClientIPHint(r.Context(), userID)
		if err := client.PatchAccountProxy(r.Context(), accountID, locale.ProxyCountry, hintIP); err != nil {
			s.logger.Warn("unipile proxy pin failed (account still connected)",
				"user", userID, "country", locale.ProxyCountry, "error", err)
		} else if locale.ProxyCountry != "" || hintIP != "" {
			s.logger.Info("unipile proxy pinned to user locale",
				"user", userID, "country", locale.ProxyCountry, "has_ip_hint", hintIP != "")
		}
	}

	s.logger.Info("linkedin connected via unipile", "user", userID, "account", accountID[:min(6, len(accountID))]+"…")

	// Connect → start automatically: enable the full outbound loop for this
	// user and fire the first invite window right away, so the top 10 leads
	// land in the queue and get invited without a separate toggle. Real sends
	// still respect the per-account 24h caps and the user's work-hours window.
	s.autostartOutreachOnConnect(r.Context(), userID)

	writeJSON(w, http.StatusOK, map[string]string{"ok": "saved"})
}

// autostartOutreachOnConnect enables auto-invite + auto-message-on-accept for
// the user's agents and kicks off the first invite window immediately. Best
// effort: a failure here never fails the connect (the scheduler's 15-min sweep
// still picks the agent up because the window was marked due now).
func (s *server) autostartOutreachOnConnect(ctx context.Context, userID string) {
	if s.store == nil {
		return
	}
	agents, err := s.store.EnableAutoOutreachForUser(ctx, userID)
	if err != nil {
		s.logger.Warn("autostart outreach: enable failed", "user", userID, "error", err)
		return
	}
	for _, ag := range agents {
		jobID, jerr := s.startInviteWindowJob(ag.UserID, ag.CampaignID, ag.DryRun)
		if jerr != nil {
			s.logger.Warn("autostart outreach: first invite window failed",
				"user", userID, "campaign", ag.CampaignID, "error", jerr)
			continue
		}
		s.logger.Info("autostart outreach: first invite window fired on connect",
			"user", userID, "campaign", ag.CampaignID, "job", jobID)
	}
}

// handleLinkedInConnectStatus returns Agent Settings connection state.
// GET /v1/linkedin/connect/status?user_id=
func (s *server) handleLinkedInConnectStatus(w http.ResponseWriter, r *http.Request) {
	userID := strings.TrimSpace(r.URL.Query().Get("user_id"))
	if userID == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}
	if s.store == nil {
		writeError(w, http.StatusServiceUnavailable, "store unavailable")
		return
	}
	st, err := s.store.GetLinkedInConnectStatus(r.Context(), userID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	if loc, err := s.store.GetUserOutboundLocale(r.Context(), userID); err == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"connected":     st.Connected,
			"account_hint":  st.AccountHint,
			"email":         st.Email,
			"connected_at":  st.ConnectedAt,
			"legacy_cookie": st.LegacyCookie,
			"timezone":      loc.Timezone,
			"proxy_country": loc.ProxyCountry,
		})
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// handleLinkedInDisconnect clears the user's Unipile-linked LinkedIn account.
// POST /v1/linkedin/disconnect  { "user_id": "..." }
func (s *server) handleLinkedInDisconnect(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID string `json:"user_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || strings.TrimSpace(req.UserID) == "" {
		writeError(w, http.StatusBadRequest, "user_id is required")
		return
	}
	if s.store == nil {
		writeError(w, http.StatusServiceUnavailable, "store unavailable")
		return
	}
	if err := s.store.ClearUserUnipileAccount(r.Context(), req.UserID); err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	_, _ = s.store.Pool().Exec(r.Context(), `
		update onboarding_states set
			linkedin_li_at = null,
			linkedin_email = null,
			client_ip_hint = null,
			updated_at = now()
		where user_id = $1::uuid`, req.UserID)

	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func clientIPFromRequest(r *http.Request) string {
	for _, h := range []string{"CF-Connecting-IP", "True-Client-IP", "X-Real-IP"} {
		if v := strings.TrimSpace(r.Header.Get(h)); v != "" {
			return v
		}
	}
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if len(parts) > 0 {
			return strings.TrimSpace(parts[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func firstPublicIP(candidates ...string) string {
	for _, c := range candidates {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		ip := net.ParseIP(c)
		if ip == nil {
			continue
		}
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
			continue
		}
		return c
	}
	// Fall back to first non-empty even if private (local dev).
	for _, c := range candidates {
		if strings.TrimSpace(c) != "" {
			return strings.TrimSpace(c)
		}
	}
	return ""
}
