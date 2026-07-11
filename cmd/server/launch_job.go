package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

type launchRequest struct {
	UserID     string `json:"user_id"`
	CampaignID string `json:"campaign_id"`
	AgentName  string `json:"agent_name"`
	MaxDrafts  int    `json:"max_drafts"`
}

// handleAgentLaunch creates the campaign's autonomous agent and prepares the
// outreach queue: the top qualified leads each get an AI-written first draft in
// outreach_messages (pending approval), and the agent row's counters reflect
// everything discovery persisted.
func (s *server) handleAgentLaunch(w http.ResponseWriter, r *http.Request) {
	var req launchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	if req.AgentName == "" {
		req.AgentName = "GTM Agent"
	}
	if req.MaxDrafts <= 0 || req.MaxDrafts > 20 {
		req.MaxDrafts = 5
	}
	stages := []store.JobStage{
		{Key: "agent", Label: "Creating your agent"},
		{Key: "queue", Label: "Preparing outreach queue"},
		{Key: "drafts", Label: "Generating first drafts"},
		{Key: "monitor", Label: "Starting monitoring"},
	}
	jobID, err := s.runJob(req.UserID, req.CampaignID, "agent_launch", stages, 15*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			s.stage(jobID, "agent", "Creating your agent…", 10)
			if err := s.store.RefreshAgentStats(ctx, req.CampaignID, req.AgentName); err != nil {
				return nil, err
			}

			s.stage(jobID, "queue", "Selecting top qualified leads…", 25)
			leads, err := s.store.TopQualifiedLeads(ctx, req.CampaignID, req.MaxDrafts)
			if err != nil {
				return nil, err
			}

			profileBriefText := ""
			if cfg, profileID, err := s.store.GetCampaignConfig(ctx, req.CampaignID); err == nil && profileID != "" {
				if profile, err := s.store.GetBusinessProfile(ctx, profileID); err == nil {
					profileBriefText = profileBrief(profile)
				}
				_ = cfg
			}

			drafted := 0
			for i, lead := range leads {
				s.stage(jobID, "drafts",
					fmt.Sprintf("Writing first drafts… %d of %d", i+1, len(leads)),
					30+(60*(i+1))/max(len(leads), 1))

				var draft struct {
					Subject string `json:"subject"`
					Body    string `json:"body"`
				}
				system := "You write concise, personalized B2B cold emails. Respond with a single JSON object only — no prose, no markdown."
				user := fmt.Sprintf(`Write the first cold email for this qualified lead.

OUR BUSINESS:
%s

LEAD:
Company: %s (%s)
About: %s
Contact: %s — %s
Why qualified: %s
Outreach angle: %s

Rules: under 120 words, specific to the lead, one clear call to action, no buzzwords, no placeholder brackets.
Return JSON: {"subject": "...", "body": "..."}`,
					profileBriefText, lead.CompanyName, lead.Industry, lead.Description,
					lead.PersonName, lead.PersonTitle, lead.Reasoning, lead.OutreachContext)

				if err := s.completeJSON(ctx, system, user, &draft); err != nil {
					s.logger.Warn("draft generation failed", "company", lead.CompanyName, "error", err)
					continue
				}
				if err := s.store.SaveFirstDraft(ctx, req.CampaignID, lead, draft.Subject, draft.Body); err != nil {
					s.logger.Warn("draft save failed", "company", lead.CompanyName, "error", err)
					continue
				}
				drafted++
			}

			s.stage(jobID, "monitor", "Starting monitoring…", 95)
			// Recompute counters so drafts_generated reflects the new queue.
			if err := s.store.RefreshAgentStats(ctx, req.CampaignID, req.AgentName); err != nil {
				return nil, err
			}

			return map[string]any{
				"agent_name":       req.AgentName,
				"drafts_generated": drafted,
				"leads_queued":     len(leads),
			}, nil
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}
