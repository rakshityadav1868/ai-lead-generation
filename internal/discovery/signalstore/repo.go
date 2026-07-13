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
	ClaimJobs(ctx context.Context, limit int, staleAfter time.Duration) ([]WatcherJob, error)
	ListJobs(ctx context.Context, campaignID string) ([]WatcherJob, error)
	RegisterCampaignJobs(ctx context.Context, campaignID string, competitorURLs, keywords, titles, seniorities []string) (int, error)
}
