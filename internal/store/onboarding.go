package store

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
)

// ─── Users ───────────────────────────────────────────────────────────────────

// EnsureUser upserts a users row keyed by the Supabase auth uid so pipeline
// rows can be owned by the authenticated account.
func (s *Store) EnsureUser(ctx context.Context, id, email, name string) error {
	_, err := s.pool.Exec(ctx, `
		insert into users (id, email, name) values ($1, $2, nullif($3, ''))
		on conflict (email) do update set name = coalesce(nullif(excluded.name, ''), users.name)`,
		id, email, name,
	)
	if err != nil {
		return fmt.Errorf("store: ensure user: %w", err)
	}
	return nil
}

// ─── Business profiles (user-owned) ─────────────────────────────────────────

// UpsertBusinessProfileOwned persists the Business Engine output for a specific
// user, keyed by (user_id, website_url), and returns the row's UUID.
func (s *Store) UpsertBusinessProfileOwned(ctx context.Context, userID string, p *business.BusinessProfile) (string, error) {
	rawBytes, err := json.Marshal(p)
	if err != nil {
		return "", fmt.Errorf("store: marshal business profile: %w", err)
	}
	jsonOr := func(v any) string {
		b, _ := json.Marshal(v)
		out := string(b)
		if out == "null" {
			return "[]"
		}
		return out
	}
	var businessModel any
	if p.BusinessModel != nil {
		bm, _ := json.Marshal(p.BusinessModel)
		businessModel = string(bm)
	}

	var id string
	err = s.pool.QueryRow(ctx, `
		insert into business_profiles (
			user_id, name, tagline, description, website_url,
			products, features, pricing, business_model,
			target_customers, buyer_personas,
			target_industries, target_company_sizes,
			pain_points, use_cases, keywords, raw
		) values (
			$1, $2, $3, $4, $5,
			$6, $7, $8, $9,
			$10, $11,
			$12, $13,
			$14, $15, $16, $17
		)
		on conflict (user_id, website_url) do update set
			name                 = excluded.name,
			tagline              = excluded.tagline,
			description          = excluded.description,
			products             = excluded.products,
			features             = excluded.features,
			pricing              = excluded.pricing,
			business_model       = excluded.business_model,
			target_customers     = excluded.target_customers,
			buyer_personas       = excluded.buyer_personas,
			target_industries    = excluded.target_industries,
			target_company_sizes = excluded.target_company_sizes,
			pain_points          = excluded.pain_points,
			use_cases            = excluded.use_cases,
			keywords             = excluded.keywords,
			raw                  = excluded.raw
		returning id`,
		userID, p.Name, p.Tagline, p.Description, p.WebsiteURL,
		jsonOr(p.Products), jsonOr(p.Features), jsonOr(p.Pricing), businessModel,
		jsonOr(p.TargetCustomers), jsonOr(p.BuyerPersonas),
		textArray(p.TargetIndustries), textArray(p.TargetCompanySizes),
		textArray(p.PainPoints), textArray(p.UseCases), textArray(p.Keywords),
		string(rawBytes),
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("store: upsert business profile: %w", err)
	}
	return id, nil
}

// GetBusinessProfile reconstructs the engine BusinessProfile for a row: the raw
// engine output is the base, with user-edited columns overlaid on top so
// downstream stages always see the reviewed values.
func (s *Store) GetBusinessProfile(ctx context.Context, id string) (*business.BusinessProfile, error) {
	var (
		raw                                 []byte
		name, tagline, description, website string
		industries, sizes                   []string
		painPoints, useCases, keywords      []string
	)
	err := s.pool.QueryRow(ctx, `
		select coalesce(raw, '{}'::jsonb), name, coalesce(tagline, ''), coalesce(description, ''),
		       website_url, target_industries, target_company_sizes,
		       pain_points, use_cases, keywords
		from business_profiles where id = $1`, id,
	).Scan(&raw, &name, &tagline, &description, &website,
		&industries, &sizes, &painPoints, &useCases, &keywords)
	if err != nil {
		return nil, fmt.Errorf("store: get business profile %s: %w", id, err)
	}

	var p business.BusinessProfile
	if err := json.Unmarshal(raw, &p); err != nil {
		p = business.BusinessProfile{}
	}
	p.Name, p.Tagline, p.Description, p.WebsiteURL = name, tagline, description, website
	p.TargetIndustries, p.TargetCompanySizes = industries, sizes
	p.PainPoints, p.UseCases, p.Keywords = painPoints, useCases, keywords
	return &p, nil
}

// ─── Campaigns ───────────────────────────────────────────────────────────────

// GetCampaignConfig reconstructs the planner-facing CampaignConfig from a
// campaigns row and returns it with the linked business profile id.
func (s *Store) GetCampaignConfig(ctx context.Context, campaignID string) (*campaign.CampaignConfig, string, error) {
	var (
		cfg                      campaign.CampaignConfig
		name, goal, style, instr string
		industries, countries    []string
		sizes, roles, signals    []string
		filtersJSON, exclJSON    []byte
		businessProfileID        *string
		icpJSON                  []byte
		competitorURLs           []string
	)
	err := s.pool.QueryRow(ctx, `
		select name, goal, industries, countries, company_sizes,
		       decision_maker_roles, buying_signals,
		       search_filters, exclusions,
		       coalesce(communication_style, ''), coalesce(custom_instructions, ''),
		       business_profile_id,
		       coalesce(icp, '{}'::jsonb),
		       coalesce(competitor_urls, '{}')
		from campaigns where id = $1`, campaignID,
	).Scan(&name, &goal, &industries, &countries, &sizes,
		&roles, &signals, &filtersJSON, &exclJSON, &style, &instr, &businessProfileID,
		&icpJSON, &competitorURLs)
	if err != nil {
		return nil, "", fmt.Errorf("store: get campaign %s: %w", campaignID, err)
	}

	cfg.CampaignID = campaignID
	cfg.Metadata.Name = name
	cfg.Goal = campaign.Goal(goal)
	cfg.IdealCustomer.Industries = industries
	cfg.IdealCustomer.Countries = countries
	for _, sz := range sizes {
		cfg.IdealCustomer.CompanySizes = append(cfg.IdealCustomer.CompanySizes, campaign.CompanySize(sz))
	}
	cfg.DecisionMakerRoles = roles
	for _, sg := range signals {
		cfg.BuyingSignals = append(cfg.BuyingSignals, campaign.BuyingSignal(sg))
	}
	_ = json.Unmarshal(filtersJSON, &cfg.SearchFilters)
	_ = json.Unmarshal(exclJSON, &cfg.Exclusions)
	cfg.CommunicationStyle = campaign.CommunicationStyle(style)
	cfg.CustomInstructions = instr
	cfg.CompetitorURLs = competitorURLs
	cfg.JobChangeMaxDays = campaign.DefaultJobChangeMaxDays
	// Overlay employee band + job_change window from stored icp JSON when present.
	applyICPJSONOverlay(&cfg, icpJSON)

	profileID := ""
	if businessProfileID != nil {
		profileID = *businessProfileID
	}
	return &cfg, profileID, nil
}

// LoadCampaignConfig is used by Clay HTTP handlers (config only).
func (s *Store) LoadCampaignConfig(ctx context.Context, campaignID string) (*campaign.CampaignConfig, error) {
	cfg, _, err := s.GetCampaignConfig(ctx, campaignID)
	return cfg, err
}

// unwrapICPJSON fixes double-encoded jsonb (jsonb string containing JSON text).
// Historical bug: frontend JSON.stringify + Go string(icp) stored need_triggers
// inside a quoted blob so icp->'need_triggers' returned null at discovery time.
func unwrapICPJSON(raw []byte) []byte {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return raw
	}
	// jsonb string value: "\"{...}\"" or starts with quote after trim.
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil && strings.TrimSpace(s) != "" {
			return []byte(s)
		}
	}
	return raw
}

// applyICPJSONOverlay merges job_change_max_days, titles, sizes, etc. from the
// onboarding icp jsonb blob onto CampaignConfig when columns are sparse.
// employee_min/max are intentionally ignored (size = market labels only).
func applyICPJSONOverlay(cfg *campaign.CampaignConfig, raw []byte) {
	if cfg == nil || len(raw) == 0 {
		return
	}
	raw = unwrapICPJSON(raw)
	var draft struct {
		JobTitles        []string                 `json:"job_titles"`
		Industries       []string                 `json:"industries"`
		IndustryEntries  []campaign.IndustryEntry `json:"industry_entries"`
		CompanySizes     []string                 `json:"company_sizes"`
		Regions          []string                 `json:"regions"`
		EndMarkets       []string                 `json:"end_markets"`
		NeedTriggers     []string                 `json:"need_triggers"`
		JobChangeMaxDays int                      `json:"job_change_max_days"`
		Competitors      []string                 `json:"competitors"`
		BuyingSignals    []string                 `json:"buying_signals"`
		TargetBuyers     []string                 `json:"target_buyers"`
		BuyerTitles      []string                 `json:"buyer_titles"`
		PainPoints       []string                 `json:"pain_points"`
		SearchKeywords   []string                 `json:"search_keywords"`
	}
	if err := json.Unmarshal(raw, &draft); err != nil {
		return
	}
	// Always clear numeric employee band — product uses SMB/Mid/Enterprise only.
	cfg.IdealCustomer.EmployeeMin = 0
	cfg.IdealCustomer.EmployeeMax = 0
	if draft.JobChangeMaxDays > 0 {
		cfg.JobChangeMaxDays = draft.JobChangeMaxDays
	}
	if len(cfg.DecisionMakerRoles) == 0 && len(draft.JobTitles) > 0 {
		cfg.DecisionMakerRoles = draft.JobTitles
	}
	if len(cfg.IdealCustomer.Industries) == 0 && len(draft.Industries) > 0 {
		cfg.IdealCustomer.Industries = draft.Industries
	}
	// Industry entries always preferred from ICP JSON when present (buyer-framing gate).
	if len(draft.IndustryEntries) > 0 {
		cfg.IdealCustomer.IndustryEntries = draft.IndustryEntries
		// Backfill flat labels if campaign.industries column was empty.
		if len(cfg.IdealCustomer.Industries) == 0 {
			for _, e := range draft.IndustryEntries {
				if ind := strings.TrimSpace(e.Industry); ind != "" {
					cfg.IdealCustomer.Industries = append(cfg.IdealCustomer.Industries, ind)
				}
			}
		}
	}
	if len(cfg.IdealCustomer.Countries) == 0 && len(draft.Regions) > 0 {
		cfg.IdealCustomer.Countries = draft.Regions
	}
	if len(cfg.IdealCustomer.CompanySizes) == 0 && len(draft.CompanySizes) > 0 {
		for _, sz := range draft.CompanySizes {
			cfg.IdealCustomer.CompanySizes = append(cfg.IdealCustomer.CompanySizes, campaign.CompanySize(sz))
		}
	}
	if len(cfg.CompetitorURLs) == 0 && len(draft.Competitors) > 0 {
		cfg.CompetitorURLs = draft.Competitors
	}
	// Always prefer ICP JSON for need / end-market when present (qualify gate).
	if len(draft.NeedTriggers) > 0 {
		cfg.IdealCustomer.NeedTriggers = draft.NeedTriggers
	}
	if len(draft.EndMarkets) > 0 {
		cfg.IdealCustomer.EndMarkets = draft.EndMarkets
	}
	// People-search fields live only in the ICP blob (no campaign columns), so
	// the blob is always authoritative for them.
	if len(draft.TargetBuyers) > 0 {
		cfg.IdealCustomer.TargetBuyers = draft.TargetBuyers
	}
	if len(draft.BuyerTitles) > 0 {
		cfg.IdealCustomer.BuyerTitles = draft.BuyerTitles
	}
	if len(draft.PainPoints) > 0 {
		cfg.IdealCustomer.PainPoints = draft.PainPoints
	}
	if len(draft.SearchKeywords) > 0 {
		cfg.IdealCustomer.SearchKeywords = draft.SearchKeywords
	}
	// Older campaigns were generated before these fields existed. Fall back to
	// the budget-holder titles so discovery still has something to search,
	// rather than silently planning from an empty list.
	if len(cfg.IdealCustomer.BuyerTitles) == 0 {
		cfg.IdealCustomer.BuyerTitles = cfg.DecisionMakerRoles
	}
	// Competitors also land in exclusions for name blocks.
	if len(draft.Competitors) > 0 {
		seen := map[string]bool{}
		for _, c := range cfg.Exclusions.Competitors {
			seen[strings.ToLower(strings.TrimSpace(c))] = true
		}
		for _, c := range draft.Competitors {
			c = strings.TrimSpace(c)
			if c == "" || seen[strings.ToLower(c)] {
				continue
			}
			cfg.Exclusions.Competitors = append(cfg.Exclusions.Competitors, c)
			seen[strings.ToLower(c)] = true
		}
	}
	if len(cfg.BuyingSignals) == 0 && len(draft.BuyingSignals) > 0 {
		for _, sg := range draft.BuyingSignals {
			cfg.BuyingSignals = append(cfg.BuyingSignals, campaign.BuyingSignal(sg))
		}
	}
}

// SetCampaignStrategy stores the AI-generated campaign strategy bundle.
func (s *Store) SetCampaignStrategy(ctx context.Context, campaignID string, strategy json.RawMessage) error {
	_, err := s.pool.Exec(ctx,
		`update campaigns set strategy = $2 where id = $1`, campaignID, string(strategy))
	if err != nil {
		return fmt.Errorf("store: set campaign strategy: %w", err)
	}
	return nil
}

// SetCampaignICP stores the AI-generated ICP and mirrors its targeting fields
// onto the campaign columns downstream stages read.
func (s *Store) SetCampaignICP(ctx context.Context, campaignID string, icp json.RawMessage,
	industries, sizes, countries, roles, signals []string) error {
	// Must be valid JSON object text cast via $2::jsonb.
	// pgx sends []byte as binary/bytea → 22P02 invalid json; pass as Go string.
	// unwrap first so we never re-store a double-encoded JSON string value.
	payload := unwrapICPJSON([]byte(icp))
	if len(payload) == 0 || payload[0] != '{' {
		payload = []byte("{}")
	}
	// Validate object shape before write.
	if !json.Valid(payload) {
		return fmt.Errorf("store: set campaign icp: invalid json")
	}
	_, err := s.pool.Exec(ctx, `
		update campaigns set
			icp = $2::jsonb,
			industries = case when cardinality($3::text[]) > 0 then $3::text[] else industries end,
			company_sizes = case when cardinality($4::text[]) > 0 then $4::text[] else company_sizes end,
			countries = case when cardinality($5::text[]) > 0 then $5::text[] else countries end,
			decision_maker_roles = case when cardinality($6::text[]) > 0 then $6::text[] else decision_maker_roles end,
			buying_signals = case when cardinality($7::text[]) > 0 then $7::text[] else buying_signals end
		where id = $1`,
		campaignID, string(payload),
		textArray(industries), textArray(sizes), textArray(countries),
		textArray(roles), textArray(signals))
	if err != nil {
		return fmt.Errorf("store: set campaign icp: %w", err)
	}
	return nil
}

// RepairDoubleEncodedICPs rewrites campaigns.icp from jsonb-string to real object
// so need_triggers/end_markets are readable. Safe to run repeatedly.
func (s *Store) RepairDoubleEncodedICPs(ctx context.Context) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		update campaigns
		set icp = (icp #>> '{}')::jsonb,
		    updated_at = now()
		where jsonb_typeof(icp) = 'string'
		  and (icp #>> '{}') is not null
		  and left(icp #>> '{}', 1) = '{'`)
	if err != nil {
		return 0, fmt.Errorf("store: repair double-encoded icp: %w", err)
	}
	return tag.RowsAffected(), nil
}

// GetLatestLeadSearchPlan reconstructs the most recent planner output for a
// campaign from its stored raw payload.
func (s *Store) GetLatestLeadSearchPlan(ctx context.Context, campaignID string) (*planner.LeadSearchPlan, error) {
	var raw []byte
	err := s.pool.QueryRow(ctx, `
		select raw from lead_search_plans
		where campaign_id = $1
		order by updated_at desc limit 1`, campaignID,
	).Scan(&raw)
	if err != nil {
		return nil, fmt.Errorf("store: latest lead search plan: %w", err)
	}
	var plan planner.LeadSearchPlan
	if err := json.Unmarshal(raw, &plan); err != nil {
		return nil, fmt.Errorf("store: parse lead search plan: %w", err)
	}
	return &plan, nil
}

// GetSignalInputs returns the campaign's intent-signal seeds: competitor LinkedIn
// URLs (for the competitor-post-engagement signal) and pain-point keywords (for
// the public-pain-post signal). Both are best-effort - a campaign with neither
// returns empty slices, and discovery simply skips those two signals.
func (s *Store) GetSignalInputs(ctx context.Context, campaignID string) (competitorURLs, painKeywords []string, err error) {
	err = s.pool.QueryRow(ctx, `
		select coalesce(competitor_urls, '{}'), coalesce(pain_keywords, '{}')
		from campaigns where id = $1`, campaignID,
	).Scan(&competitorURLs, &painKeywords)
	if err != nil {
		return nil, nil, fmt.Errorf("store: get signal inputs: %w", err)
	}
	return competitorURLs, painKeywords, nil
}

// ─── Onboarding jobs ─────────────────────────────────────────────────────────

// JobStage is one entry of a job's progress checklist.
type JobStage struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status"` // pending | running | done
}

// CreateJob inserts a queued onboarding job and returns its id.
func (s *Store) CreateJob(ctx context.Context, userID, campaignID, kind string, stages []JobStage) (string, error) {
	stagesJSON, _ := json.Marshal(stages)
	var user, camp any
	if userID != "" {
		user = userID
	}
	if campaignID != "" {
		camp = campaignID
	}
	var id string
	err := s.pool.QueryRow(ctx, `
		insert into onboarding_jobs (user_id, campaign_id, kind, status, stages)
		values ($1, $2, $3, 'queued', $4) returning id`,
		user, camp, kind, string(stagesJSON),
	).Scan(&id)
	if err != nil {
		return "", fmt.Errorf("store: create job: %w", err)
	}
	return id, nil
}

// SetJobStage marks a job running at the given stage, updating the checklist:
// earlier stages become done, the current one running.
func (s *Store) SetJobStage(ctx context.Context, jobID, stageKey, label string, progress int) error {
	_, err := s.pool.Exec(ctx, `
		update onboarding_jobs set
			status = 'running',
			stage = $2,
			stage_label = $3,
			progress = $4,
			stages = (
				select coalesce(jsonb_agg(
					case
						when idx < cur.pos then st || '{"status":"done"}'::jsonb
						when idx = cur.pos then st || '{"status":"running"}'::jsonb
						else st || '{"status":"pending"}'::jsonb
					end order by idx), '[]'::jsonb)
				from jsonb_array_elements(stages) with ordinality as e(st, idx),
				lateral (
					select coalesce(min(idx2), 2147483647) as pos
					from jsonb_array_elements(stages) with ordinality as e2(st2, idx2)
					where st2->>'key' = $2
				) cur
			)
		where id = $1`,
		jobID, stageKey, label, progress)
	if err != nil {
		return fmt.Errorf("store: set job stage: %w", err)
	}
	return nil
}

// SetJobStageLabel updates only the human-readable progress line (live counters).
func (s *Store) SetJobStageLabel(ctx context.Context, jobID, label string, progress int) error {
	_, err := s.pool.Exec(ctx,
		`update onboarding_jobs set stage_label = $2, progress = $3 where id = $1`,
		jobID, label, progress)
	return err
}

// FinishJob marks the job done and stores its result payload.
func (s *Store) FinishJob(ctx context.Context, jobID string, result any) error {
	resultJSON, _ := json.Marshal(result)
	_, err := s.pool.Exec(ctx, `
		update onboarding_jobs set
			status = 'done', progress = 100, stage = 'done', stage_label = 'Complete',
			result = $2,
			stages = (
				select coalesce(jsonb_agg(st || '{"status":"done"}'::jsonb order by idx), '[]'::jsonb)
				from jsonb_array_elements(stages) with ordinality as e(st, idx)
			)
		where id = $1`,
		jobID, string(resultJSON))
	if err != nil {
		return fmt.Errorf("store: finish job: %w", err)
	}
	return nil
}

// FailJob marks the job errored with a user-facing message.
func (s *Store) FailJob(ctx context.Context, jobID, message string) error {
	_, err := s.pool.Exec(ctx,
		`update onboarding_jobs set status = 'error', error = $2 where id = $1`,
		jobID, message)
	return err
}

// Job is the polling view of an onboarding job.
type Job struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	Status     string          `json:"status"`
	Stage      string          `json:"stage"`
	StageLabel string          `json:"stage_label"`
	Progress   int             `json:"progress"`
	Stages     json.RawMessage `json:"stages"`
	Result     json.RawMessage `json:"result"`
	Error      string          `json:"error"`
}

// GetJob loads a job row for status polling.
func (s *Store) GetJob(ctx context.Context, jobID string) (*Job, error) {
	var j Job
	var stage, label, errMsg *string
	var result *string
	var stages string
	err := s.pool.QueryRow(ctx, `
		select id, kind, status, stage, stage_label, progress, stages::text, result::text, error
		from onboarding_jobs where id = $1`, jobID,
	).Scan(&j.ID, &j.Kind, &j.Status, &stage, &label, &j.Progress, &stages, &result, &errMsg)
	if err != nil {
		return nil, fmt.Errorf("store: get job %s: %w", jobID, err)
	}
	if stage != nil {
		j.Stage = *stage
	}
	if label != nil {
		j.StageLabel = *label
	}
	if errMsg != nil {
		j.Error = *errMsg
	}
	j.Stages = json.RawMessage(stages)
	if result != nil {
		j.Result = json.RawMessage(*result)
	}
	return &j, nil
}

// ─── Discovery summary + launch inputs ───────────────────────────────────────

// GetRunningJobsByUser returns the IDs of all jobs currently running for the
// given user. Used by the sign-out handler to cancel them.
func (s *Store) GetRunningJobsByUser(ctx context.Context, userID string) ([]string, error) {
	rows, err := s.pool.Query(ctx,
		`select id from onboarding_jobs where user_id = $1 and status = 'running'`,
		userID)
	if err != nil {
		return nil, fmt.Errorf("store: running jobs for user %s: %w", userID, err)
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	return ids, rows.Err()
}

// DiscoverySummary aggregates what discovery persisted for a campaign.
type DiscoverySummary struct {
	Companies int `json:"companies"`
	People    int `json:"people"`
	Qualified int `json:"qualified"`
	HotLeads  int `json:"hot_leads"`
}

// GetDiscoverySummary counts the campaign's discovery output.
func (s *Store) GetDiscoverySummary(ctx context.Context, campaignID string) (*DiscoverySummary, error) {
	var d DiscoverySummary
	err := s.pool.QueryRow(ctx, `
		select
			(select count(*) from companies where campaign_id = $1),
			(select count(*) from people where campaign_id = $1),
			(select count(*) from qualifications where campaign_id = $1
				and upper(decision) in ('QUALIFIED', 'HOT_LEAD')),
			(select count(*) from qualifications where campaign_id = $1
				and upper(decision) = 'HOT_LEAD')`,
		campaignID,
	).Scan(&d.Companies, &d.People, &d.Qualified, &d.HotLeads)
	if err != nil {
		return nil, fmt.Errorf("store: discovery summary: %w", err)
	}
	return &d, nil
}

// LaunchLead is a qualified lead the agent-launch stage drafts outreach for.
type LaunchLead struct {
	QualificationID string
	CompanyID       string
	CompanyName     string
	Industry        string
	Description     string
	PersonID        string
	PersonName      string
	PersonTitle     string
	OutreachContext string
	Reasoning       string
}

// TopQualifiedLeads returns the highest-scoring accepted qualified leads with a
// best contact, for first-draft generation at agent launch.
func (s *Store) TopQualifiedLeads(ctx context.Context, campaignID string, limit int) ([]LaunchLead, error) {
	rows, err := s.pool.Query(ctx, `
		select q.id, c.id, c.name, coalesce(c.industry, ''), coalesce(c.description, c.about, ''),
		       coalesce(p.id::text, ''), coalesce(p.name, ''), coalesce(p.title, ''),
		       coalesce(q.outreach_context, ''), coalesce(q.reasoning, '')
		from qualifications q
		join companies c on c.id = q.company_id
		left join people p on p.id = q.best_contact_id
		where q.campaign_id = $1
		  and upper(q.decision) in ('QUALIFIED', 'HOT_LEAD')
		  and c.status != 'not_a_fit'
		order by q.overall_score desc nulls last
		limit $2`, campaignID, limit)
	if err != nil {
		return nil, fmt.Errorf("store: top qualified leads: %w", err)
	}
	defer rows.Close()

	var out []LaunchLead
	for rows.Next() {
		var l LaunchLead
		if err := rows.Scan(&l.QualificationID, &l.CompanyID, &l.CompanyName, &l.Industry,
			&l.Description, &l.PersonID, &l.PersonName, &l.PersonTitle,
			&l.OutreachContext, &l.Reasoning); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

// SaveFirstDraft inserts an agent-launch outreach draft.
func (s *Store) SaveFirstDraft(ctx context.Context, campaignID string, lead LaunchLead, subject, body string) error {
	var personID any
	if lead.PersonID != "" {
		personID = lead.PersonID
	}
	_, err := s.pool.Exec(ctx, `
		insert into outreach_messages (
			campaign_id, qualification_id, company_id, person_id,
			channel, subject, email_body, status, generated_at
		) values ($1, $2, $3, $4, 'email', $5, $6, 'pending_approval', now())`,
		campaignID, lead.QualificationID, lead.CompanyID, personID, subject, body)
	if err != nil {
		return fmt.Errorf("store: save first draft: %w", err)
	}
	return nil
}

// OnboardingQuestions is who the user is, collected once during onboarding.
// It describes the SENDER and their team — never the target buyer.
type OnboardingQuestions struct {
	Source      string
	Role        string
	CompanySize string
	Goal        string
}

// Empty reports whether nothing was answered, so callers can skip rendering an
// all-blank block into a prompt.
func (q OnboardingQuestions) Empty() bool {
	return strings.TrimSpace(q.Source) == "" && strings.TrimSpace(q.Role) == "" &&
		strings.TrimSpace(q.CompanySize) == "" && strings.TrimSpace(q.Goal) == ""
}

// GetOnboardingQuestions loads the onboarding answers for the user who owns this
// campaign. Missing columns (migration 019 not applied) or no row yield an empty
// struct: these answers shape tone, so their absence must never fail a job.
func (s *Store) GetOnboardingQuestions(ctx context.Context, campaignID string) OnboardingQuestions {
	var q OnboardingQuestions
	if s == nil || s.pool == nil || strings.TrimSpace(campaignID) == "" {
		return q
	}
	var src, role, size, goal *string
	err := s.pool.QueryRow(ctx, `
		select os.q_source, os.q_role, os.q_company_size, os.q_goal
		from onboarding_states os
		join campaigns c on c.user_id = os.user_id
		where c.id = $1
		limit 1`, campaignID).Scan(&src, &role, &size, &goal)
	if err != nil {
		return q
	}
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return strings.TrimSpace(*p)
	}
	q.Source = deref(src)
	q.Role = deref(role)
	q.CompanySize = deref(size)
	q.Goal = deref(goal)
	return q
}
