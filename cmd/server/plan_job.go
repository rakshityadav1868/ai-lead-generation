package main

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

// handlePlanGenerate runs the Lead Planner for a campaign: it reads the saved
// business profile + campaign (including the AI ICP mirrored onto the campaign
// columns) and produces the LeadSearchPlan the Discovery engine consumes.
func (s *server) handlePlanGenerate(w http.ResponseWriter, r *http.Request) {
	var req campaignJobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	stages := []store.JobStage{
		{Key: "icp", Label: "Building ICP"},
		{Key: "strategy", Label: "Selecting search strategy"},
		{Key: "queries", Label: "Building search queries"},
		{Key: "save", Label: "Planning enrichment and qualification"},
	}
	jobID, err := s.runJob(req.UserID, req.CampaignID, "plan_generate", stages, 5*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			s.stage(jobID, "icp", "Building ICP from your campaign…", 10)
			cfg, profileID, err := s.store.GetCampaignConfig(ctx, req.CampaignID)
			if err != nil {
				return nil, err
			}
			profile, err := s.store.GetBusinessProfile(ctx, profileID)
			if err != nil {
				return nil, err
			}

			s.stage(jobID, "strategy", "Selecting search strategy and signals…", 30)
			pcfg := planner.DefaultConfig()
			pcfg.UseLLM = true
			p := planner.New(s.provider, pcfg)

			s.stage(jobID, "queries", "Building search queries with AI…", 45)
			planningCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
			defer cancel()
			plan, _, err := p.Plan(planningCtx, profile, cfg)
			if err != nil {
				return nil, err
			}
			plan.CampaignID = req.CampaignID

			s.stage(jobID, "save", "Planning enrichment and qualification…", 85)
			planID, err := s.store.SaveLeadSearchPlan(ctx, req.CampaignID, plan)
			if err != nil {
				return nil, err
			}
			return map[string]any{
				"plan_id":       planID,
				"queries":       len(plan.SearchQueries),
				"generator":     plan.Generator,
				"strategy":      plan.Strategy,
				"max_companies": plan.MaxCompanies,
			}, nil
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}
