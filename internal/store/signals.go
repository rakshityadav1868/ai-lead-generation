package store

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// InsertLinkedInSignal persists one intent signal. Dedupes on the unique index
// when person_linkedin_url is non-empty.
func (s *Store) InsertLinkedInSignal(ctx context.Context, sig signalstore.Signal) (signalstore.Signal, error) {
	if sig.ID == "" {
		sig.ID = newUUID()
	}
	if sig.ObservedAt.IsZero() {
		sig.ObservedAt = time.Now().UTC()
	}
	if sig.CreatedAt.IsZero() {
		sig.CreatedAt = time.Now().UTC()
	}
	_, err := s.pool.Exec(ctx, `
		insert into linkedin_signals (
			id, campaign_id, signal_kind, person_linkedin_url, person_name, person_title,
			company_domain, company_name, source_url, text_snippet, icp_match, observed_at, created_at
		) values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
		on conflict do nothing`,
		sig.ID, sig.CampaignID, sig.SignalKind, sig.PersonLinkedInURL, sig.PersonName, sig.PersonTitle,
		sig.CompanyDomain, sig.CompanyName, sig.SourceURL, sig.TextSnippet, sig.ICPMatch,
		sig.ObservedAt, sig.CreatedAt,
	)
	if err != nil {
		return sig, fmt.Errorf("store: insert linkedin_signal: %w", err)
	}
	return sig, nil
}

// ListLinkedInSignals returns signals for a campaign, optionally only ICP matches.
func (s *Store) ListLinkedInSignals(ctx context.Context, campaignID string, onlyICPMatch bool) ([]signalstore.Signal, error) {
	q := `
		select id, campaign_id, signal_kind, person_linkedin_url, person_name, person_title,
		       company_domain, company_name, source_url, text_snippet, icp_match, observed_at, created_at
		from linkedin_signals
		where campaign_id = $1`
	if onlyICPMatch {
		q += ` and icp_match = true`
	}
	q += ` order by observed_at desc`

	rows, err := s.pool.Query(ctx, q, campaignID)
	if err != nil {
		return nil, fmt.Errorf("store: list linkedin_signals: %w", err)
	}
	defer rows.Close()

	var out []signalstore.Signal
	for rows.Next() {
		var sig signalstore.Signal
		if err := rows.Scan(
			&sig.ID, &sig.CampaignID, &sig.SignalKind, &sig.PersonLinkedInURL, &sig.PersonName, &sig.PersonTitle,
			&sig.CompanyDomain, &sig.CompanyName, &sig.SourceURL, &sig.TextSnippet, &sig.ICPMatch,
			&sig.ObservedAt, &sig.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("store: scan linkedin_signal: %w", err)
		}
		out = append(out, sig)
	}
	return signalstore.SortSignalsByPriority(out), rows.Err()
}

// InsertWatcherJob registers one watcher work item.
func (s *Store) InsertWatcherJob(ctx context.Context, j signalstore.WatcherJob) (signalstore.WatcherJob, error) {
	if j.ID == "" {
		j.ID = newUUID()
	}
	if j.Status == "" {
		j.Status = signalstore.StatusPending
	}
	now := time.Now().UTC()
	if j.CreatedAt.IsZero() {
		j.CreatedAt = now
	}
	j.UpdatedAt = now

	_, err := s.pool.Exec(ctx, `
		insert into watcher_jobs (
			id, campaign_id, job_kind, target_url, target_keyword, status, last_polled_at, payload, created_at, updated_at
		) values ($1,$2,$3,$4,$5,$6,$7,$8::jsonb,$9,$10)`,
		j.ID, j.CampaignID, j.JobKind, j.TargetURL, j.TargetKeyword, j.Status, j.LastPolledAt,
		string(payloadJSON(j)), j.CreatedAt, j.UpdatedAt,
	)
	if err != nil {
		return j, fmt.Errorf("store: insert watcher_job: %w", err)
	}
	return j, nil
}

// ClaimWatcherJobs returns due jobs and stamps last_polled_at.
func (s *Store) ClaimWatcherJobs(ctx context.Context, limit int, staleAfter time.Duration) ([]signalstore.WatcherJob, error) {
	if limit <= 0 {
		limit = 10
	}
	cutoff := time.Now().UTC().Add(-staleAfter)
	rows, err := s.pool.Query(ctx, `
		update watcher_jobs
		set status = 'active',
		    last_polled_at = now(),
		    updated_at = now()
		where id in (
			select id from watcher_jobs
			where status in ('pending', 'active')
			  and (last_polled_at is null or last_polled_at < $1)
			order by last_polled_at nulls first, created_at
			limit $2
			for update skip locked
		)
		returning id, campaign_id, job_kind, target_url, target_keyword, status, last_polled_at, payload, created_at, updated_at`,
		cutoff, limit,
	)
	if err != nil {
		return nil, fmt.Errorf("store: claim watcher_jobs: %w", err)
	}
	defer rows.Close()

	var out []signalstore.WatcherJob
	for rows.Next() {
		var j signalstore.WatcherJob
		var payload []byte
		if err := rows.Scan(
			&j.ID, &j.CampaignID, &j.JobKind, &j.TargetURL, &j.TargetKeyword, &j.Status,
			&j.LastPolledAt, &payload, &j.CreatedAt, &j.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("store: scan watcher_job: %w", err)
		}
		applyPayload(&j, payload)
		out = append(out, j)
	}
	return out, rows.Err()
}

// ReleaseWatcherJob clears last_polled_at so an unprocessed claim is free again.
func (s *Store) ReleaseWatcherJob(ctx context.Context, jobID string) error {
	_, err := s.pool.Exec(ctx, `
		update watcher_jobs
		set status = 'pending', last_polled_at = null, updated_at = now()
		where id = $1`, jobID)
	if err != nil {
		return fmt.Errorf("store: release watcher_job: %w", err)
	}
	return nil
}

// ListWatcherJobs returns jobs for a campaign.
func (s *Store) ListWatcherJobs(ctx context.Context, campaignID string) ([]signalstore.WatcherJob, error) {
	rows, err := s.pool.Query(ctx, `
		select id, campaign_id, job_kind, target_url, target_keyword, status, last_polled_at, payload, created_at, updated_at
		from watcher_jobs where campaign_id = $1 order by created_at`, campaignID)
	if err != nil {
		return nil, fmt.Errorf("store: list watcher_jobs: %w", err)
	}
	defer rows.Close()
	var out []signalstore.WatcherJob
	for rows.Next() {
		var j signalstore.WatcherJob
		var payload []byte
		if err := rows.Scan(
			&j.ID, &j.CampaignID, &j.JobKind, &j.TargetURL, &j.TargetKeyword, &j.Status,
			&j.LastPolledAt, &payload, &j.CreatedAt, &j.UpdatedAt,
		); err != nil {
			return nil, err
		}
		applyPayload(&j, payload)
		out = append(out, j)
	}
	return out, rows.Err()
}

// RegisterWatcherJobsForCampaign seeds competitor + keyword + hiring/job-change jobs.
func (s *Store) RegisterWatcherJobsForCampaign(ctx context.Context, campaignID string, competitorURLs, keywords, titles, seniorities []string) (int, error) {
	n := 0
	for _, u := range competitorURLs {
		if u == "" {
			continue
		}
		if _, err := s.InsertWatcherJob(ctx, signalstore.WatcherJob{
			CampaignID: campaignID, JobKind: signalstore.JobCompetitorPosts, TargetURL: u,
			ICPTitles: titles, ICPSeniorities: seniorities,
		}); err != nil {
			return n, err
		}
		n++
	}
	for _, kw := range keywords {
		if kw == "" {
			continue
		}
		if _, err := s.InsertWatcherJob(ctx, signalstore.WatcherJob{
			CampaignID: campaignID, JobKind: signalstore.JobPainKeywords, TargetKeyword: kw,
			ICPTitles: titles, ICPSeniorities: seniorities,
		}); err != nil {
			return n, err
		}
		n++
	}
	// Hiring + content-gated job_change + funding. Write-time EvaluateBuyer still
	// rejects non-ICP / non-signal junk.
	for _, jk := range []struct {
		kind string
		kw   string
	}{
		{signalstore.JobHiring, ""},
		{signalstore.JobJobChange, "excited to join VP Sales OR Head of Sales OR CRO"},
		{signalstore.JobFunding, "raised Series A OR Series B funding SaaS"},
	} {
		if _, err := s.InsertWatcherJob(ctx, signalstore.WatcherJob{
			CampaignID: campaignID, JobKind: jk.kind, TargetKeyword: jk.kw,
			ICPTitles: titles, ICPSeniorities: seniorities,
		}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// ListUserLinkedInCookies returns at most ONE onboarding li_at (primary account).
// Never all users — outreach/basic identity is a single LinkedIn account.
// Prefer PrimaryUserLinkedInCookie when you only need the string.
func (s *Store) ListUserLinkedInCookies(ctx context.Context) ([]string, error) {
	c, err := s.PrimaryUserLinkedInCookie(ctx)
	if err != nil {
		return nil, err
	}
	if c == "" {
		return nil, nil
	}
	return []string{c}, nil
}

// PrimaryUserLinkedInCookie returns exactly one onboarding LinkedIn cookie:
//  1) Owner of the campaign with the most watcher jobs (active discovery campaign)
//  2) Else most recently updated onboarding_states row with a non-empty li_at
//
// Used for outreach / invites / basic user actions — not heavy discovery (BACKUPs).
func (s *Store) PrimaryUserLinkedInCookie(ctx context.Context) (string, error) {
	var liAt string
	// Prefer the account that owns the busiest watcher campaign.
	err := s.pool.QueryRow(ctx, `
		select coalesce(os.linkedin_li_at, '')
		from watcher_jobs w
		join campaigns c on c.id = w.campaign_id
		join onboarding_states os on os.user_id = c.user_id
		where os.linkedin_li_at is not null and btrim(os.linkedin_li_at) <> ''
		group by os.linkedin_li_at
		order by count(*) desc
		limit 1`).Scan(&liAt)
	if err == nil && strings.TrimSpace(liAt) != "" {
		return strings.TrimSpace(liAt), nil
	}
	// Fallback: single most recently updated connected account.
	err = s.pool.QueryRow(ctx, `
		select coalesce(linkedin_li_at, '')
		from onboarding_states
		where linkedin_li_at is not null and btrim(linkedin_li_at) <> ''
		order by updated_at desc nulls last
		limit 1`).Scan(&liAt)
	if err != nil {
		// No row is fine — empty cookie.
		if strings.Contains(err.Error(), "no rows") {
			return "", nil
		}
		return "", fmt.Errorf("store: primary user linkedin cookie: %w", err)
	}
	return strings.TrimSpace(liAt), nil
}

// UserLinkedInCookie returns the onboarding li_at for one user (outreach / invites).
// Prefer this over BACKUP cookies so connection requests go out as the real user.
// Always one account for that user_id (limit 1).
func (s *Store) UserLinkedInCookie(ctx context.Context, userID string) (string, error) {
	userID = strings.TrimSpace(userID)
	if userID == "" {
		return "", nil
	}
	var liAt string
	err := s.pool.QueryRow(ctx, `
		select coalesce(linkedin_li_at, '') from onboarding_states
		where user_id = $1
		  and linkedin_li_at is not null and btrim(linkedin_li_at) <> ''
		limit 1`, userID).Scan(&liAt)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return "", nil
		}
		return "", fmt.Errorf("store: user linkedin cookie: %w", err)
	}
	return strings.TrimSpace(liAt), nil
}

// CampaignOwnerLinkedInCookie returns the campaign owner's onboarding li_at (one).
func (s *Store) CampaignOwnerLinkedInCookie(ctx context.Context, campaignID string) (string, error) {
	campaignID = strings.TrimSpace(campaignID)
	if campaignID == "" {
		return "", nil
	}
	var liAt string
	err := s.pool.QueryRow(ctx, `
		select coalesce(os.linkedin_li_at, '')
		from campaigns c
		join onboarding_states os on os.user_id = c.user_id
		where c.id = $1
		  and os.linkedin_li_at is not null and btrim(os.linkedin_li_at) <> ''
		limit 1`, campaignID).Scan(&liAt)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return "", nil
		}
		return "", fmt.Errorf("store: campaign owner linkedin cookie: %w", err)
	}
	return strings.TrimSpace(liAt), nil
}

// SignalStoreAdapter adapts *Store to signalstore.Repository.
type SignalStoreAdapter struct {
	S *Store
}

func (a SignalStoreAdapter) InsertSignal(ctx context.Context, s signalstore.Signal) (signalstore.Signal, error) {
	return a.S.InsertLinkedInSignal(ctx, s)
}
func (a SignalStoreAdapter) ListSignals(ctx context.Context, campaignID string, onlyICPMatch bool) ([]signalstore.Signal, error) {
	return a.S.ListLinkedInSignals(ctx, campaignID, onlyICPMatch)
}
func (a SignalStoreAdapter) InsertJob(ctx context.Context, j signalstore.WatcherJob) (signalstore.WatcherJob, error) {
	return a.S.InsertWatcherJob(ctx, j)
}
func (a SignalStoreAdapter) ClaimJobs(ctx context.Context, limit int, staleAfter time.Duration) ([]signalstore.WatcherJob, error) {
	return a.S.ClaimWatcherJobs(ctx, limit, staleAfter)
}
func (a SignalStoreAdapter) ReleaseJob(ctx context.Context, jobID string) error {
	return a.S.ReleaseWatcherJob(ctx, jobID)
}
func (a SignalStoreAdapter) ListJobs(ctx context.Context, campaignID string) ([]signalstore.WatcherJob, error) {
	return a.S.ListWatcherJobs(ctx, campaignID)
}
func (a SignalStoreAdapter) RegisterCampaignJobs(ctx context.Context, campaignID string, competitorURLs, keywords, titles, seniorities []string) (int, error) {
	return a.S.RegisterWatcherJobsForCampaign(ctx, campaignID, competitorURLs, keywords, titles, seniorities)
}
func (a SignalStoreAdapter) PromoteWarmLead(ctx context.Context, s signalstore.Signal) (bool, error) {
	if !s.ICPMatch {
		return false, nil
	}
	_, isNew, err := a.S.UpsertWarmLeadFromSignal(ctx, s)
	return isNew, err
}

func (a SignalStoreAdapter) KnownWarmLinkedInURLs(ctx context.Context, campaignID string) (map[string]struct{}, error) {
	return a.S.ListWarmLeadLinkedInURLs(ctx, campaignID)
}
func (a SignalStoreAdapter) CountWarmLeads(ctx context.Context, campaignID string) (int, error) {
	return a.S.CountWarmLeads(ctx, campaignID)
}
