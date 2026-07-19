package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
	"github.com/rakshityadav1868/ai-lead-generation/internal/companyclass"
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
		{Key: "clay_export", Label: "Building optimized ICP query"},
		{Key: "clay_leads", Label: "Finding matching people"},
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

			// ── Discovery: job_change + hiring + Matches ICP (append only) ──
			// Launch is always run index 0 → job_change majority (~23+7+5 ≥ 35).
			// Existing Contacts are never wiped; LinkedIn URL duplicates are skipped.
			clayIngested := 0
			clayNote := ""
			var clayExport *clay.ExportRequest

			s.stage(jobID, "clay_export", "Building optimized ICP query…", 18)
			cfg, profileID, cfgErr := s.store.GetCampaignConfig(ctx, req.CampaignID)
			if cfgErr != nil {
				clayNote = "campaign ICP load failed: " + cfgErr.Error()
				s.logger.Warn("clay export skip", "error", cfgErr)
			} else {
				opt := clay.OptionsFromEnv()
				// Target ≥35 unique people (soft max 50 per Clay free people path).
				if opt.MaxLeads < 40 {
					opt.MaxLeads = 50
				}
				if opt.MaxLeads > 50 {
					opt.MaxLeads = 50
				}
				if opt.MaxRegions < 3 {
					opt.MaxRegions = 3
				}
				if opt.MaxTitles < 10 {
					opt.MaxTitles = 10
				}
				if opt.MaxIndustries < 4 {
					opt.MaxIndustries = 4
				}
				opt.JobChangeOnly = false
				exp, err := clay.ExportOptimized(cfg, opt)
				if err != nil {
					clayNote = "ICP not ready for discovery: " + err.Error()
					s.logger.Warn("clay export failed", "error", err)
				} else {
					clayExport = exp
					s.stage(jobID, "clay_leads",
						fmt.Sprintf("Searching for ≥%d people (job change + hiring + ICP)…", exp.MaxLeads),
						30)

					leads, findNote := s.fetchClayLeads(ctx, exp)
					if findNote != "" {
						clayNote = findNote
					}
					// Hard-fail launch when Clay quota/plan blocks discovery (0 leads).
					// Previously job marked "done" with empty Contacts — silent failure.
					if len(leads) == 0 && clay.IsPlanLimitNote(findNote) {
						return nil, fmt.Errorf("Clay plan limit: %s", findNote)
					}
					// Skip people already in Contacts (append-only discovery).
					known, _ := s.store.ListWarmLeadLinkedInURLs(ctx, req.CampaignID)
					if len(known) > 0 && len(leads) > 0 {
						var fresh []clay.PersonLead
						for _, l := range leads {
							u := strings.ToLower(strings.TrimSpace(l.LinkedInURL))
							if u == "" {
								continue
							}
							if _, dup := known[u]; dup {
								continue
							}
							fresh = append(fresh, l)
						}
						leads = fresh
					}
					if len(leads) > 0 {
						// Company-fit + person-signal gate (AND). Drops wrong
						// industry/region/excluded cos before warm-lead write.
						before := len(leads)
						var skipped []clay.QualifyDecision
						leads, skipped = clay.FilterQualifiedAgainstExport(exp, leads)
						if n := len(skipped); n > 0 {
							s.logger.Info("clay company-fit gate",
								"dropped", n, "kept", len(leads), "of", before)
							if clayNote == "" {
								clayNote = fmt.Sprintf("company-fit gate dropped %d of %d", n, before)
							}
						}
					}
					if len(leads) > 0 {
						// Ingest first so class_company_id is on company rows, then classify + hide.
						n, errs := s.store.IngestClayLeads(ctx, req.CampaignID, leads)
						clayIngested = n
						if len(errs) > 0 {
							clayNote = strings.TrimSpace(clayNote + " ; ingest: " + errs[0].Error())
						}
						s.shadowClassifyCompaniesForCampaign(ctx, req.CampaignID, leads)
						s.stageLabel(jobID,
							fmt.Sprintf("%d new contacts (existing kept)", clayIngested), 42)
					} else if clayNote == "" {
						clayNote = clay.ConfigHint()
					}
					// Record launch as discovery batch 0 (job_change majority) for rotation.
					if targets := outbound.SlotTargetsForPhase(outbound.PhaseJobChangeMajority); true {
						if batchID, berr := s.store.CreateDiscoveryBatch(ctx, req.CampaignID, targets); berr == nil {
							_ = s.store.FinishDiscoveryBatch(ctx, batchID, outbound.BatchStatus(clayIngested),
								map[string]int{"launch": clayIngested}, clayIngested, clayNote)
						}
					}
					_ = s.store.RefreshAgentStats(ctx, req.CampaignID, req.AgentName)
				}
			}
			if clayNote == "" && clayIngested == 0 {
				clayNote = "Discovery finished with 0 new leads"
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
				"clay_ingested":    clayIngested,
				"clay_note":        clayNote,
				"discovery":        "clay_only",
				"priority": []string{
					"job_change", "hiring", // hiring = Matches your ICP
				},
			}
			if clayExport != nil {
				result["clay_max_leads"] = clayExport.MaxLeads
				result["clay_titles"] = clayExport.Titles
				result["clay_window_days"] = clayExport.JobChangeMaxDays
				result["clay_optimized"] = clayExport.Optimized
			}
			return result, nil
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

// fetchClayLeads pulls REAL people via Clay Public API (people search).
// Soft-skips on auth errors so launch still completes with a clear clay_note.
func (s *server) fetchClayLeads(ctx context.Context, exp *clay.ExportRequest) ([]clay.PersonLead, string) {
	client := clay.NewEnvClient()
	if !client.LiveConfigured() {
		return nil, clay.ConfigHint()
	}

	// Prefer Public API path when key present - validate first for clear UI error.
	if client.APIKey != "" {
		pc := clay.NewPublicClient(client.APIKey)
		if err := pc.Ping(ctx); err != nil {
			s.logger.Info("clay public api auth failed", "error", err.Error())
			return nil, err.Error()
		}
	}

	found, err := client.FindLeads(ctx, exp)
	if err != nil {
		s.logger.Info("clay find failed", "error", err.Error())
		return nil, "People search failed: " + err.Error()
	}
	if len(found) == 0 {
		return nil, "No people found for this ICP - widen titles/regions or check search credits. " + clay.ConfigHint()
	}
	// Homepage About when Clay left description empty — required for need_trigger /
	// end_market / competitor filters (and company classification).
	enrichClayLeadsAbout(ctx, found)
	// Defense-in-depth: company-fit + title gate after firmographics/about.
	before := len(found)
	found, skipped := clay.FilterQualifiedAgainstExport(exp, found)
	note := fmt.Sprintf("%d people found", len(found))
	if n := len(skipped); n > 0 {
		note = fmt.Sprintf("%d people after company-fit gate (%d dropped of %d)", len(found), n, before)
		s.logger.Info("clay company-fit gate", "dropped", n, "kept", len(found), "of", before)
	}
	if len(found) == 0 {
		return nil, note + " - all failed company/person fit. " + clay.ConfigHint()
	}
	return clay.CapLeads(found, exp.MaxLeads), note
}

// enrichClayLeadsAbout fills empty CompanyDescription from company domains
// (homepage meta/body). Lives in server package to avoid clay↔companyclass cycle.
func enrichClayLeadsAbout(ctx context.Context, leads []clay.PersonLead) {
	if len(leads) == 0 {
		return
	}
	type key struct{ dom, name string }
	cache := map[key]string{}
	var mu sync.Mutex
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i := range leads {
		if companyclass.HasUsableAbout(leads[i].CompanyDescription) {
			continue
		}
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case <-ctx.Done():
				return
			case sem <- struct{}{}:
				defer func() { <-sem }()
			}
			dom := companyclass.NormalizeDomain(leads[i].CompanyDomain)
			name := strings.TrimSpace(leads[i].CompanyName)
			k := key{dom, strings.ToLower(name)}
			mu.Lock()
			if about, ok := cache[k]; ok {
				if about != "" {
					leads[i].CompanyDescription = about
				}
				mu.Unlock()
				return
			}
			mu.Unlock()
			in := companyclass.Input{
				Name:        name,
				Domain:      dom,
				SourceURL:   strings.TrimSpace(leads[i].CompanyLinkedInURL),
				Description: strings.TrimSpace(leads[i].CompanyDescription),
			}
			companyclass.EnrichAbout(ctx, &in)
			about := strings.TrimSpace(in.Description)
			mu.Lock()
			cache[k] = about
			if about != "" {
				leads[i].CompanyDescription = about
			}
			mu.Unlock()
		}()
	}
	wg.Wait()
}


