package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/outbound"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

type launchRequest struct {
	UserID     string `json:"user_id"`
	CampaignID string `json:"campaign_id"`
	AgentName  string `json:"agent_name"`
	MaxDrafts  int    `json:"max_drafts"`
}

// handleAgentLaunch creates the campaign agent, runs multi-signal people
// discovery (no Voyager/Watcher/crawler), prepares outreach drafts.
// LinkedIn is only used later for invite + message.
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
		{Key: "discovery", Label: "Planning LinkedIn people search"},
		{Key: "leads", Label: "Finding matching people"},
		{Key: "queue", Label: "Preparing outreach queue"},
		{Key: "drafts", Label: "Generating first drafts"},
		{Key: "monitor", Label: "Agent ready"},
	}
	jobID, err := s.runJob(req.UserID, req.CampaignID, "agent_launch", stages, 15*time.Minute,
		func(ctx context.Context, jobID string) (any, error) {
			s.stage(jobID, "agent", "Creating your agent…", 8)
			if err := s.store.RefreshAgentStats(ctx, req.CampaignID, req.AgentName); err != nil {
				return nil, err
			}

			// ── Discovery: Unipile people search (Omentir parity) ──────────
			// Person-first LinkedIn discovery through the user's own connected
			// account, LLM-scored against the ICP. Existing Contacts are never
			// wiped; people already known to this user are skipped.
			discoveryNote := ""
			ingested := 0
			var unipileResult *unipileDiscoveryResult

			s.stage(jobID, "discovery", "Planning LinkedIn people search…", 18)
			s.stage(jobID, "leads", "Finding people whose job needs your product…", 30)
			// Setup pass, not a full run: 6 title + 6 keyword searches instead of
			// 12 + 16. This is the very first thing a freshly connected LinkedIn
			// account ever does, and a free account's commercial-use limit is low
			// enough that a full-width run can trip it on day one. Omentir halves
			// its onboarding pass the same way (initialLeadTarget). The recurring
			// 8h batch runs at full width once the account is warm.
			res, derr := s.runUnipileDiscovery(ctx, req.UserID, req.CampaignID, false)
			if derr != nil {
				// Surface the reason rather than reporting an empty run: "not
				// configured", "LinkedIn not connected" and "found nobody" are
				// indistinguishable in the UI otherwise.
				discoveryNote = "LinkedIn discovery failed: " + derr.Error()
				s.logger.Warn("unipile discovery failed", "error", derr)
			} else {
				unipileResult = &res
				ingested = res.Ingested
				discoveryNote = fmt.Sprintf(
					"collected=%d enriched=%d qualified=%d saved=%d out_of_region=%d low_score=%d company_fit_dropped=%d",
					res.Collected, res.Enriched, res.Qualified, res.Ingested,
					res.DroppedLoc, res.Rejected, res.GateDropped)
				s.stageLabel(jobID,
					fmt.Sprintf("%d new contacts (existing kept)", ingested), 42)
				// Classify + visibility (competitor / partner flags). Without
				// this, competitors are ingested untagged and can be contacted.
				if len(res.saved) > 0 {
					s.shadowClassifyCompaniesForCampaign(ctx, req.CampaignID, res.saved)
				}
			}

			// Record the run as a discovery batch so cadence/rotation bookkeeping
			// stays intact. Unipile only produces ICP matches, so there is a single
			// slot rather than the old job_change/hiring mix.
			if batchID, berr := s.store.CreateDiscoveryBatch(ctx, req.CampaignID,
				map[string]int{signalstore.KindICPMatch: ingested}); berr == nil {
				_ = s.store.FinishDiscoveryBatch(ctx, batchID, outbound.BatchStatus(ingested),
					map[string]int{"launch": ingested}, ingested, discoveryNote)
			}
			_ = s.store.RefreshAgentStats(ctx, req.CampaignID, req.AgentName)

			_, profileID, cfgErr := s.store.GetCampaignConfig(ctx, req.CampaignID)
			if cfgErr != nil {
				s.logger.Warn("campaign config load failed", "error", cfgErr)
			}
			if discoveryNote == "" && ingested == 0 {
				discoveryNote = "Discovery finished with 0 new leads"
			}

			s.stage(jobID, "queue", "Selecting top qualified leads…", 50)
			leads, err := s.store.TopQualifiedLeads(ctx, req.CampaignID, req.MaxDrafts)
			if err != nil {
				return nil, err
			}

			profileBriefText := ""
			if profileID != "" {
				if profile, err := s.store.GetBusinessProfile(ctx, profileID); err == nil {
					profileBriefText = profileBrief(profile)
				}
			}

			drafted := 0
			for i, lead := range leads {
				s.stage(jobID, "drafts",
					fmt.Sprintf("Writing first drafts… %d of %d", i+1, len(leads)),
					55+(35*(i+1))/max(len(leads), 1))

				var draft struct {
					Subject string `json:"subject"`
					Body    string `json:"body"`
				}
				system := "You write concise, personalized B2B cold emails. Respond with a single JSON object only - no prose, no markdown."
				user := fmt.Sprintf(`Write the first cold email for this qualified lead.

OUR BUSINESS:
%s

LEAD:
Company: %s (%s)
About: %s
Contact: %s - %s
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

			s.stage(jobID, "monitor", "Agent ready - discovery on an 8h cadence…", 95)
			if err := s.store.RefreshAgentStats(ctx, req.CampaignID, req.AgentName); err != nil {
				return nil, err
			}

			result := map[string]any{
				"agent_name":       req.AgentName,
				"drafts_generated": drafted,
				"leads_queued":     len(leads),
				"discovery":        "unipile",
				"ingested":         ingested,
				"note":             discoveryNote,
			}
			if unipileResult != nil {
				// Full funnel counters: a run that finds nobody must say where the
				// candidates died.
				result["unipile"] = unipileResult
			}
			return result, nil
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}
