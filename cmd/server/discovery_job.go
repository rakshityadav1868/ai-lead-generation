package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/contacts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/enrichment"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/session"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providerbridge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
	"github.com/rakshityadav1868/ai-lead-generation/internal/pipeline"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

type discoveryRequest struct {
	UserID       string `json:"user_id"`
	CampaignID   string `json:"campaign_id"`
	MaxCompanies int    `json:"max_companies"`
	// Preview runs a fast, limited pass — only the first MaxQueries search
	// queries and MaxCompanies companies — so the UI can show a few real,
	// fully-enriched-and-qualified leads before committing to the full run.
	Preview    bool `json:"preview"`
	MaxQueries int  `json:"max_queries"`
}

// handleDiscoveryRun executes the full streaming discovery pipeline for the
// campaign's saved LeadSearchPlan: crawl planner queries, enrich companies,
// discover decision makers, qualify each lead with AI — persisting everything
// into companies / people / qualifications as it completes.
func (s *server) handleDiscoveryRun(w http.ResponseWriter, r *http.Request) {
	ForceLoadDotEnv(".env")
	var req discoveryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	kind := "discovery"
	timeout := 4 * time.Hour
	if req.Preview {
		kind = "discovery_preview"
		timeout = 20 * time.Minute
		if req.MaxQueries <= 0 {
			req.MaxQueries = 4
		}
		if req.MaxCompanies <= 0 {
			req.MaxCompanies = 10
		}
	}
	stages := []store.JobStage{
		{Key: "prepare", Label: "Preparing search session"},
		{Key: "companies", Label: "Finding companies"},
		{Key: "people", Label: "Finding decision makers"},
		{Key: "qualify", Label: "Scoring qualification"},
		{Key: "persist", Label: "Saving results"},
	}
	jobID, err := s.runJob(req.UserID, req.CampaignID, kind, stages, timeout,
		func(ctx context.Context, jobID string) (any, error) {
			return s.runDiscovery(ctx, jobID, req)
		})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID})
}

func (s *server) runDiscovery(ctx context.Context, jobID string, req discoveryRequest) (any, error) {
	s.stage(jobID, "prepare", "Loading your lead search plan…", 2)

	plan, err := s.store.GetLatestLeadSearchPlan(ctx, req.CampaignID)
	if err != nil {
		return nil, fmt.Errorf("no lead search plan found — complete the planner step first: %w", err)
	}

	// Limit queries in preview mode to keep onboarding discovery fast
	if req.Preview {
		maxQueries := req.MaxQueries
		if maxQueries <= 0 {
			maxQueries = 5
		}
		if len(plan.SearchQueries) > maxQueries {
			plan.SearchQueries = plan.SearchQueries[:maxQueries]
		}
	}

	// The LinkedIn discovery engine only executes queries whose source is
	// linkedin_company / linkedin_posts and silently drops everything else. The
	// planner frequently tags queries "web", which would leave the engine with
	// zero queries to run (0 companies found). Coerce any non-LinkedIn source to
	// a LinkedIn company search so the query text actually runs.
	for i := range plan.SearchQueries {
		switch plan.SearchQueries[i].Source {
		case planner.SourceLinkedInCompany, planner.SourceLinkedInPosts:
			// already runnable
		default:
			plan.SearchQueries[i].Source = planner.SourceLinkedInCompany
		}
	}

	cfg, profileID, err := s.store.GetCampaignConfig(ctx, req.CampaignID)
	if err != nil {
		return nil, err
	}
	profile, err := s.store.GetBusinessProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}

	chromeProfile := s.chromeProfile
	if chromeProfile == "" {
		home, err := os.UserHomeDir()
		if err == nil {
			chromeProfile = filepath.Join(home, ".ai-lead-generation", "chrome-profile")
		}
	}

	// ── Account Pool Setup ───────────────────────────────────────────────────
	var accounts []string
	userLiAt := strings.TrimSpace(os.Getenv("LINKEDIN_LI_AT"))
	if userLiAt != "" {
		accounts = append(accounts, userLiAt)
	}
	sysEnv := os.Getenv("SYSTEM_LINKEDIN_LI_ATS")
	if sysEnv != "" {
		for _, token := range strings.Split(sysEnv, ",") {
			token = strings.TrimSpace(token)
			if token != "" {
				accounts = append(accounts, token)
			}
		}
	}
	if len(accounts) == 0 {
		accounts = []string{""}
	}

	runAccounts := accounts

	// ── Engines ──────────────────────────────────────────────────────────────
	discoCfg := discovery.DefaultConfig(s.provider)
	if req.MaxCompanies > 0 {
		discoCfg.MaxCompanies = req.MaxCompanies
	}
	discoCfg.ModelName = s.model
	discoCfg.BrowserEngine = s.browserEngine
	discoCfg.Headless = s.headless
	discoCfg.ChromeProfile = chromeProfile
	discoCfg.FirefoxProfile = s.firefoxProfile

	// Preview: aggressively trim the crawl so a handful of leads land fast
	// (target well under 2 min). One search page, near-zero polite delays, and
	// tight LinkedIn request spacing — acceptable because it's a tiny one-off
	// pass; the full run keeps the conservative anti-ban defaults.
	if req.Preview {
		discoCfg.ResultsPerQuery = 4
		discoCfg.Search.MaxPages = 1
		discoCfg.Search.MinDelay = 0
		discoCfg.Search.MaxDelay = 1
		discoCfg.MaximumPagesPerQuery = 1
		discoCfg.MaximumRuntime = 2 * time.Minute
		discoCfg.LinkedInRequestInterval = 1500 * time.Millisecond
		discoCfg.RequestJitter = 500 * time.Millisecond
		discoCfg.RequestJitterMin = 100 * time.Millisecond
		discoCfg.RequestJitterMax = 400 * time.Millisecond
		discoCfg.RateLimitRPS = 3
		discoCfg.RateLimitBurst = 3
	}

	// Contacts is an extra network stage (verified emails/handles). The preview
	// only needs the best decision-maker from people discovery, so skip it.
	var contactStage pipeline.ContactDiscoverer
	if !req.Preview {
		contactsCfg := contacts.DefaultConfig(s.provider)
		contactsCfg.ModelName = s.model
		contactsEngine, err := contacts.NewEngine(contactsCfg, s.logger, nil)
		if err != nil {
			return nil, fmt.Errorf("init contacts engine: %w", err)
		}
		contactStage = contactsEngine
	}

	peopleCfg := people.DefaultConfig()
	peopleCfg.Roles = rolesFromCampaign(cfg.DecisionMakerRoles)
	if req.Preview {
		// The people stage (the "Finding decision makers" step) dominates preview
		// time: up to 6 pages × 20s timeout per company. Cap it hard.
		peopleCfg.MaxPagesPerCompany = 2
		peopleCfg.FetchTimeout = 8 * time.Second
		peopleCfg.Workers = 2 // pipeline already fans out across companies
	}
	peopleEngine, err := people.NewEngine(peopleCfg, s.logger)
	if err != nil {
		return nil, fmt.Errorf("init people engine: %w", err)
	}

	// Cancelable stream context so preview can stop discovery the moment it has
	// enough qualified leads. Created here because the provider layer (below) runs
	// under it too.
	streamCtx, cancelStream := context.WithCancel(ctx)
	defer cancelStream()

	// ── Discovery Engine = Orchestrator (single path) ──────────────────────────
	// The Discovery Engine no longer owns browser scraping — it owns orchestration.
	// It routes the ICP to whichever providers satisfy each capability (Apollo,
	// HarvestAPI, website/news/GitHub, and — only where a browser can actually run
	// — the legacy browser crawler), merges + dedupes them, and serves the People
	// stage from what they found (falling back to the HTTP people engine). The AI
	// Qualification + Outreach engines downstream stay completely unchanged.
	reg := providerbridge.BuildRegistryFromEnv(s.logger)

	// The browser crawler is just one provider now, registered ONLY where it can
	// run: never on Vercel (which sets VERCEL=1) and not when explicitly disabled.
	// Everywhere else it joins the same merge as every other source.
	browserAvailable := os.Getenv("VERCEL") == "" &&
		!strings.EqualFold(os.Getenv("PROVIDER_DISABLE_BROWSER"), "true")
	if browserAvailable {
		reg.Register(providerbridge.NewLegacyProvider(
			func(runCtx context.Context, _ provider.ICP) ([]merge.CandidateCompany, error) {
				return s.browserDiscover(runCtx, jobID, plan, runAccounts, chromeProfile, userLiAt, discoCfg)
			}))
	}

	s.stage(jobID, "companies", "Running discovery across providers…", 6)
	provBridge, pm := providerbridge.Run(streamCtx, plan, reg, s.logger)
	peopleStage := provBridge.People(peopleEngine) // provider people, HTTP engine as fallback
	s.logger.Info("discovery orchestration complete",
		"providers_invoked", pm.ProvidersInvoked, "provider_errors", pm.ProviderErrors,
		"companies", pm.MergedCompanies, "people", pm.MergedPeople,
		"est_cost_usd", pm.EstimatedCost, "duration", pm.Duration)

	enrichTimeout := 30 * time.Second
	// Preview processes ~12 companies but must land in under 2 min, so fan the
	// graph-free stages out across several workers. The full run stays serial (its
	// throughput is governed by the discovery engine's own concurrency).
	pipelineWorkers := 1
	if req.Preview {
		enrichTimeout = 12 * time.Second
		// 3 workers balances speed against the LLM provider's per-minute rate
		// limit — 5+ bursts enough enrichment/qualification calls to get 429'd.
		pipelineWorkers = 3
	}

	pl := pipeline.New(pipeline.Config{
		Enrichment:          enrichment.NewEnrichmentEngine(s.provider, enrichTimeout),
		People:              peopleStage,
		Qualification:       qualification.New(s.provider),
		Contacts:            contactStage,
		BusinessDescription: businessDescription(profile),
		ICP:                 icpFromCampaign(cfg.IdealCustomer.Industries, cfg.DecisionMakerRoles, cfg.IdealCustomer.Countries, companySizeStrings(cfg)),
		ModelName:           s.model,
		OutputGraph:         graph.NewKnowledgeGraph(profile.WebsiteURL),
		WorkerCount:         pipelineWorkers,
		// HarvestAPI (our only working people source right now) returns people with a
		// company name + LinkedIn URL but NO website domain. The strict AI gate can't
		// enrich/qualify a domain-less company, so it silently drops every lead → 0
		// results. Keep all companies so those real, role-matched people surface; the
		// people stage (TargetRoles) is what actually filters quality here. Revert to
		// `false` once a domain-carrying source (e.g. paid Apollo) is wired in.
		KeepAllCompanies:    true,
		TargetRoles:         cfg.DecisionMakerRoles, // pick the CEO/CTO/… the user selected
		Logger:              s.logger,
	})

	// ── Stream + consume ─────────────────────────────────────────────────────
	s.stage(jobID, "companies", "Finding companies…", 8)

	var mu sync.Mutex
	companiesFound, qualifiedCount := 0, 0
	var leads []pipeline.QualifiedLead

	emit := func(lead pipeline.QualifiedLead) {
		mu.Lock()
		leads = append(leads, lead)
		if strings.EqualFold(string(lead.Qualification.Decision), "QUALIFIED") ||
			strings.EqualFold(string(lead.Qualification.Decision), "HOT_LEAD") {
			qualifiedCount++
		}
		q, c := qualifiedCount, companiesFound
		shouldCancel := req.Preview && q >= 5
		mu.Unlock()

		if shouldCancel {
			cancelStream()
		}

		s.stageLabel(jobID, fmt.Sprintf("Scoring qualification… %d companies · %d qualified leads", c, q),
			min(20+len(leads), 90))
	}

	batchCh := make(chan discovery.DiscoveryBatch)
	errCh := make(chan error, 1)

	go func() {
		defer close(batchCh)
		defer close(errCh)

		// The Discovery Engine (orchestrator) has already run every provider —
		// merging + deduplicating companies and attaching ICP-matched people. On
		// non-serverless hosts the browser crawler participated as just another
		// provider inside that same merge. Emit the single resulting batch.
		select {
		case batchCh <- provBridge.Batch(plan.Goal):
		case <-streamCtx.Done():
		}
	}()

	companyCap := 0
	if req.Preview {
		companyCap = 10 // preview processes at most 10 candidates total
	}

	// Count companies as batches arrive while forwarding them to the consumer.
	// Once the preview cap is hit we truncate, tell the engine to stop, and keep
	// draining batchCh so the producer never blocks on a send.
	counted := make(chan discovery.DiscoveryBatch)
	go func() {
		defer close(counted)
		forwarded := 0
		capReached := false
		for batch := range batchCh {
			if capReached {
				continue // drain remaining batches without forwarding
			}

			// Filter out massive companies during preview if the user hasn't explicitly
			// selected only Enterprise as their target size.
			if req.Preview {
				filtered := make([]discovery.DiscoveryCandidate, 0, len(batch.Candidates))
				for _, cand := range batch.Candidates {
					empCount := strings.ToLower(cand.Company.EmployeeCount)
					isMassive := strings.Contains(empCount, "10000+") ||
						strings.Contains(empCount, "5000+") ||
						strings.Contains(empCount, "over 5000") ||
						strings.Contains(empCount, "over 10,000") ||
						strings.Contains(empCount, "over 250,000") ||
						strings.Contains(empCount, "10,001+")

					onlyEnt := false
					if cfg != nil && len(cfg.IdealCustomer.CompanySizes) > 0 {
						hasSMBOrMid := false
						for _, sz := range cfg.IdealCustomer.CompanySizes {
							szLower := strings.ToLower(string(sz))
							if strings.Contains(szLower, "smb") || strings.Contains(szLower, "mid") || strings.Contains(szLower, "medium") {
								hasSMBOrMid = true
							}
						}
						onlyEnt = !hasSMBOrMid
					}

					if isMassive && !onlyEnt {
						s.logger.Info("preview: skipping massive company to prioritize smaller leads", "company", cand.Company.Name, "employees", cand.Company.EmployeeCount)
						continue
					}
					filtered = append(filtered, cand)
				}
				batch.Candidates = filtered
			}

			if companyCap > 0 && forwarded+len(batch.Candidates) >= companyCap {
				if forwarded+len(batch.Candidates) > companyCap {
					batch.Candidates = batch.Candidates[:companyCap-forwarded]
				}
				capReached = true
			}
			n := len(batch.Candidates)
			if n == 0 {
				continue
			}
			forwarded += n
			mu.Lock()
			companiesFound += n
			c := companiesFound
			mu.Unlock()
			s.stageLabel(jobID, fmt.Sprintf("Finding decision makers… %d companies found", c), 0)
			s.stage(jobID, "people", fmt.Sprintf("Finding decision makers… %d companies found", c), min(15+c/2, 60))
			counted <- batch
		}
	}()

	var wg sync.WaitGroup
	var outGraph *graph.KnowledgeGraph
	var consumeErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		outGraph, consumeErr = pl.Consume(ctx, counted, emit)
	}()

	streamErr := <-errCh
	wg.Wait()
	if consumeErr != nil {
		return nil, fmt.Errorf("pipeline error: %w", consumeErr)
	}
	if streamErr != nil && len(leads) == 0 && companiesFound == 0 {
		return nil, fmt.Errorf("discovery error: %w", streamErr)
	}

	// ── Persist everything ───────────────────────────────────────────────────
	s.stage(jobID, "persist", "Saving companies, people and qualifications…", 92)
	persistCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	if outGraph != nil {
		if _, err := s.store.SaveDiscoveryGraph(persistCtx, req.CampaignID, outGraph); err != nil {
			return nil, fmt.Errorf("save companies: %w", err)
		}
	}
	for _, lead := range leads {
		if len(lead.People) > 0 {
			res := &people.PeopleResult{
				Companies: []people.CompanyPeople{{
					CompanyID:   firstNonEmptyStr(lead.Company.LinkedInURL, lead.Company.Website, lead.Company.Name),
					CompanyName: lead.Company.Name,
					Website:     lead.Company.Website,
					Status:      "ok",
					People:      lead.People,
				}},
				GeneratedAt: time.Now(),
			}
			if _, err := s.store.SavePeopleResult(persistCtx, req.CampaignID, res); err != nil {
				s.logger.Warn("save people failed", "company", lead.Company.Name, "error", err)
			}
		}
		dbLead := store.QualifiedLead{
			Company: companySummary(lead),
			Result:  leadResult(lead),
		}
		if _, err := s.store.SaveQualifiedLeads(persistCtx, req.CampaignID, []store.QualifiedLead{dbLead}); err != nil {
			s.logger.Warn("save qualification failed", "company", lead.Company.Name, "error", err)
		}
	}

	// Generate first drafts and refresh stats if it's the full discovery run (not preview)
	if !req.Preview {
		s.stage(jobID, "persist", "Generating first drafts for top leads…", 95)
		maxDrafts := 5
		topLeads, err := s.store.TopQualifiedLeads(persistCtx, req.CampaignID, maxDrafts)
		if err == nil && len(topLeads) > 0 {
			profileBriefText := ""
			if _, profileID, err := s.store.GetCampaignConfig(persistCtx, req.CampaignID); err == nil && profileID != "" {
				if profile, err := s.store.GetBusinessProfile(persistCtx, profileID); err == nil {
					profileBriefText = profileBrief(profile)
				}
			}

			drafted := 0
			for _, lead := range topLeads {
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

				if err := s.completeJSON(persistCtx, system, user, &draft); err != nil {
					s.logger.Warn("draft generation failed during discovery", "company", lead.CompanyName, "error", err)
					continue
				}
				if err := s.store.SaveFirstDraft(persistCtx, req.CampaignID, lead, draft.Subject, draft.Body); err != nil {
					s.logger.Warn("draft save failed during discovery", "company", lead.CompanyName, "error", err)
					continue
				}
				drafted++
			}
			s.logger.Info("auto-generated drafts at end of discovery", "count", drafted)
		}
		// Refresh agent stats to reflect all leads & drafts found
		_ = s.store.RefreshAgentStats(persistCtx, req.CampaignID, "GTM Agent")

		// Auto-send LinkedIn connection invitations to the contacts that just became
		// visible in the UI. Fire-and-forget: it runs as its own paced, capped job so
		// it never blocks discovery completion.
		if _, err := s.startLinkedInInviteJob(req.UserID, req.CampaignID); err != nil {
			s.logger.Warn("failed to start linkedin invite job", "campaign", req.CampaignID, "error", err)
		}
	}

	summary, err := s.store.GetDiscoverySummary(persistCtx, req.CampaignID)
	if err != nil {
		return nil, err
	}
	return summary, nil
}

// browserDiscover is the legacy LinkedIn browser crawler, now packaged as the
// runner behind the Discovery Engine's browser Provider. It runs the multi-
// account pool + session validation + streaming engine exactly as before, but
// COLLECTS the discovered companies into a slice instead of streaming them —
// because the orchestrator merges every provider's output before the pipeline
// runs. It is only ever invoked where a browser can actually run (never Vercel).
func (s *server) browserDiscover(ctx context.Context, jobID string, plan *planner.LeadSearchPlan, runAccounts []string, chromeProfile, userLiAt string, discoCfg discovery.Config) ([]merge.CandidateCompany, error) {
	var collected []merge.CandidateCompany

	chunks := divideQueriesIntoChunks(plan.SearchQueries, len(runAccounts))
	for idx, chunk := range chunks {
		if ctx.Err() != nil {
			break
		}

		var b browser.Browser
		var err error
		validated := false
		var lastValErr error

		for attempt := 0; attempt < len(runAccounts); attempt++ {
			if ctx.Err() != nil {
				break
			}
			activeTokenIdx := (idx + attempt) % len(runAccounts)
			token := runAccounts[activeTokenIdx]

			s.logger.Info("attempting segment login", "chunk_index", idx, "attempt", attempt, "using_system_account", token != userLiAt && token != "")
			s.stage(jobID, "prepare", fmt.Sprintf("Starting browser session (%d/%d, attempt %d)...", idx+1, len(chunks), attempt+1), 4)

			b, err = s.launchBrowser(chromeProfile)
			if err != nil {
				lastValErr = fmt.Errorf("could not start browser: %w", err)
				continue
			}

			if strings.ToLower(os.Getenv("MOCK_LINKEDIN")) == "true" || token == "" {
				validated = true
				break
			}

			sm := session.NewSessionManager(chromeProfile, true)
			s.stage(jobID, "prepare", fmt.Sprintf("Validating LinkedIn session (%d/%d, attempt %d)...", idx+1, len(chunks), attempt+1), 6)
			if err = sm.ValidateWithToken(b, token); err == nil {
				validated = true
				break
			} else {
				s.logger.Warn("LinkedIn validation failed, trying next pool account", "chunk_index", idx, "attempt", attempt, "error", err)
				lastValErr = err
				b.Close()
			}
		}

		if !validated {
			return collected, fmt.Errorf("all accounts in pool failed validation for segment %d: %w", idx, lastValErr)
		}

		subPlan := &planner.LeadSearchPlan{
			PlanID:             plan.PlanID,
			CampaignID:         plan.CampaignID,
			BusinessName:       plan.BusinessName,
			Goal:               plan.Goal,
			GeneratedAt:        plan.GeneratedAt,
			Generator:          plan.Generator,
			SearchRegions:      plan.SearchRegions,
			SearchSources:      plan.SearchSources,
			TargetIndustries:   plan.TargetIndustries,
			TargetCompanySizes: plan.TargetCompanySizes,
			DecisionMakerRoles: plan.DecisionMakerRoles,
			BuyingSignals:      plan.BuyingSignals,
			Filters:            plan.Filters,
			SearchQueries:      chunk,
		}

		engine := discovery.NewEngine(discoCfg, b, s.logger, false)
		subBatchCh, subErrCh := engine.Stream(ctx, subPlan, &graph.KnowledgeGraph{}, discovery.PipelineConfig{
			DiscoveryBatchSize: discovery.DefaultDiscoveryBatchSize,
		})
		for batch := range subBatchCh {
			for _, cand := range batch.Candidates {
				collected = append(collected, cand.Company)
			}
		}
		engine.Close()
		b.Close()

		select {
		case err := <-subErrCh:
			if err != nil {
				return collected, err
			}
		default:
		}
	}
	return collected, nil
}

func (s *server) launchBrowser(chromeProfile string) (browser.Browser, error) {
	switch strings.ToLower(strings.TrimSpace(s.browserEngine)) {
	case "firefox":
		return browser.NewFirefoxBrowser(s.headless, os.Getenv("LINKEDIN_LI_AT"), s.firefoxProfile)
	default:
		return browser.NewChromedpBrowser(s.headless, chromeProfile)
	}
}

func businessDescription(p *business.BusinessProfile) string {
	parts := []string{p.Description}
	if len(p.PainPoints) > 0 {
		parts = append(parts, "Solves: "+strings.Join(p.PainPoints, "; "))
	}
	if len(p.UseCases) > 0 {
		parts = append(parts, "Use cases: "+strings.Join(p.UseCases, "; "))
	}
	desc := strings.TrimSpace(strings.Join(parts, " "))
	if desc == "" {
		desc = p.Name + " — " + p.Tagline
	}
	return desc
}

func companySummary(lead pipeline.QualifiedLead) qualification.CompanySummary {
	c := lead.Company
	return qualification.CompanySummary{
		Name:          c.Name,
		LinkedInURL:   c.LinkedInURL,
		Website:       c.Website,
		About:         c.About,
		Description:   c.Description,
		Industry:      c.Industry,
		Employees:     c.EmployeeCount,
		Location:      firstNonEmptyStr(c.Headquarters, c.Location),
		Specialties:   c.Specialities,
		Founded:       c.Founded,
		CompanyType:   c.CompanyType,
		BuyingSignals: lead.BuyingSignals,
		Signals:       c.Signals,
	}
}

func leadResult(lead pipeline.QualifiedLead) *qualification.LeadResult {
	r := &qualification.LeadResult{
		Company:      lead.Qualification,
		CompanyScore: lead.CompanyScore,
		PeopleScore:  lead.PeopleScore,
		OverallScore: lead.OverallScore,
		BestContact:  lead.BestContact,
		Explanation:  lead.Explanation,
	}
	if lead.Qualification != nil {
		r.Reasoning = lead.Qualification.Reasoning
	}
	r.OutreachContext = lead.OutreachContext
	return r
}

func companySizeStrings(cfg *campaign.CampaignConfig) []string {
	out := make([]string, 0, len(cfg.IdealCustomer.CompanySizes))
	for _, sz := range cfg.IdealCustomer.CompanySizes {
		out = append(out, string(sz))
	}
	return out
}

func rolesFromCampaign(roles []string) []string {
	if len(roles) == 0 {
		return people.DefaultRoles
	}
	return roles
}

func icpFromCampaign(industries, roles, countries, sizes []string) ltypes.CustomerUnderstanding {
	return ltypes.CustomerUnderstanding{
		PrimaryICP:     strings.Join(industries, ", "),
		CompanySizes:   strings.Join(sizes, ", "),
		Geographies:    strings.Join(countries, ", "),
		DecisionMakers: strings.Join(roles, ", "),
	}
}

func firstNonEmptyStr(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func divideQueriesIntoChunks(queries []planner.SearchQuery, numAccounts int) [][]planner.SearchQuery {
	if len(queries) == 0 {
		return nil
	}
	if numAccounts <= 0 {
		numAccounts = 1
	}
	chunkSize := (len(queries) + numAccounts - 1) / numAccounts
	if chunkSize <= 0 {
		chunkSize = 1
	}
	var chunks [][]planner.SearchQuery
	for i := 0; i < len(queries); i += chunkSize {
		end := i + chunkSize
		if end > len(queries) {
			end = len(queries)
		}
		chunks = append(chunks, queries[i:end])
	}
	return chunks
}
