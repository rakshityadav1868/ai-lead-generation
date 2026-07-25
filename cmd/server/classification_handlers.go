package main

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/companyclass"
)

// GET /v1/classification/summary?campaign_id=
func (s *server) handleClassificationSummary(w http.ResponseWriter, r *http.Request) {
	campaignID := strings.TrimSpace(r.URL.Query().Get("campaign_id"))
	if campaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id required")
		return
	}
	// Recompute visibility so banner is fresh.
	_, _, _ = s.store.ApplyClassificationVisibility(r.Context(), campaignID)
	sum, err := s.store.GetHideSummary(r.Context(), campaignID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	icp, enabled, _ := s.store.GetCampaignClassificationICP(r.Context(), campaignID)
	writeJSON(w, http.StatusOK, map[string]any{
		"hidden":         sum,
		"filter_enabled": enabled,
		"icp_filter": companyclass.ICPFilterJSON{
			TargetSellsToType:       icp.TargetSellsToType,
			TargetIndustries:        icp.TargetIndustries,
			MinBuyerMarketSize:      icp.MinBuyerMarketSize,
			ExcludeSalesMotion:      icp.ExcludeSalesMotion,
			ExcludeBuildsOwnTooling: icp.ExcludeBuildsOwnTooling,
			MinConfidence:           icp.MinConfidence,
			HideLowConfidence:       icp.HideLowConfidence,
		},
	})
}

// POST /v1/classification/unhide  {user_id, campaign_id, person_id}
func (s *server) handleClassificationUnhide(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UserID     string `json:"user_id"`
		CampaignID string `json:"campaign_id"`
		PersonID   string `json:"person_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if body.CampaignID == "" || body.PersonID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id and person_id required")
		return
	}
	if err := s.store.UnhideLead(r.Context(), body.UserID, body.CampaignID, body.PersonID); err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	// Phase 4 learning after unhide.
	_, _ = s.store.LearnFromOverrides(r.Context(), body.CampaignID, 3)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "person_id": body.PersonID, "state": "unhidden"})
}

// POST /v1/classification/hide  {user_id, campaign_id, person_id, reason?}
func (s *server) handleClassificationHide(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UserID     string `json:"user_id"`
		CampaignID string `json:"campaign_id"`
		PersonID   string `json:"person_id"`
		Reason     string `json:"reason"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if body.CampaignID == "" || body.PersonID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id and person_id required")
		return
	}
	if err := s.store.HideLead(r.Context(), body.UserID, body.CampaignID, body.PersonID, body.Reason); err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "person_id": body.PersonID, "state": "hidden"})
}

// POST /v1/classification/icp  {campaign_id, enabled?, filter?}
func (s *server) handleClassificationICP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CampaignID string                      `json:"campaign_id"`
		Enabled    *bool                       `json:"enabled"`
		Filter     *companyclass.ICPFilterJSON `json:"filter"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if body.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id required")
		return
	}
	icp, enabled, err := s.store.GetCampaignClassificationICP(r.Context(), body.CampaignID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "%v", err)
		return
	}
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	if body.Filter != nil {
		icp = companyclass.ICPFilter{
			TargetSellsToType:       body.Filter.TargetSellsToType,
			TargetIndustries:        body.Filter.TargetIndustries,
			MinBuyerMarketSize:      body.Filter.MinBuyerMarketSize,
			ExcludeSalesMotion:      body.Filter.ExcludeSalesMotion,
			ExcludeBuildsOwnTooling: body.Filter.ExcludeBuildsOwnTooling,
			MinConfidence:           body.Filter.MinConfidence,
			HideLowConfidence:       body.Filter.HideLowConfidence,
		}
	}
	if err := s.store.SetCampaignClassificationICP(r.Context(), body.CampaignID, icp, enabled); err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	hidden, surfaced, _ := s.store.ApplyClassificationVisibility(r.Context(), body.CampaignID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true, "enabled": enabled, "hidden": hidden, "surfaced": surfaced,
	})
}

// POST /v1/classification/product-category  {campaign_id, product_category}
func (s *server) handleSetProductCategory(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CampaignID      string `json:"campaign_id"`
		ProductCategory string `json:"product_category"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id and product_category required")
		return
	}
	if err := s.store.SetCampaignProductCategory(r.Context(), body.CampaignID, body.ProductCategory); err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	// Recompute visibility flags (competitor/partner) after category change.
	_, _, _ = s.store.ApplyClassificationVisibility(r.Context(), body.CampaignID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":               true,
		"product_category": companyclass.NormalizeProductCategory(body.ProductCategory),
	})
}

// POST /v1/classification/correct  {user_id, campaign_id, person_id, label}
// label: competitor | not_competitor | partner
func (s *server) handleClassificationCorrect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		UserID     string `json:"user_id"`
		CampaignID string `json:"campaign_id"`
		PersonID   string `json:"person_id"`
		Label      string `json:"label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if body.CampaignID == "" || body.PersonID == "" || body.Label == "" {
		writeError(w, http.StatusBadRequest, "campaign_id, person_id, label required")
		return
	}
	var classID, sysCat string
	_ = s.store // resolve class id
	// Load class_company_id for the person via visibility helpers.
	// Inline query through existing store methods would need a small helper —
	// use ClassificationInputs path via person join.
	type row struct{ ClassID, Cat string }
	// Best-effort: GetHideSummary path; dedicated helper in store.
	classID, sysCat, sysRel, err := s.store.PersonClassificationMeta(r.Context(), body.CampaignID, body.PersonID)
	if err != nil {
		writeError(w, http.StatusBadRequest, "%v", err)
		return
	}
	if err := s.store.RecordProductCategoryCorrection(
		r.Context(), body.UserID, body.CampaignID, body.PersonID,
		classID, sysCat, sysRel, body.Label,
	); err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "label": body.Label})
}

// POST /v1/classification/reapply  {campaign_id}
// Rebuilds classifications from company About (homepage enrich if needed),
// wiping domain-guess rows, then re-applies hide rules.
func (s *server) handleClassificationReapply(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CampaignID string `json:"campaign_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id required")
		return
	}
	inputs, err := s.store.ClassificationInputsForCampaign(r.Context(), body.CampaignID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	// Drop junk domain-guess rows so shouldReclassify/cache does not stick.
	_ = s.store.InvalidateDomainGuessClassifications(r.Context(), body.CampaignID)

	provider, model := s.classifyProvider()
	if provider != nil && len(inputs) > 0 {
		stats, cerr := companyclass.RunShadow(r.Context(), s.store, provider, inputs, s.logger)
		if cerr != nil && s.logger != nil {
			s.logger.Warn("reclassify failed", "err", cerr, "model", model)
		} else if s.logger != nil {
			s.logger.Info("reclassify done", "stats", stats, "model", model)
		}
	}
	hidden, surfaced, err := s.store.ApplyClassificationVisibility(r.Context(), body.CampaignID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "%v", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"hidden": hidden, "surfaced": surfaced, "inputs": len(inputs),
	})
}
