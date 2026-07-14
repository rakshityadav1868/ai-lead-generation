package store

import (
	"context"
	"fmt"
	"strings"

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

// EnsureBatchWatcherJobs makes sure a campaign has enough jobs across all five
// signal kinds for a 12–14h / 50-lead batch (competitors + pain keywords +
// hiring + job_change + funding). Idempotent per target_url / keyword.
// industries come from campaigns.industries (ICP) when available.
func (s *Store) EnsureBatchWatcherJobs(ctx context.Context, campaignID string, titles, seniorities, painKeywords []string) (int, error) {
	if campaignID == "" {
		return 0, fmt.Errorf("store: campaign id required")
	}
	if len(titles) == 0 {
		titles = signalstore.DefaultSalesBuyerTitles()
	}
	industries, _ := s.CampaignICPIndustries(ctx, campaignID)
	if len(industries) == 0 {
		industries = signalstore.DefaultB2BICPIndustries()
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
	// Competitors
	for _, u := range DefaultSalesCompetitorURLs() {
		n, err := s.ensureJob(ctx, signalstore.WatcherJob{
			CampaignID: campaignID, JobKind: signalstore.JobCompetitorPosts, TargetURL: u,
			ICPTitles: titles, ICPSeniorities: seniorities, ICPIndustries: industries,
			Status: signalstore.StatusPending,
		})
		if err != nil {
			return added, err
		}
		added += n
	}
	// Pain keywords
	for _, kw := range painKeywords {
		n, err := s.ensureJob(ctx, signalstore.WatcherJob{
			CampaignID: campaignID, JobKind: signalstore.JobPainKeywords, TargetKeyword: kw,
			ICPTitles: titles, ICPSeniorities: seniorities, ICPIndustries: industries,
			Status: signalstore.StatusPending,
		})
		if err != nil {
			return added, err
		}
		added += n
	}
	// Single-slot kinds
	for _, j := range []signalstore.WatcherJob{
		{CampaignID: campaignID, JobKind: signalstore.JobHiring, TargetKeyword: "VP Sales",
			ICPTitles: titles, ICPSeniorities: seniorities, ICPIndustries: industries,
			Status: signalstore.StatusPending},
		{CampaignID: campaignID, JobKind: signalstore.JobJobChange, TargetKeyword: "VP Sales",
			ICPTitles: titles, ICPSeniorities: seniorities, ICPIndustries: industries,
			Status: signalstore.StatusPending},
		{CampaignID: campaignID, JobKind: signalstore.JobFunding, TargetKeyword: "Series A SaaS",
			ICPTitles: titles, ICPSeniorities: seniorities, ICPIndustries: industries,
			Status: signalstore.StatusPending},
	} {
		n, err := s.ensureJob(ctx, j)
		if err != nil {
			return added, err
		}
		added += n
	}
	return added, nil
}

func (s *Store) ensureJob(ctx context.Context, j signalstore.WatcherJob) (int, error) {
	var exists bool
	var err error
	switch j.JobKind {
	case signalstore.JobCompetitorPosts:
		err = s.pool.QueryRow(ctx, `
			select exists(select 1 from watcher_jobs
			  where campaign_id=$1 and job_kind=$2 and target_url=$3)`,
			j.CampaignID, j.JobKind, j.TargetURL).Scan(&exists)
	case signalstore.JobPainKeywords:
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
			    ($3 = 'pain_keywords' and target_keyword = $5) or
			    ($3 not in ('competitor_posts','pain_keywords'))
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
