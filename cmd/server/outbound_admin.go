package main

// Admin surface for the outbound loop: automation switches (default OFF,
// dry-run ON), the user's draft approval decision, and the rolling-window
// meter the dashboard renders ("Invites 3/11 · Messages 1/11").

import (
	"encoding/json"
	"net/http"

	"github.com/rakshityadav1868/ai-lead-generation/internal/outbound"
)

// handleOutboundFlags reads or updates the agent's automation switches.
// GET  /v1/agent/outbound-flags?campaign_id=…
// POST /v1/agent/outbound-flags {"campaign_id": "...", "linkedin_auto_invite_enabled": true, ...}
func (s *server) handleOutboundFlags(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		campaignID := r.URL.Query().Get("campaign_id")
		if campaignID == "" {
			writeError(w, http.StatusBadRequest, "campaign_id is required")
			return
		}
		flags, err := s.store.GetOutboundFlags(r.Context(), campaignID)
		if err != nil {
			writeError(w, http.StatusNotFound, "%v", err)
			return
		}
		writeJSON(w, http.StatusOK, flags)
		return
	}

	var req struct {
		CampaignID  string `json:"campaign_id"`
		AutoInvite  *bool  `json:"linkedin_auto_invite_enabled"`
		AutoMessage *bool  `json:"linkedin_auto_message_on_accept_enabled"`
		DryRun      *bool  `json:"linkedin_dry_run"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	if err := s.store.SetOutboundFlags(r.Context(), req.CampaignID, req.AutoInvite, req.AutoMessage, req.DryRun); err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	flags, err := s.store.GetOutboundFlags(r.Context(), req.CampaignID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	writeJSON(w, http.StatusOK, flags)
}

// handleOutreachDecision records the user's review of a draft. Approval is the
// gate the auto-message path depends on: only approved drafts ever send.
// POST /v1/outreach/{id}/approve · POST /v1/outreach/{id}/reject
func (s *server) handleOutreachDecision(approve bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		if id == "" {
			writeError(w, http.StatusBadRequest, "message id is required")
			return
		}
		ok, err := s.store.SetOutreachDecision(r.Context(), id, approve)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "%v", err)
			return
		}
		if !ok {
			writeError(w, http.StatusConflict, "draft is not pending approval")
			return
		}
		status := "rejected"
		if approve {
			status = "approved"
		}
		writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": status})
	}
}

// handleOutboundMeter returns the rolling-24h counters for the dashboard.
// GET /v1/linkedin/meter?campaign_id=…
func (s *server) handleOutboundMeter(w http.ResponseWriter, r *http.Request) {
	campaignID := r.URL.Query().Get("campaign_id")
	if campaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	meter, err := s.store.GetOutboundMeter(r.Context(), campaignID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	meter.InviteCap = outbound.InviteRolling24hCap
	meter.MessageCap = outbound.MessageRolling24hCap
	writeJSON(w, http.StatusOK, meter)
}
