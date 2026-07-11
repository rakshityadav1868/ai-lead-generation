package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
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
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
	"github.com/rakshityadav1868/ai-lead-generation/internal/pipeline"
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
	store.LoadDotEnv(".env")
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
			req.MaxCompanies = 4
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

	// Preview: run only the first few queries so a handful of real, fully
	// enriched-and-qualified leads land fast for the user to eyeball before the
	// full run. The full run later re-executes every query (results upsert).
	if req.Preview && req.MaxQueries > 0 && len(plan.SearchQueries) > req.MaxQueries {
		s.stage(jobID, "prepare", "Building a quick preview from your top searches…", 3)
		plan.SearchQueries = plan.SearchQueries[:req.MaxQueries]
	}
	cfg, profileID, err := s.store.GetCampaignConfig(ctx, req.CampaignID)
	if err != nil {
		return nil, err
	}
	profile, err := s.store.GetBusinessProfile(ctx, profileID)
	if err != nil {
		return nil, err
	}

	// ── Browser + LinkedIn session ───────────────────────────────────────────
	s.stage(jobID, "prepare", "Starting browser session…", 4)
	b, err := s.launchBrowser()
	if err != nil {
		return nil, fmt.Errorf("could not start the discovery browser: %w", err)
	}
	defer b.Close()

	sm := session.NewSessionManager(s.chromeProfile, false)
	if strings.ToLower(os.Getenv("MOCK_LINKEDIN")) != "true" {
		s.stage(jobID, "prepare", "Validating LinkedIn session…", 6)
		if err := sm.Validate(b); err != nil {
			return nil, fmt.Errorf("LinkedIn session is not valid — set LINKEDIN_LI_AT in .env or sign in via the configured browser profile: %w", err)
		}
	}

	// ── Engines ──────────────────────────────────────────────────────────────
	discoCfg := discovery.DefaultConfig(s.provider)
	if req.MaxCompanies > 0 {
		discoCfg.MaxCompanies = req.MaxCompanies
	}
	discoCfg.ModelName = s.model
	discoCfg.BrowserEngine = s.browserEngine
	discoCfg.Headless = s.headless
	discoCfg.ChromeProfile = s.chromeProfile
	discoCfg.FirefoxProfile = s.firefoxProfile
	engine := discovery.NewEngine(discoCfg, b, s.logger, false)
	defer engine.Close()

	contactsCfg := contacts.DefaultConfig(s.provider)
	contactsCfg.ModelName = s.model
	contactsEngine, err := contacts.NewEngine(contactsCfg, s.logger, nil)
	if err != nil {
		return nil, fmt.Errorf("init contacts engine: %w", err)
	}

	peopleCfg := people.DefaultConfig()
	peopleCfg.Roles = rolesFromCampaign(cfg.DecisionMakerRoles)
	peopleEngine, err := people.NewEngine(peopleCfg, s.logger)
	if err != nil {
		return nil, fmt.Errorf("init people engine: %w", err)
	}

	pl := pipeline.New(pipeline.Config{
		Enrichment:          enrichment.NewEnrichmentEngine(s.provider, 30*time.Second),
		People:              peopleEngine,
		Qualification:       qualification.New(s.provider),
		Contacts:            contactsEngine,
		BusinessDescription: businessDescription(profile),
		ICP:                 icpFromCampaign(cfg.IdealCustomer.Industries, cfg.DecisionMakerRoles, cfg.IdealCustomer.Countries, companySizeStrings(cfg)),
		ModelName:           s.model,
		OutputGraph:         graph.NewKnowledgeGraph(profile.WebsiteURL),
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
		mu.Unlock()
		s.stageLabel(jobID, fmt.Sprintf("Scoring qualification… %d companies · %d qualified leads", c, q),
			min(20+len(leads), 90))
	}

	batchCh, errCh := engine.Stream(ctx, plan, &graph.KnowledgeGraph{}, discovery.PipelineConfig{
		DiscoveryBatchSize: discovery.DefaultDiscoveryBatchSize,
	})

	// Count companies as batches arrive while forwarding them to the consumer.
	counted := make(chan discovery.DiscoveryBatch)
	go func() {
		defer close(counted)
		for batch := range batchCh {
			mu.Lock()
			companiesFound += len(batch.Candidates)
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

	summary, err := s.store.GetDiscoverySummary(persistCtx, req.CampaignID)
	if err != nil {
		return nil, err
	}
	return summary, nil
}

func (s *server) launchBrowser() (browser.Browser, error) {
	switch strings.ToLower(strings.TrimSpace(s.browserEngine)) {
	case "firefox":
		return browser.NewFirefoxBrowser(s.headless, os.Getenv("LINKEDIN_LI_AT"), s.firefoxProfile)
	default:
		return browser.NewChromedpBrowser(s.headless, s.chromeProfile)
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
