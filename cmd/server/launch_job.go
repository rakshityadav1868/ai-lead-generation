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
			// Launch is always run index 0 → job_change majority.
			// Existing Contacts are never wiped; LinkedIn URL duplicates are skipped
			// across ALL campaigns for this user.
			clayIngested := 0
			clayNote := ""
			var clayExport *clay.ExportRequest
			var funnel discoveryFunnelStats
			var unipileResult *unipileDiscoveryResult

			// Omentir-parity path: person-first LinkedIn discovery through the
			// user's own connected account, scored by the LLM against the ICP.
			// Opt-in until it has run against real campaigns; DISCOVERY_ENGINE
			// unset keeps the Clay path below.
			if useUnipileDiscovery() {
				s.stage(jobID, "clay_export", "Planning LinkedIn people search…", 18)
				s.stage(jobID, "clay_leads", "Finding people whose job needs your product…", 30)
				res, derr := s.runUnipileDiscovery(ctx, req.UserID, req.CampaignID, true)
				if derr != nil {
					// Surface the reason instead of reporting an empty run:
					// "not configured" and "found nobody" look identical in the
					// UI otherwise.
					clayNote = "LinkedIn discovery failed: " + derr.Error()
					s.logger.Warn("unipile discovery failed", "error", derr)
				} else {
					unipileResult = &res
					clayIngested = res.Ingested
					clayNote = fmt.Sprintf(
						"collected=%d enriched=%d qualified=%d saved=%d out_of_region=%d low_score=%d",
						res.Collected, res.Enriched, res.Qualified, res.Ingested,
						res.DroppedLoc, res.Rejected)
					s.stageLabel(jobID,
						fmt.Sprintf("%d new contacts (existing kept)", clayIngested), 42)
				}
				_ = s.store.RefreshAgentStats(ctx, req.CampaignID, req.AgentName)
			}

			if unipileResult == nil {
				s.stage(jobID, "clay_export", "Building optimized ICP query…", 18)
			}
			cfg, profileID, cfgErr := s.store.GetCampaignConfig(ctx, req.CampaignID)
			// Unipile already discovered for this run — the Clay path is the
			// alternative, not an additional source.
			if unipileResult != nil {
				cfgErr = nil
			} else if cfgErr != nil {
				clayNote = "campaign ICP load failed: " + cfgErr.Error()
				s.logger.Warn("clay export skip", "error", cfgErr)
			} else {
				opt := clay.OptionsFromEnv()
				// Wide top-of-funnel (500–1000). Strict gate keeps ~40+ qualified.
				if opt.MaxLeads < 500 {
					opt.MaxLeads = clay.DefaultMaxLeads
				}
				if opt.MaxLeads > 1000 {
					opt.MaxLeads = 1000
				}
				if opt.MaxRegions < 3 {
					opt.MaxRegions = 4
				}
				if opt.MaxTitles < 12 {
					opt.MaxTitles = clay.DefaultMaxTitles
				}
				if opt.MaxIndustries < 4 {
					opt.MaxIndustries = clay.DefaultMaxIndustries
				}
				opt.JobChangeOnly = false
				exp, err := clay.ExportOptimized(cfg, opt)
				if err != nil {
					clayNote = "ICP not ready for discovery: " + err.Error()
					s.logger.Warn("clay export failed", "error", err)
				} else {
					clayExport = exp
					s.stage(jobID, "clay_leads",
						fmt.Sprintf("Searching for ≥%d candidates (job change + hiring + ICP)…", exp.MaxLeads),
						30)

					leads, findNote, f := s.fetchClayLeads(ctx, exp)
					funnel = f
					if findNote != "" {
						clayNote = findNote
					}
					// Skip people already in ANY campaign for this user (cross-campaign dedupe).
					known, kerr := s.store.ListWarmLeadLinkedInURLsForUser(ctx, req.CampaignID)
					if kerr != nil {
						known, _ = s.store.ListWarmLeadLinkedInURLs(ctx, req.CampaignID)
					}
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
						// fetchClayLeads already gated once after enrich; re-run is
						// defense-in-depth after dedupe (no soft-pass).
						before := len(leads)
						var skipped []clay.QualifyDecision
						leads, skipped = clay.FilterQualifiedAgainstExport(exp, leads)
						if n := len(skipped); n > 0 {
							s.logger.Info("clay company-fit gate",
								"dropped", n, "kept", len(leads), "of", before,
								"competitors_rejected", funnel.CompetitorsRejected,
								"about_success_pct", funnel.AboutSuccessPct)
							if clayNote == "" {
								clayNote = fmt.Sprintf("company-fit gate dropped %d of %d", n, before)
							}
						}
						funnel.KeptAfterGate = len(leads)
					} else {
						funnel.KeptAfterGate = 0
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
				// Funnel metrics (acceptance criteria reporting).
				"candidates_pulled":      funnel.CandidatesPulled,
				"about_success_pct":      funnel.AboutSuccessPct,
				"about_ok":               funnel.AboutOK,
				"about_attempted":        funnel.AboutAttempted,
				"kept_after_gate":        funnel.KeptAfterGate,
				"competitors_rejected":   funnel.CompetitorsRejected,
				"gate_dropped":           funnel.GateDropped,
				"priority": []string{
					"job_change", "hiring", // hiring = Matches your ICP
				},
			}
			if unipileResult != nil {
				result["discovery"] = "unipile"
				result["unipile"] = unipileResult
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

// discoveryFunnelStats is reported on every discovery / launch run so we can
// verify volume comes from more candidates + better About, not a soft gate.
type discoveryFunnelStats struct {
	CandidatesPulled     int     `json:"candidates_pulled"`
	AboutAttempted       int     `json:"about_attempted"`
	AboutOK              int     `json:"about_ok"`
	AboutSuccessPct      float64 `json:"about_success_pct"`
	KeptAfterGate        int     `json:"kept_after_gate"`
	GateDropped          int     `json:"gate_dropped"`
	CompetitorsRejected  int     `json:"competitors_rejected"`
}

// fetchClayLeads pulls REAL people via Clay Public API (people search).
// Soft-skips on auth errors so launch still completes with a clear clay_note.
func (s *server) fetchClayLeads(ctx context.Context, exp *clay.ExportRequest) ([]clay.PersonLead, string, discoveryFunnelStats) {
	var stats discoveryFunnelStats
	client := clay.NewEnvClient()
	if !client.LiveConfigured() {
		return nil, clay.ConfigHint(), stats
	}

	// Prefer Public API path when key present - validate first for clear UI error.
	if client.APIKey != "" {
		pc := clay.NewPublicClient(client.APIKey)
		if err := pc.Ping(ctx); err != nil {
			s.logger.Info("clay public api auth failed", "error", err.Error())
			return nil, err.Error(), stats
		}
	}

	found, err := client.FindLeads(ctx, exp)
	if err != nil {
		s.logger.Info("clay find failed", "error", err.Error())
		return nil, "People search failed: " + err.Error(), stats
	}
	stats.CandidatesPulled = len(found)
	if len(found) == 0 {
		return nil, "No people found for this ICP - widen titles/regions or check search credits. " + clay.ConfigHint(), stats
	}
	// Homepage / LinkedIn / search-snippet About — required for fail-closed
	// need_trigger / end_market filters (and company classification).
	aboutOK := s.enrichClayLeadsAbout(ctx, found)
	stats.AboutAttempted = len(found)
	stats.AboutOK = aboutOK
	if stats.AboutAttempted > 0 {
		stats.AboutSuccessPct = float64(aboutOK) * 100 / float64(stats.AboutAttempted)
	}
	// Strict company-fit + title gate after firmographics/about (no soft-pass).
	before := len(found)
	found, skipped := clay.FilterQualifiedAgainstExport(exp, found)
	stats.KeptAfterGate = len(found)
	stats.GateDropped = before - len(found)
	stats.CompetitorsRejected = countCompetitorRejects(skipped)
	note := fmt.Sprintf(
		"pulled=%d about_ok=%d (%.0f%%) kept=%d competitors_rejected=%d gate_dropped=%d",
		stats.CandidatesPulled, stats.AboutOK, stats.AboutSuccessPct,
		stats.KeptAfterGate, stats.CompetitorsRejected, stats.GateDropped,
	)
	s.logger.Info("discovery funnel",
		"candidates_pulled", stats.CandidatesPulled,
		"about_success_pct", stats.AboutSuccessPct,
		"kept_after_gate", stats.KeptAfterGate,
		"competitors_rejected", stats.CompetitorsRejected,
		"gate_dropped", stats.GateDropped,
	)
	if len(found) == 0 {
		return nil, note + " - all failed company/person fit. " + clay.ConfigHint(), stats
	}
	// Cap after gate so we still keep all qualified up to MaxLeads (default 600).
	return clay.CapLeads(found, exp.MaxLeads), note, stats
}

func countCompetitorRejects(skipped []clay.QualifyDecision) int {
	n := 0
	for _, d := range skipped {
		blob := strings.ToLower(d.Label + " " + strings.Join(d.FailReasons, " "))
		if strings.Contains(blob, "competitor") {
			n++
		}
	}
	return n
}

// enrichClayLeadsAbout fills empty CompanyDescription from:
//  1. permanent company_registry / process cache (never re-scrape)
//  2. homepage (shortener-resolved)
//  3. LinkedIn company About
//  4. search-snippet fallback
// Returns how many leads end with usable About (≥50 chars).
func (s *server) enrichClayLeadsAbout(ctx context.Context, leads []clay.PersonLead) int {
	if len(leads) == 0 {
		return 0
	}

	// Resolve company_ids and seed permanent cache from DB.
	ids := make([]string, 0, len(leads))
	idByIdx := make([]string, len(leads))
	for i, l := range leads {
		id := companyclass.ResolveID(l.CompanyLinkedInURL, l.CompanyDomain, l.CompanyName)
		idByIdx[i] = id
		if id != "" {
			ids = append(ids, id)
		}
	}
	if s.store != nil {
		if cached, err := s.store.GetCompanyRegistryAbouts(ctx, ids); err == nil && len(cached) > 0 {
			companyclass.SeedCachedAbouts(cached)
			for i := range leads {
				if companyclass.HasUsableAbout(leads[i].CompanyDescription) {
					continue
				}
				if about, ok := cached[idByIdx[i]]; ok {
					leads[i].CompanyDescription = about
				}
			}
		}
	}

	type key struct{ dom, name, id string }
	runCache := map[key]string{}
	var mu sync.Mutex
	sem := make(chan struct{}, 6) // slightly higher for 500–1000 candidates
	var wg sync.WaitGroup
	for i := range leads {
		if companyclass.HasUsableAbout(leads[i].CompanyDescription) {
			// Persist Clay-provided about so future runs skip scrape.
			if id := idByIdx[i]; id != "" {
				companyclass.StoreCachedAbout(id, leads[i].CompanyDescription)
				if s.store != nil {
					_ = s.store.SaveCompanyAbout(ctx, id, leads[i].CompanyName, leads[i].CompanyDomain, leads[i].CompanyDescription)
				}
			}
			continue
		}
		// Permanent process cache.
		if id := idByIdx[i]; id != "" {
			if about, ok := companyclass.CachedAbout(id); ok {
				leads[i].CompanyDescription = about
				continue
			}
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
			// Keep raw shortener host so EnrichAbout can resolve redirects.
			if dom == "" {
				dom = strings.TrimSpace(leads[i].CompanyDomain)
			}
			name := strings.TrimSpace(leads[i].CompanyName)
			id := idByIdx[i]
			k := key{dom, strings.ToLower(name), id}
			mu.Lock()
			if about, ok := runCache[k]; ok {
				if about != "" {
					leads[i].CompanyDescription = about
				}
				mu.Unlock()
				return
			}
			mu.Unlock()
			in := companyclass.Input{
				CompanyID:   id,
				Name:        name,
				Domain:      dom,
				SourceURL:   strings.TrimSpace(leads[i].CompanyLinkedInURL),
				Description: strings.TrimSpace(leads[i].CompanyDescription),
			}
			companyclass.EnrichAbout(ctx, &in)
			about := strings.TrimSpace(in.Description)
			mu.Lock()
			runCache[k] = about
			if about != "" {
				leads[i].CompanyDescription = about
				if in.Domain != "" && companyclass.NormalizeDomain(in.Domain) != "" {
					leads[i].CompanyDomain = in.Domain
				}
			}
			mu.Unlock()
			if id != "" && companyclass.HasUsableAbout(about) && s.store != nil {
				_ = s.store.SaveCompanyAbout(ctx, id, name, in.Domain, about)
			}
		}()
	}
	wg.Wait()

	ok := 0
	for i := range leads {
		if companyclass.HasUsableAbout(leads[i].CompanyDescription) {
			ok++
		}
	}
	return ok
}


