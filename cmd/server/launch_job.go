package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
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

			s.stage(jobID, "clay_export", "Building optimized ICP query…", 18)
			cfg, profileID, cfgErr := s.store.GetCampaignConfig(ctx, req.CampaignID)
			if cfgErr != nil {
				clayNote = "campaign ICP load failed: " + cfgErr.Error()
				s.logger.Warn("clay export skip", "error", cfgErr)
			} else {
				opt := clay.OptionsFromEnv()
				// Keep target 40–50 leads (1 person per company). Company pull
				// is ≈ keep target (≤50) inside SearchCompanyFirst — same order.
				opt.MaxLeads = clay.KeepLeadsTarget(opt.MaxLeads)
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
						fmt.Sprintf("Clay company-first (≤50 cos) → buyers only → 1 person/co → keep %d…", exp.MaxLeads),
						30)

					// Clay-only pull; early-ingest hook surfaces people as batches finish.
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
						// Defense-in-depth gate (batch path already gated once).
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
						// Final ingest (micro-batches may have already written some rows).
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
				"discovery":        "clay_company_first",
				// Funnel metrics (acceptance criteria — log every run).
				"companies_pulled":     funnel.CompaniesPulled,
				"companies_qualified":  funnel.CompaniesQualified,
				"competitors_flagged":  funnel.CompetitorsFlagged,
				"people_pulled":        funnel.PeoplePulled,
				"candidates_pulled":    funnel.CandidatesPulled,
				"about_success_pct":    funnel.AboutSuccessPct,
				"about_ok":             funnel.AboutOK,
				"about_attempted":      funnel.AboutAttempted,
				"kept_after_gate":      funnel.KeptAfterGate,
				"competitors_rejected": funnel.CompetitorsRejected,
				"gate_dropped":         funnel.GateDropped,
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

// discoveryFunnelStats is reported on every discovery / launch run so we can
// verify volume comes from more qualified accounts + better About, not a soft gate.
// Acceptance criteria (log every run):
//
//	companies_pulled, companies_qualified, competitors_flagged,
//	people_pulled, about_success_pct, kept_after_gate
type discoveryFunnelStats struct {
	CandidatesPulled    int     `json:"candidates_pulled"`
	CompaniesPulled     int     `json:"companies_pulled"`
	CompaniesQualified  int     `json:"companies_qualified"`
	CompetitorsFlagged  int     `json:"competitors_flagged"`
	PeoplePulled        int     `json:"people_pulled"`
	AboutAttempted      int     `json:"about_attempted"`
	AboutOK             int     `json:"about_ok"`
	AboutSuccessPct     float64 `json:"about_success_pct"`
	KeptAfterGate       int     `json:"kept_after_gate"`
	GateDropped         int     `json:"gate_dropped"`
	CompetitorsRejected int     `json:"competitors_rejected"`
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

	// Account-first small budget (≤50 cos): qualify buyers (not competitors) →
	// people → gate → optional early ingest until keep 40–50.
	var found []clay.PersonLead
	var err error
	if client.APIKey != "" && clay.CompanyFirstEnabledForTest() {
		pc := clay.NewPublicClient(client.APIKey)
		if client.HTTP != nil {
			pc.HTTP = client.HTTP
		}
		limit := clay.KeepLeadsTarget(exp.MaxLeads)
		var cfStats clay.CompanyFirstStats
		var keptTotal int
		var gateDroppedTotal int
		aboutClay, aboutCache, aboutNone := 0, 0, 0

		found, cfStats, err = pc.SearchCompanyFirstWithOpts(ctx, exp, limit, clay.CompanyFirstOpts{
			// After each 20–30 company batch: accept Clay About, strict gate,
			// ingest so Contacts UI fills while the next batch is pulling.
			OnPeopleBatch: func(batch []clay.PersonLead) {
				if len(batch) == 0 {
					return
				}
				ok, bySrc := s.acceptClayCompanyAbout(ctx, batch)
				aboutClay += bySrc[companyclass.AboutSourceClay]
				aboutCache += bySrc[companyclass.AboutSourceCache]
				aboutNone += bySrc[companyclass.AboutSourceNone]
				_ = ok
				pass, skipped := clay.FilterQualifiedAgainstExport(exp, batch)
				gateDroppedTotal += len(skipped)
				keptTotal += len(pass)
				stats.CompetitorsRejected += countCompetitorRejects(skipped)
				if exp.CampaignID != "" && s.store != nil && len(pass) > 0 {
					n, ierrs := s.store.IngestClayLeads(ctx, exp.CampaignID, pass)
					if len(ierrs) > 0 {
						s.logger.Warn("batch ingest error", "err", ierrs[0].Error())
					}
					// Classify competitors async-ish (same process) without blocking next Clay pull too long.
					go s.shadowClassifyCompaniesForCampaign(context.Background(), exp.CampaignID, pass)
					s.logger.Info("discovery micro-batch surfaced",
						"batch_people", len(batch),
						"kept", len(pass),
						"ingested", n,
						"kept_total", keptTotal)
				}
			},
		})
		stats.CompaniesPulled = cfStats.CompaniesPulled
		stats.CompaniesQualified = cfStats.CompaniesQualified
		stats.CompetitorsFlagged = cfStats.CompetitorsFlagged
		stats.PeoplePulled = cfStats.PeoplePulled
		stats.AboutAttempted = aboutClay + aboutCache + aboutNone
		stats.AboutOK = aboutClay + aboutCache
		if stats.AboutAttempted > 0 {
			stats.AboutSuccessPct = float64(stats.AboutOK) * 100 / float64(stats.AboutAttempted)
		}
		stats.KeptAfterGate = keptTotal
		stats.GateDropped = gateDroppedTotal
		if err != nil {
			s.logger.Info("clay company-first failed", "error", err.Error(),
				"companies_pulled", cfStats.CompaniesPulled,
				"batches", cfStats.BatchesRun,
				"companies_qualified", cfStats.CompaniesQualified)
		}
		// Capped people-search fill when company-first found cos but 0 people
		// (or hard empty). Keep target still ≤50; gate stays strict.
		if len(found) == 0 {
			errMsg := ""
			if err != nil {
				errMsg = err.Error()
			}
			s.logger.Info("clay people fill fallback after company-first",
				"companies_pulled", cfStats.CompaniesPulled,
				"companies_qualified", cfStats.CompaniesQualified,
				"err", errMsg)
			peopleFound, perr := pc.SearchPeople(ctx, exp, limit)
			if perr != nil && len(peopleFound) == 0 {
				if err != nil {
					return nil, "Company-first search failed: " + err.Error() + "; people fill: " + perr.Error(), stats
				}
				return nil, "People search failed: " + perr.Error(), stats
			}
			found = peopleFound
			stats.PeoplePulled = len(found)
			aboutOK, aboutBySource := s.acceptClayCompanyAbout(ctx, found)
			stats.AboutAttempted = len(found)
			stats.AboutOK = aboutOK
			if stats.AboutAttempted > 0 {
				stats.AboutSuccessPct = float64(aboutOK) * 100 / float64(stats.AboutAttempted)
			}
			_ = aboutBySource
			before := len(found)
			var skipped []clay.QualifyDecision
			found, skipped = clay.FilterQualifiedAgainstExport(exp, found)
			stats.KeptAfterGate = len(found)
			stats.GateDropped = before - len(found)
			stats.CompetitorsRejected = countCompetitorRejects(skipped)
			err = nil
		} else if err != nil {
			// Partial success: keep what company-first already produced.
			err = nil
		}
	} else {
		found, err = client.FindLeads(ctx, exp)
		if err != nil {
			s.logger.Info("clay find failed", "error", err.Error())
			return nil, "People search failed: " + err.Error(), stats
		}
		stats.PeoplePulled = len(found)
		// Legacy path: single gate at end.
		aboutOK, aboutBySource := s.acceptClayCompanyAbout(ctx, found)
		stats.AboutAttempted = len(found)
		stats.AboutOK = aboutOK
		if stats.AboutAttempted > 0 {
			stats.AboutSuccessPct = float64(aboutOK) * 100 / float64(stats.AboutAttempted)
		}
		_ = aboutBySource
		before := len(found)
		var skipped []clay.QualifyDecision
		found, skipped = clay.FilterQualifiedAgainstExport(exp, found)
		stats.KeptAfterGate = len(found)
		stats.GateDropped = before - len(found)
		stats.CompetitorsRejected = countCompetitorRejects(skipped)
	}
	stats.CandidatesPulled = len(found)
	if stats.PeoplePulled == 0 {
		stats.PeoplePulled = len(found)
	}
	// Final gate for company-first (batch hook already gated; re-gate is idempotent).
	if client.APIKey != "" && clay.CompanyFirstEnabledForTest() && len(found) > 0 {
		// Ensure About accepted on any rows the hook missed.
		_, _ = s.acceptClayCompanyAbout(ctx, found)
		before := len(found)
		var skipped []clay.QualifyDecision
		found, skipped = clay.FilterQualifiedAgainstExport(exp, found)
		if stats.KeptAfterGate == 0 {
			stats.KeptAfterGate = len(found)
			stats.GateDropped = before - len(found)
			stats.CompetitorsRejected = countCompetitorRejects(skipped)
		}
	}
	note := fmt.Sprintf(
		"companies_pulled=%d companies_qualified=%d competitors_flagged=%d people_pulled=%d about_ok=%d (%.0f%%) kept_after_gate=%d gate_dropped=%d",
		stats.CompaniesPulled, stats.CompaniesQualified, stats.CompetitorsFlagged,
		stats.PeoplePulled, stats.AboutOK, stats.AboutSuccessPct,
		stats.KeptAfterGate, stats.GateDropped,
	)
	s.logger.Info("discovery funnel",
		"companies_pulled", stats.CompaniesPulled,
		"companies_qualified", stats.CompaniesQualified,
		"competitors_flagged", stats.CompetitorsFlagged,
		"people_pulled", stats.PeoplePulled,
		"about_success_pct", stats.AboutSuccessPct,
		"kept_after_gate", stats.KeptAfterGate,
		"competitors_rejected", stats.CompetitorsRejected,
		"gate_dropped", stats.GateDropped,
	)
	if len(found) == 0 {
		return nil, note + " - all failed company/person fit. " + clay.ConfigHint(), stats
	}
	return clay.CapLeads(found, clay.KeepLeadsTarget(exp.MaxLeads)), note, stats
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

// acceptClayCompanyAbout uses ONLY Clay-provided company description (from FIND
// COMPANIES / people firmographics) plus previously cached Clay About rows.
// No network scrape. Returns usable-About count and counts by source label.
func (s *server) acceptClayCompanyAbout(ctx context.Context, leads []clay.PersonLead) (int, map[string]int) {
	bySource := map[string]int{
		companyclass.AboutSourceClay:  0,
		companyclass.AboutSourceCache: 0,
		companyclass.AboutSourceNone:  0,
	}
	if len(leads) == 0 {
		return 0, bySource
	}

	ids := make([]string, 0, len(leads))
	idByIdx := make([]string, len(leads))
	for i, l := range leads {
		id := companyclass.ResolveID(l.CompanyLinkedInURL, l.CompanyDomain, l.CompanyName)
		idByIdx[i] = id
		if id != "" {
			ids = append(ids, id)
		}
	}

	var cached map[string]string
	if s.store != nil {
		if m, err := s.store.GetCompanyRegistryAbouts(ctx, ids); err == nil {
			cached = m
			companyclass.SeedCachedAbouts(m)
		}
	}

	ok := 0
	for i := range leads {
		hadClay := companyclass.HasUsableAbout(leads[i].CompanyDescription)
		if hadClay {
			bySource[companyclass.AboutSourceClay]++
			ok++
			if id := idByIdx[i]; id != "" {
				companyclass.StoreCachedAbout(id, leads[i].CompanyDescription)
				if s.store != nil {
					_ = s.store.SaveCompanyAbout(ctx, id,
						leads[i].CompanyName, leads[i].CompanyDomain, leads[i].CompanyDescription)
				}
			}
			continue
		}
		// Prior Clay-sourced About from registry / process cache only.
		fromCache := false
		if id := idByIdx[i]; id != "" {
			if about, okc := companyclass.CachedAbout(id); okc {
				leads[i].CompanyDescription = about
				fromCache = true
			} else if cached != nil {
				if about, okc := cached[id]; okc && companyclass.HasUsableAbout(about) {
					leads[i].CompanyDescription = about
					fromCache = true
					companyclass.StoreCachedAbout(id, about)
				}
			}
		}
		if companyclass.HasUsableAbout(leads[i].CompanyDescription) {
			bySource[companyclass.AboutSourceCache]++
			ok++
			continue
		}
		// Unverified: empty Clay description — fail-closed at QualifyLead.
		bySource[companyclass.AboutSourceNone]++
		_ = fromCache
	}
	return ok, bySource
}


