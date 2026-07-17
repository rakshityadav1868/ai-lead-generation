package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// DefaultSalesCompetitorURLs is a yield-oriented competitor set for sales-intel
// / outbound tooling. Employees of these brands are filtered as peer staff.
func DefaultSalesCompetitorURLs() []string {
	return []string{
		"https://www.linkedin.com/company/apolloio/",
		"https://www.linkedin.com/company/factors-ai/",
		"https://www.linkedin.com/company/zoominfo/",
		"https://www.linkedin.com/company/clay-club/",
		"https://www.linkedin.com/company/6sense/",
		"https://www.linkedin.com/company/gong-io/",
		"https://www.linkedin.com/company/outreach-sa/",
		"https://www.linkedin.com/company/salesloft/",
		"https://www.linkedin.com/company/cognism/",
		"https://www.linkedin.com/company/lusha/",
	}
}

// ActiveLaunchedCampaign picks the campaign that should receive voyager batch work:
//   1) agent with leads_sourcing_enabled + status running, owned by a real user
//   2) else onboarding completed with a campaign_id for a real user
// Never picks orphan campaigns left after account deletion (user_id missing).
func (s *Store) ActiveLaunchedCampaign(ctx context.Context) (campaignID string, agentName string, err error) {
	// Prefer live agent owned by an existing user (user finished launch + sourcing on).
	err = s.pool.QueryRow(ctx, `
		select c.id::text, coalesce(a.name, c.name, '')
		from agents a
		join campaigns c on c.id = a.campaign_id
		join users u on u.id = c.user_id
		where coalesce(a.leads_sourcing_enabled, true) = true
		  and lower(coalesce(a.status, 'running')) in ('running', 'active')
		  and c.user_id is not null
		order by a.updated_at desc nulls last, a.created_at desc nulls last
		limit 1`).Scan(&campaignID, &agentName)
	if err == nil && campaignID != "" {
		return campaignID, agentName, nil
	}
	// Onboarding completed → campaign linked on onboarding_states for a live user.
	err = s.pool.QueryRow(ctx, `
		select c.id::text, coalesce(c.name, '')
		from onboarding_states os
		join campaigns c on c.id = os.campaign_id
		join users u on u.id = os.user_id
		where os.completed_at is not null
		  and os.campaign_id is not null
		  and c.user_id is not null
		order by os.completed_at desc nulls last
		limit 1`).Scan(&campaignID, &agentName)
	if err == nil && campaignID != "" {
		return campaignID, agentName, nil
	}
	return "", "", fmt.Errorf("store: no launched campaign for a live account (sign up + complete Launch Agent)")
}

// CampaignBuyerTitles returns decision_maker_roles from the campaign ICP
// (what the user set in onboarding) - not hardcoded VP Sales defaults.
func (s *Store) CampaignBuyerTitles(ctx context.Context, campaignID string) ([]string, error) {
	var roles []string
	err := s.pool.QueryRow(ctx, `
		select coalesce(decision_maker_roles, '{}') from campaigns where id = $1`, campaignID).Scan(&roles)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(roles))
	seen := map[string]struct{}{}
	for _, r := range roles {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		k := strings.ToLower(r)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, r)
	}
	return out, nil
}

// BatchDue reports whether a new voyager batch may start for this campaign.
// Default min interval is 14h between runs (agents.next_run_at). force skips the wait.
func (s *Store) BatchDue(ctx context.Context, campaignID string, force bool) (due bool, nextRun *time.Time, err error) {
	if force || campaignID == "" {
		return true, nil, nil
	}
	var nr *time.Time
	err = s.pool.QueryRow(ctx, `
		select next_run_at from agents where campaign_id = $1 limit 1`, campaignID).Scan(&nr)
	if err != nil {
		// No agent row yet - allow first run after onboarding.
		return true, nil, nil
	}
	if nr != nil && time.Now().UTC().Before(nr.UTC()) {
		return false, nr, nil
	}
	return true, nr, nil
}

// MarkBatchStarted stamps agent last_run_at, schedules next_run_at (+interval),
// and flips lead_search_status to "searching" so the dashboard can show a toast.
func (s *Store) MarkBatchStarted(ctx context.Context, campaignID string, interval time.Duration) error {
	if campaignID == "" {
		return nil
	}
	if interval <= 0 {
		interval = 14 * time.Hour
	}
	secs := int64(interval.Seconds())
	if secs < 60 {
		secs = 60
	}
	_, err := s.pool.Exec(ctx, `
		update agents
		set last_run_at = now(),
		    next_run_at = now() + make_interval(secs => $2::int),
		    lead_search_status = 'searching',
		    lead_search_started_at = now(),
		    updated_at = now()
		where campaign_id = $1`,
		campaignID, secs)
	return err
}

// MarkBatchFinished clears lead_search_status so the UI "Searching leads" toast disappears.
func (s *Store) MarkBatchFinished(ctx context.Context, campaignID string) error {
	if campaignID == "" {
		return nil
	}
	_, err := s.pool.Exec(ctx, `
		update agents
		set lead_search_status = 'idle',
		    updated_at = now()
		where campaign_id = $1`,
		campaignID)
	return err
}

// ActiveLeadSearch reports whether the campaign's agent is mid batch lead search.
// Stale "searching" rows older than maxAge are treated as idle (watcher crash safety).
func (s *Store) ActiveLeadSearch(ctx context.Context, campaignID string, maxAge time.Duration) (searching bool, agentName string, err error) {
	if campaignID == "" {
		return false, "", nil
	}
	if maxAge <= 0 {
		maxAge = 10 * time.Hour
	}
	var status string
	var started *time.Time
	var name string
	err = s.pool.QueryRow(ctx, `
		select coalesce(lead_search_status, 'idle'),
		       lead_search_started_at,
		       coalesce(name, '')
		from agents
		where campaign_id = $1
		limit 1`, campaignID).Scan(&status, &started, &name)
	if err != nil {
		return false, "", err
	}
	if !strings.EqualFold(strings.TrimSpace(status), "searching") {
		return false, name, nil
	}
	if started != nil && time.Since(started.UTC()) > maxAge {
		// Auto-heal stuck flag so the toast cannot linger after a crash.
		_ = s.MarkBatchFinished(ctx, campaignID)
		return false, name, nil
	}
	return true, name, nil
}

// PauseWatcherJobsExcept marks jobs for other campaigns paused so a batch
// cannot keep working deleted/old profiles after the user moved on.
func (s *Store) PauseWatcherJobsExcept(ctx context.Context, campaignID string) (int64, error) {
	if campaignID == "" {
		return 0, nil
	}
	tag, err := s.pool.Exec(ctx, `
		update watcher_jobs
		set status = 'paused', updated_at = now()
		where campaign_id <> $1
		  and status in ('pending', 'active')`, campaignID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// EnsureBatchWatcherJobs makes sure a campaign has enough jobs across all five
// signal kinds for a ~1h / 35-lead batch window (competitors + pain keywords +
// hiring + job_change + funding). Idempotent per target_url / keyword.
// industries come from campaigns.industries (ICP) when available.
// titles should be campaign decision_maker_roles from onboarding ICP.
func (s *Store) EnsureBatchWatcherJobs(ctx context.Context, campaignID string, titles, seniorities, painKeywords []string) (int, error) {
	if campaignID == "" {
		return 0, fmt.Errorf("store: campaign id required")
	}
	if len(titles) == 0 {
		// Prefer campaign ICP roles over generic sales defaults.
		if t, err := s.CampaignBuyerTitles(ctx, campaignID); err == nil && len(t) > 0 {
			titles = t
		} else {
			titles = signalstore.DefaultSalesBuyerTitles()
		}
	}
	industries, _ := s.CampaignICPIndustries(ctx, campaignID)
	if len(industries) == 0 {
		industries = signalstore.DefaultB2BICPIndustries()
	}
	// Countries from onboarding ICP - required so people search uses geoUrn
	// (otherwise LinkedIn returns the cookie account's local suggestions).
	locations, _ := s.CampaignICPCountries(ctx, campaignID)
	if len(locations) == 0 {
		// Safe default for B2B SaaS outbound when user left countries blank.
		locations = []string{"United States", "United Kingdom", "Canada", "Australia"}
	}
	if len(painKeywords) == 0 {
		painKeywords = []string{
			"Sales Automation Software",
			"Sales Prospecting Tools",
			"Lead Generation Tools",
			"Outbound pipeline",
			"Revenue Operations Tools",
			"AI Outreach",
			"Demand Generation",
			"Sales Engagement Platform",
			"B2B lead qualification",
			"Cold email tools",
		}
	}

	added := 0
	withICP := func(j signalstore.WatcherJob) signalstore.WatcherJob {
		j.ICPTitles = titles
		j.ICPSeniorities = seniorities
		j.ICPIndustries = industries
		j.ICPLocations = locations
		j.Status = signalstore.StatusPending
		return j
	}

	// ── 1) PRIMARY: job_change under ~90d - one job per ICP buyer title ──────
	// LinkedIn "recentlyChangedJobs" filter + title + geo; company ICP gate at promote.
	jcTitles := titles
	if len(jcTitles) > 12 {
		jcTitles = jcTitles[:12] // keep claim pool focused, non-aggressive
	}
	for _, title := range jcTitles {
		title = strings.TrimSpace(title)
		if title == "" {
			continue
		}
		n, err := s.ensureJob(ctx, withICP(signalstore.WatcherJob{
			CampaignID: campaignID, JobKind: signalstore.JobJobChange, TargetKeyword: title,
		}))
		if err != nil {
			return added, err
		}
		added += n
	}

	// ── 2) Hiring (ICP titles) ───────────────────────────────────────────────
	for _, title := range jcTitles {
		title = strings.TrimSpace(title)
		if title == "" {
			continue
		}
		n, err := s.ensureJob(ctx, withICP(signalstore.WatcherJob{
			CampaignID: campaignID, JobKind: signalstore.JobHiring, TargetKeyword: title,
		}))
		if err != nil {
			return added, err
		}
		added += n
	}

	// ── 3) Pain keywords (secondary volume) ──────────────────────────────────
	for _, kw := range painKeywords {
		n, err := s.ensureJob(ctx, withICP(signalstore.WatcherJob{
			CampaignID: campaignID, JobKind: signalstore.JobPainKeywords, TargetKeyword: kw,
		}))
		if err != nil {
			return added, err
		}
		added += n
	}

	// ── 4) Funding ───────────────────────────────────────────────────────────
	n, err := s.ensureJob(ctx, withICP(signalstore.WatcherJob{
		CampaignID: campaignID, JobKind: signalstore.JobFunding, TargetKeyword: "Series A SaaS",
	}))
	if err != nil {
		return added, err
	}
	added += n

	// ── 5) Competitors last (still useful, not the main volume source) ───────
	// Cap to top 5 peers so job_change jobs get more claim slots.
	comps := DefaultSalesCompetitorURLs()
	if len(comps) > 5 {
		comps = comps[:5]
	}
	for _, u := range comps {
		n, err := s.ensureJob(ctx, withICP(signalstore.WatcherJob{
			CampaignID: campaignID, JobKind: signalstore.JobCompetitorPosts, TargetURL: u,
		}))
		if err != nil {
			return added, err
		}
		added += n
	}
	return added, nil
}

// CampaignICPCountries reads campaigns.countries for geo-targeted people search.
func (s *Store) CampaignICPCountries(ctx context.Context, campaignID string) ([]string, error) {
	var countries []string
	err := s.pool.QueryRow(ctx, `
		select coalesce(countries, '{}') from campaigns where id = $1`, campaignID).Scan(&countries)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(countries))
	seen := map[string]struct{}{}
	for _, c := range countries {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		k := strings.ToLower(c)
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, c)
	}
	return out, nil
}

func (s *Store) ensureJob(ctx context.Context, j signalstore.WatcherJob) (int, error) {
	var exists bool
	var err error
	// job_change / hiring / pain are keyed by target_keyword so we can run many
	// title-specific strategic job-change searches (not a single global slot).
	switch j.JobKind {
	case signalstore.JobCompetitorPosts:
		err = s.pool.QueryRow(ctx, `
			select exists(select 1 from watcher_jobs
			  where campaign_id=$1 and job_kind=$2 and target_url=$3)`,
			j.CampaignID, j.JobKind, j.TargetURL).Scan(&exists)
	case signalstore.JobPainKeywords, signalstore.JobJobChange, signalstore.JobHiring:
		err = s.pool.QueryRow(ctx, `
			select exists(select 1 from watcher_jobs
			  where campaign_id=$1 and job_kind=$2 and target_keyword=$3)`,
			j.CampaignID, j.JobKind, j.TargetKeyword).Scan(&exists)
	default:
		err = s.pool.QueryRow(ctx, `
			select exists(select 1 from watcher_jobs
			  where campaign_id=$1 and job_kind=$2)`,
			j.CampaignID, j.JobKind).Scan(&exists)
	}
	if err != nil {
		return 0, fmt.Errorf("store: ensure job exists: %w", err)
	}
	if exists {
		// Refresh ICP payload so batch uses current buyer titles + unlock for claim.
		pl := string(payloadJSON(j))
		_, err = s.pool.Exec(ctx, `
			update watcher_jobs
			set payload = $2::jsonb, status = 'pending', last_polled_at = null, updated_at = now()
			where campaign_id = $1 and job_kind = $3
			  and (
			    ($3 = 'competitor_posts' and target_url = $4) or
			    ($3 in ('pain_keywords','job_change','hiring') and target_keyword = $5) or
			    ($3 not in ('competitor_posts','pain_keywords','job_change','hiring'))
			  )`,
			j.CampaignID, pl, j.JobKind, j.TargetURL, j.TargetKeyword,
		)
		if err != nil {
			return 0, fmt.Errorf("store: refresh job: %w", err)
		}
		return 0, nil
	}
	if _, err := s.InsertWatcherJob(ctx, j); err != nil {
		return 0, err
	}
	return 1, nil
}

// CampaignICPIndustries reads campaigns.industries for company-side ICP matching.
func (s *Store) CampaignICPIndustries(ctx context.Context, campaignID string) ([]string, error) {
	var inds []string
	err := s.pool.QueryRow(ctx, `
		select coalesce(industries, '{}') from campaigns where id = $1`, campaignID).Scan(&inds)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(inds))
	for _, i := range inds {
		i = strings.TrimSpace(i)
		if i != "" {
			out = append(out, i)
		}
	}
	return out, nil
}

// UnlockAllWatcherJobs clears last_polled_at so a new batch can claim every job.
func (s *Store) UnlockAllWatcherJobs(ctx context.Context, campaignID string) (int64, error) {
	tag, err := s.pool.Exec(ctx, `
		update watcher_jobs
		set last_polled_at = null, status = 'pending', updated_at = now()
		where ($1 = '' or campaign_id = $1)
		  and status in ('pending','active')`, campaignID)
	if err != nil {
		return 0, fmt.Errorf("store: unlock watcher jobs: %w", err)
	}
	return tag.RowsAffected(), nil
}
