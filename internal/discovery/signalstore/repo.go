package signalstore

import (
	"context"
	"time"
)

// Repository is the store surface the Watcher and voyager reader depend on.
// *Memory and *store.Store (via adapter) both implement this.
type Repository interface {
	InsertSignal(ctx context.Context, s Signal) (Signal, error)
	ListSignals(ctx context.Context, campaignID string, onlyICPMatch bool) ([]Signal, error)
	InsertJob(ctx context.Context, j WatcherJob) (WatcherJob, error)
	// ClaimJobs claims due jobs. campaignID empty = any campaign; non-empty scopes to that campaign.
	ClaimJobs(ctx context.Context, limit int, staleAfter time.Duration, campaignID string) ([]WatcherJob, error)
	// ReleaseJob puts a claimed-but-unprocessed job back in the queue immediately
	// (clears last_polled_at) so one slow account does not park 12 jobs for stale_after.
	ReleaseJob(ctx context.Context, jobID string) error
	ListJobs(ctx context.Context, campaignID string) ([]WatcherJob, error)
	RegisterCampaignJobs(ctx context.Context, campaignID string, competitorURLs, keywords, titles, seniorities []string) (int, error)
	// PromoteWarmLead writes an ICP-matched signal into people/companies for Contacts.
	// Returns isNew=true only on first insert of that LinkedIn profile (dedupe for batch target).
	// Memory tracks uniqueness in-process; Postgres checks people.linkedin_url.
	PromoteWarmLead(ctx context.Context, s Signal) (isNew bool, err error)
	// KnownWarmLinkedInURLs returns lowercased /in/ profile URLs already in Contacts
	// for this campaign — used to skip duplicate people-search faces mid-poll.
	KnownWarmLinkedInURLs(ctx context.Context, campaignID string) (map[string]struct{}, error)
	// CountWarmLeads is unique LinkedIn profiles already in Contacts for campaignID.
	// Empty campaignID counts all warm leads the store tracks (batch restart progress).
	CountWarmLeads(ctx context.Context, campaignID string) (int, error)
}
