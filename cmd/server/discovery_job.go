package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/contacts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/enrichment"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providerbridge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
	"github.com/rakshityadav1868/ai-lead-generation/internal/pipeline"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

// discoveryFlushEvery is how many leads the full run computes + persists per
// wave, so results surface in the UI in batches instead of all at the very end.
const discoveryFlushEvery = 10

type discoveryRequest struct {
	UserID       string `json:"user_id"`
	CampaignID   string `json:"campaign_id"`
	MaxCompanies int    `json:"max_companies"`
	// Preview runs a fast, limited pass - only the first MaxQueries search
	// queries and MaxCompanies companies - so the UI can show a few real,
	// fully-enriched-and-qualified leads before committing to the full run.
	Preview    bool `json:"preview"`
	MaxQueries int  `json:"max_queries"`
}

// handleDiscoveryRun used to run the full crawl/Voyager pipeline. Product
// discovery is Clay-only now - redirect to the mixed Clay batch so callers of
// POST /v1/discovery/run never spin crawlers or Watcher reads.
func (s *server) handleDiscoveryRun(w http.ResponseWriter, r *http.Request) {
	ForceLoadDotEnv(".env")
	var req discoveryRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.CampaignID == "" {
		writeError(w, http.StatusBadRequest, "campaign_id is required")
		return
	}
	// Preview still allowed as a light Clay pull via mixed batch.
	jobID, err := s.startMixedDiscoveryJob(req.UserID, req.CampaignID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to start job: %v", err)
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"job_id": jobID, "mode": "clay_only"})
}

// startDiscoveryJob creates and launches a discovery job (preview or full) for a
// campaign, returning its job id. Shared by the HTTP handler and the background
// lead-sourcing scheduler so both take the exact same pipeline path.
func (s *server) startDiscoveryJob(req discoveryRequest) (string, error) {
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
	return s.runJob(req.UserID, req.CampaignID, kind, stages, timeout,
		func(ctx context.Context, jobID string) (any, error) {
			return s.runDiscovery(ctx, jobID, req)
		})
}

func (s *server) runDiscovery(ctx context.Context, jobID string, req discoveryRequest) (any, error) {
	s.stage(jobID, "prepare", "Loading your lead search plan…", 2)

	plan, err := s.store.GetLatestLeadSearchPlan(ctx, req.CampaignID)
	if err != nil {
		return nil, fmt.Errorf("no lead search plan found - complete the planner step first: %w", err)
	}

	// Load the campaign's intent-signal seeds and attach them to the plan so the
	// provider layer's ICP carries them: competitor LinkedIn pages (competitor
	// engagement signal) and pain-point keywords (public pain-post signal). Both
	// are optional - absent seeds simply skip those signals.
	if competitorURLs, painKeywords, err := s.store.GetSignalInputs(ctx, req.CampaignID); err != nil {
		s.logger.Warn("could not load signal inputs; skipping post signals", "campaign", req.CampaignID, "error", err)
	} else {
		plan.CompetitorURLs = competitorURLs
		plan.PainKeywords = painKeywords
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

	cfg, profileID, err := s.store.GetCampaignConfig(ctx, req.CampaignID)
	if err != nil {
		return nil, err
	}
	profile, err := s.store.GetBusinessProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}

	// ── Engines ──────────────────────────────────────────────────────────────
	// Discovery is now sourced entirely from API providers (Coresignal, Apify
	// HarvestAPI/hiring/posts, website/news/GitHub) - no LinkedIn browser crawler,
	// so there is no Chrome profile, account pool, or crawler config to set up here.
	// The local LinkedIn account is used only for outreach (invites), not discovery.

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
	// The Discovery Engine owns orchestration only. It routes the ICP to whichever
	// API providers satisfy each capability (Coresignal funding/job-change, Apify
	// HarvestAPI people + hiring + post engagement, website/news/GitHub), merges +
	// dedupes them, and serves the People stage from what they found (falling back
	// to the HTTP people engine). No LinkedIn browser scraper participates. The AI
	// Qualification + Outreach engines downstream stay completely unchanged.
	reg := providerbridge.BuildRegistryFromEnv(s.logger)

	s.stage(jobID, "companies", "Running discovery across providers…", 6)
	provBridge, pm := providerbridge.Run(streamCtx, plan, reg, s.logger)
	peopleStage := provBridge.People(peopleEngine) // provider people, HTTP engine as fallback
	s.logger.Info("discovery orchestration complete",
		"providers_invoked", pm.ProvidersInvoked, "provider_errors", pm.ProviderErrors,
		"companies", pm.MergedCompanies, "people", pm.MergedPeople,
		"est_cost_usd", pm.EstimatedCost, "duration", pm.Duration)

	enrichTimeout := 30 * time.Second
	// Preview fans enrichment + qualification across 3 workers (only ~10 companies,
	// so it never sustains enough LLM calls to get 429'd). The full run stays SERIAL
	// (1 worker): with 100+ companies, 3 concurrent workers sustain enough calls to
	// trip the LLM provider's per-minute rate limit (429), which made qualification
	// and people discovery fail - i.e. leads stopped processing. Serial is slower but
	// reliable; the slowness is bounded instead by fullRunCompanyCap below.
	pipelineWorkers := 1
	if req.Preview {
		enrichTimeout = 12 * time.Second
		pipelineWorkers = 3
	}

	// Shared output graph - held here (not just returned at the end) so each wave
	// of ~10 leads can be persisted (graph + people + qualifications) as it
	// completes, instead of everything landing only after the whole run finishes.
	outputGraph := graph.NewKnowledgeGraph(profile.WebsiteURL)

	pl := pipeline.New(pipeline.Config{
		Enrichment:          enrichment.NewEnrichmentEngine(s.provider, enrichTimeout),
		People:              peopleStage,
		Qualification:       qualification.New(s.provider),
		Contacts:            contactStage,
		BusinessDescription: businessDescription(profile),
		ICP:                 icpFromCampaign(cfg.IdealCustomer.Industries, cfg.DecisionMakerRoles, cfg.IdealCustomer.Countries, companySizeStrings(cfg)),
		ModelName:           s.model,
		OutputGraph:         outputGraph,
		WorkerCount:         pipelineWorkers,
		// HarvestAPI (our only working people source right now) returns people with a
		// company name + LinkedIn URL but NO website domain. The strict AI gate can't
		// enrich/qualify a domain-less company, so it silently drops every lead → 0
		// results. Keep all companies so those real, role-matched people surface; the
		// people stage (TargetRoles) is what actually filters quality here. Revert to
		// `false` once a domain-carrying source (e.g. paid Apollo) is wired in.
		KeepAllCompanies: true,
		TargetRoles:      cfg.DecisionMakerRoles, // pick the CEO/CTO/… the user selected
		Logger:           s.logger,
	})

	// ── Stream + consume ─────────────────────────────────────────────────────
	s.stage(jobID, "companies", "Finding companies…", 8)

	var mu sync.Mutex
	companiesFound, qualifiedCount := 0, 0
	var leads []pipeline.QualifiedLead
	var pending []pipeline.QualifiedLead // leads awaiting their turn to be flushed

	// flushWave persists a wave of leads (graph + people + qualifications) so they
	// appear in the UI mid-run. Uses its own context so a cancelled pipeline ctx
	// never aborts a save that is already in flight.
	flushWave := func(wave []pipeline.QualifiedLead) {
		if len(wave) == 0 {
			return
		}
		ctxFlush, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		s.persistLeadBatch(ctxFlush, req.CampaignID, outputGraph, wave)
		if !req.Preview {
			_ = s.store.RefreshAgentStats(ctxFlush, req.CampaignID, "GTM Agent")
		}
	}

	emit := func(lead pipeline.QualifiedLead) {
		mu.Lock()
		leads = append(leads, lead)
		pending = append(pending, lead)
		if strings.EqualFold(string(lead.Qualification.Decision), "QUALIFIED") ||
			strings.EqualFold(string(lead.Qualification.Decision), "HOT_LEAD") {
			qualifiedCount++
		}
		q, c := qualifiedCount, companiesFound
		shouldCancel := req.Preview && q >= 5
		// Full run flushes every discoveryFlushEvery leads so they land in the UI
		// in waves; preview (only ~10 leads) persists once at the end.
		var wave []pipeline.QualifiedLead
		if !req.Preview && len(pending) >= discoveryFlushEvery {
			wave = pending
			pending = nil
		}
		mu.Unlock()

		if shouldCancel {
			cancelStream()
		}
		if len(wave) > 0 {
			flushWave(wave)
		}

		s.stageLabel(jobID, fmt.Sprintf("Scoring qualification… %d companies · %d qualified leads", c, q),
			min(20+len(leads), 90))
	}

	batchCh := make(chan discovery.DiscoveryBatch)
	errCh := make(chan error, 1)

	go func() {
		defer close(batchCh)
		defer close(errCh)

		// The Discovery Engine (orchestrator) has already run every provider -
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

			// Feed the pipeline in chunks so each processBatch computes + emits a
			// wave of ~discoveryFlushEvery leads, instead of computing every
			// candidate before a single emit at the very end. This is what makes
			// leads surface progressively.
			for start := 0; start < n; start += discoveryFlushEvery {
				end := start + discoveryFlushEvery
				if end > n {
					end = n
				}
				sub := batch
				sub.Candidates = batch.Candidates[start:end]
				select {
				case counted <- sub:
				case <-streamCtx.Done():
					return
				}
			}
		}
	}()

	var wg sync.WaitGroup
	var consumeErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, consumeErr = pl.Consume(ctx, counted, emit)
	}()

	streamErr := <-errCh
	wg.Wait()
	if consumeErr != nil {
		return nil, fmt.Errorf("pipeline error: %w", consumeErr)
	}
	if streamErr != nil && len(leads) == 0 && companiesFound == 0 {
		return nil, fmt.Errorf("discovery error: %w", streamErr)
	}

	// ── Persist the final wave ────────────────────────────────────────────────
	// Most leads were already saved in waves during the run; flush whatever is
	// left over (the last, smaller wave). A final graph save catches any company
	// enrichment that landed after the last wave.
	s.stage(jobID, "persist", "Saving companies, people and qualifications…", 92)
	persistCtx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	mu.Lock()
	remaining := pending
	pending = nil
	mu.Unlock()
	s.persistLeadBatch(persistCtx, req.CampaignID, outputGraph, remaining)
	if len(remaining) == 0 && outputGraph != nil {
		if _, err := s.store.SaveDiscoveryGraph(persistCtx, req.CampaignID, outputGraph); err != nil {
			return nil, fmt.Errorf("save companies: %w", err)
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
		desc = p.Name + " - " + p.Tagline
	}
	return desc
}

// persistLeadBatch writes one wave of qualified leads: the discovery graph
// (companies) first - so qualifications attach to the enriched company row, not
// a bare stub - then each lead's people and qualification. Called repeatedly
// during a run so leads surface in the UI in waves. Every write is an idempotent
// upsert, so re-running it over overlapping leads is safe.
func (s *server) persistLeadBatch(ctx context.Context, campaignID string, g *graph.KnowledgeGraph, leads []pipeline.QualifiedLead) {
	if len(leads) == 0 {
		return
	}
	if g != nil {
		if _, err := s.store.SaveDiscoveryGraph(ctx, campaignID, g); err != nil {
			s.logger.Warn("persist wave: save graph failed", "error", err)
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
			if _, err := s.store.SavePeopleResult(ctx, campaignID, res); err != nil {
				s.logger.Warn("persist wave: save people failed", "company", lead.Company.Name, "error", err)
			}
		}
		dbLead := store.QualifiedLead{
			Company: companySummary(lead),
			Result:  leadResult(lead),
		}
		if _, err := s.store.SaveQualifiedLeads(ctx, campaignID, []store.QualifiedLead{dbLead}); err != nil {
			s.logger.Warn("persist wave: save qualification failed", "company", lead.Company.Name, "error", err)
		}
	}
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
