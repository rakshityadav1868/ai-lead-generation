package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
)

// POST /v1/clay/export - build Clay export shape from campaign body or campaign_id.
// Body: { "campaign": CampaignConfig } OR { "campaign_id": "..." } (loads from DB if available later).
func (s *server) handleClayExport(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Campaign   *campaign.CampaignConfig `json:"campaign"`
		CampaignID string                   `json:"campaign_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: %v", err)
		return
	}
	cfg := body.Campaign
	if cfg == nil && strings.TrimSpace(body.CampaignID) != "" {
		// Fallback: load minimal ICP from campaigns row.
		loaded, err := s.store.LoadCampaignConfig(r.Context(), body.CampaignID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "load campaign: %v", err)
			return
		}
		cfg = loaded
	}
	if cfg == nil {
		writeError(w, http.StatusBadRequest, "campaign or campaign_id required")
		return
	}
	exp, err := clay.Export(cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, "%v", err)
		return
	}
	writeJSON(w, http.StatusOK, exp)
}

// POST /v1/clay/ingest - webhook/fixture person leads → warm contacts path.
// Body: { "campaign_id": "...", "leads": [ PersonLead, ... ] }
func (s *server) handleClayIngest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CampaignID string            `json:"campaign_id"`
		Leads      []clay.PersonLead `json:"leads"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: %v", err)
		return
	}
	if strings.TrimSpace(body.CampaignID) == "" {
		writeError(w, http.StatusBadRequest, "campaign_id required")
		return
	}
	if len(body.Leads) == 0 {
		writeError(w, http.StatusBadRequest, "leads required")
		return
	}
	n, errs := s.store.IngestClayLeads(r.Context(), body.CampaignID, body.Leads)
	// Classify + apply visibility (hide-with-reason, never delete).
	s.shadowClassifyCompaniesForCampaign(r.Context(), body.CampaignID, body.Leads)
	resp := map[string]any{
		"ingested": n,
		"priority": []string{"job_change", "hiring"},
	}
	if len(errs) > 0 {
		msgs := make([]string, 0, len(errs))
		for _, e := range errs {
			msgs = append(msgs, e.Error())
		}
		resp["errors"] = msgs
	}
	writeJSON(w, http.StatusOK, resp)
}

// POST /v1/clay/run - export ICP + optional live FindLeads + ingest.
// Without CLAY_API_KEY, returns export only (live enrichment best-effort).
func (s *server) handleClayRun(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Campaign   *campaign.CampaignConfig `json:"campaign"`
		CampaignID string                   `json:"campaign_id"`
		// Optional offline leads for testing without live Clay.
		Leads []clay.PersonLead `json:"leads,omitempty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: %v", err)
		return
	}
	cfg := body.Campaign
	if cfg == nil && strings.TrimSpace(body.CampaignID) != "" {
		loaded, err := s.store.LoadCampaignConfig(r.Context(), body.CampaignID)
		if err != nil {
			writeError(w, http.StatusBadRequest, "load campaign: %v", err)
			return
		}
		cfg = loaded
	}
	if cfg == nil {
		writeError(w, http.StatusBadRequest, "campaign or campaign_id required")
		return
	}
	exp, err := clay.Export(cfg)
	if err != nil {
		writeError(w, http.StatusBadRequest, "%v", err)
		return
	}

	leads := body.Leads
	liveNote := clay.ConfigHint()
	client := clay.NewEnvClient()
	if len(leads) == 0 && client.LiveConfigured() {
		found, ferr := client.FindLeads(r.Context(), exp)
		if ferr != nil {
			liveNote = ferr.Error()
		} else {
			leads = found
			liveNote = "Clay find via file/URL"
		}
	}

	campaignID := cfg.CampaignID
	if campaignID == "" {
		campaignID = body.CampaignID
	}
	// Company-fit + person-signal gate (size already filtered at people search).
	var gateDropped int
	if len(leads) > 0 {
		before := len(leads)
		var skipped []clay.QualifyDecision
		leads, skipped = clay.FilterQualifiedAgainstExport(exp, leads)
		gateDropped = len(skipped)
		if gateDropped > 0 {
			liveNote = strings.TrimSpace(liveNote + fmt.Sprintf(
				" ; company-fit gate dropped %d of %d", gateDropped, before))
		}
	}

	ingested := 0
	var errMsgs []string
	if len(leads) > 0 && campaignID != "" {
		n, errs := s.store.IngestClayLeads(r.Context(), campaignID, leads)
		ingested = n
		for _, e := range errs {
			errMsgs = append(errMsgs, e.Error())
		}
		s.shadowClassifyCompaniesForCampaign(r.Context(), campaignID, leads)
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"export":         exp,
		"leads":          len(leads),
		"ingested":       ingested,
		"gate_dropped":   gateDropped,
		"live_note":      liveNote,
		"errors":         errMsgs,
		"priority":       exp.PriorityOrder,
	})
}
