// Package watcher is the always-on LinkedIn signal poller.
// It claims watcher_jobs, paces work across a voyager account pool, and writes
// linkedin_signals with write-time ICP matching.
//
// HTTP is injectable: production uses a real Voyager client; tests inject a
// stub Poller that returns synthetic findings without network.
package watcher

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// Finding is one raw poll result before ICP matching / persistence.
type Finding struct {
	SignalKind        string
	PersonLinkedInURL string
	PersonName        string
	PersonTitle       string
	CompanyDomain     string
	CompanyName       string
	SourceURL         string
	TextSnippet       string
	ObservedAt        time.Time
}

// Poller executes one job against LinkedIn (or a test double).
// account may be nil in dry mode; implementations must tolerate it.
type Poller interface {
	Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]Finding, error)
}

// DryPoller returns no network findings — used when cookies are missing or
// VOYAGER_DRY_RUN=1. Still exercises claim → (empty) write paths.
type DryPoller struct{}

func (DryPoller) Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]Finding, error) {
	_ = ctx
	_ = account
	_ = job
	return nil, nil
}

// StubPoller returns fixed findings for tests (and optional demo mode).
type StubPoller struct {
	Findings []Finding
	// HardStopStatus when >0 makes the watcher treat the account as hard-stopped
	// after the poll (simulates 429 handling without HTTP).
	HardStopStatus int
	HardStopLoc    string
}

func (s StubPoller) Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]Finding, error) {
	_ = ctx
	if s.HardStopStatus != 0 && account != nil {
		if voyager.ClassifyHTTPError(s.HardStopStatus, s.HardStopLoc, "") {
			account.HardStop(time.Now())
		}
	}
	out := make([]Finding, len(s.Findings))
	copy(out, s.Findings)
	for i := range out {
		if out[i].ObservedAt.IsZero() {
			out[i].ObservedAt = time.Now().UTC()
		}
		if out[i].SignalKind == "" {
			out[i].SignalKind = kindForJob(job)
		}
	}
	return out, nil
}

// Watcher runs poll cycles against a Repository + account Pool.
type Watcher struct {
	repo   signalstore.Repository
	pool   *voyager.Pool
	poller Poller
	log    *slog.Logger

	// StaleAfter controls how soon a job can be reclaimed (default 15m).
	StaleAfter time.Duration
	// JobsPerTick is claim batch size (default 5).
	JobsPerTick int
	// IdleSleep when no account/job is ready (default 2s). Zero in tests.
	IdleSleep time.Duration
	// RequireAccount when true skips Poll if no paced account is ready
	// (production HTTP path). Dry/stub tests leave this false so jobs advance.
	RequireAccount bool
}

// New builds a Watcher. poller defaults to DryPoller when nil.
func New(repo signalstore.Repository, pool *voyager.Pool, poller Poller, log *slog.Logger) *Watcher {
	if poller == nil {
		poller = DryPoller{}
	}
	if log == nil {
		log = slog.Default()
	}
	if pool == nil {
		pool = voyager.NewPool()
	}
	return &Watcher{
		repo:        repo,
		pool:        pool,
		poller:      poller,
		log:         log,
		StaleAfter:  15 * time.Minute,
		JobsPerTick: 5,
		IdleSleep:   2 * time.Second,
	}
}

// pickReadyAccount returns an account that is Available and whose WaitDuration
// is 0 after honouring any positive wait (sleep + re-check). Returns nil when
// no account may be used for a poll right now — never returns an account that
// still has a positive wait (burst recovery / gap).
func (w *Watcher) pickReadyAccount(ctx context.Context, now time.Time) (*voyager.Account, time.Time, error) {
	const maxWaitAttempts = 3
	for attempt := 0; attempt < maxWaitAttempts; attempt++ {
		acct := w.pool.NextAvailable(now)
		if acct == nil {
			return nil, now, nil
		}
		if !acct.Available(now) {
			// NextAvailable should not return this; defensive.
			return nil, now, nil
		}
		wait := acct.WaitDuration(now, w.pool.RNG())
		if wait < 0 {
			// Exhausted / hard-stopped — try another account.
			// Mark by skipping: re-pick next without this one by advancing time
			// zero and continuing the loop after a tiny idle.
			now = now.Add(time.Millisecond)
			continue
		}
		if wait == 0 {
			// Final availability check after wait computation.
			if !acct.Available(now) {
				return nil, now, nil
			}
			return acct, now, nil
		}
		// wait > 0: account is NOT ready. Sleep full wait (capped for ctx), then
		// re-pick — never poll while wait remains positive.
		// Cap single sleep so a long burst recovery does not block the tick forever;
		// after sleep we re-evaluate. If still not ready, return nil for this job.
		sleepFor := wait
		if sleepFor > 30*time.Second {
			// Do not hold the job loop for multi-minute burst windows: defer
			// this account by returning nil (job stays claimed with last_polled_at
			// already stamped; next stale cycle will retry).
			w.log.Info("account not ready (long wait)", "account", acct.ID, "wait", wait.String())
			return nil, now, nil
		}
		select {
		case <-ctx.Done():
			return nil, now, ctx.Err()
		case <-time.After(sleepFor):
		}
		now = time.Now()
		// Re-check the SAME account after short wait.
		if acct.Available(now) && acct.WaitDuration(now, w.pool.RNG()) == 0 {
			return acct, now, nil
		}
		// Otherwise try NextAvailable again.
	}
	return nil, now, nil
}

// RunOnce claims jobs and processes one batch. Safe for unit tests.
func (w *Watcher) RunOnce(ctx context.Context) (processed int, written int, err error) {
	jobs, err := w.repo.ClaimJobs(ctx, w.JobsPerTick, w.StaleAfter)
	if err != nil {
		return 0, 0, err
	}
	now := time.Now()
	for _, job := range jobs {
		select {
		case <-ctx.Done():
			return processed, written, ctx.Err()
		default:
		}

		acct, now2, perr := w.pickReadyAccount(ctx, now)
		now = now2
		if perr != nil {
			return processed, written, perr
		}

		if acct == nil && w.RequireAccount {
			// Production HTTP path: do not call LinkedIn without a paced account.
			// Do not RecordSuccess. Job was claimed; will be reclaimed after StaleAfter.
			w.log.Info("skipping job — no ready account", "job", job.ID)
			processed++
			continue
		}

		// Double-check: never poll if account reports wait > 0 or !Available.
		if acct != nil {
			if !acct.Available(now) || acct.WaitDuration(now, w.pool.RNG()) != 0 {
				w.log.Info("skipping job — account not ready after pick", "job", job.ID, "account", acct.ID)
				if w.RequireAccount {
					processed++
					continue
				}
				acct = nil
			}
		}

		findings, pollErr := w.poller.Poll(ctx, acct, job)
		if pollErr != nil {
			w.log.Warn("watcher poll failed", "job", job.ID, "err", pollErr)
			// On hard-stop classification the poller should have called HardStop;
			// do not RecordSuccess.
			processed++
			continue
		}
		if acct != nil && !acct.IsHardStopped(time.Now()) {
			// Only consume budget when we actually issued a paced call with an account.
			acct.RecordSuccess(time.Now())
		}
		for _, f := range findings {
			icp := signalstore.ICPCriteria{
				Titles:      job.ICPTitles,
				Seniorities: job.ICPSeniorities,
				Industries:  job.ICPIndustries,
				Sizes:       job.ICPSizes,
			}
			match := signalstore.MatchICP(f.PersonTitle, f.CompanyName, f.CompanyDomain, icp)
			sig := signalstore.Signal{
				CampaignID:        job.CampaignID,
				SignalKind:        firstNonEmpty(f.SignalKind, kindForJob(job)),
				PersonLinkedInURL: f.PersonLinkedInURL,
				PersonName:        f.PersonName,
				PersonTitle:       f.PersonTitle,
				CompanyDomain:     f.CompanyDomain,
				CompanyName:       f.CompanyName,
				SourceURL:         f.SourceURL,
				TextSnippet:       f.TextSnippet,
				ICPMatch:          match,
				ObservedAt:        f.ObservedAt,
			}
			if _, ierr := w.repo.InsertSignal(ctx, sig); ierr != nil {
				return processed, written, fmt.Errorf("watcher: insert signal: %w", ierr)
			}
			if match {
				written++
			}
		}
		processed++
		now = time.Now()
	}
	return processed, written, nil
}

// Run loops until ctx is cancelled.
func (w *Watcher) Run(ctx context.Context) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		n, written, err := w.RunOnce(ctx)
		if err != nil && ctx.Err() == nil {
			w.log.Error("watcher tick", "err", err)
		} else if n > 0 {
			w.log.Info("watcher tick", "jobs", n, "signals_matched", written)
		}
		sleep := w.IdleSleep
		if sleep <= 0 {
			sleep = time.Second
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(sleep):
		}
	}
}

func kindForJob(job signalstore.WatcherJob) string {
	switch job.JobKind {
	case signalstore.JobCompetitorPosts:
		return signalstore.KindCompetitorEngagement
	case signalstore.JobPainKeywords:
		return signalstore.KindPainPost
	case signalstore.JobHiring:
		return signalstore.KindHiring
	case signalstore.JobJobChange:
		return signalstore.KindJobChange
	default:
		return signalstore.KindPainPost
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
