package watcher_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/watcher"
)

// countingRepo wraps Memory and counts Claim/Release to detect claim-release spam.
type countingRepo struct {
	*signalstore.Memory
	claims   atomic.Int64
	releases atomic.Int64
}

func (c *countingRepo) ClaimJobs(ctx context.Context, limit int, staleAfter time.Duration, campaignID string) ([]signalstore.WatcherJob, error) {
	c.claims.Add(1)
	return c.Memory.ClaimJobs(ctx, limit, staleAfter, campaignID)
}

func (c *countingRepo) ReleaseJob(ctx context.Context, jobID string) error {
	c.releases.Add(1)
	return c.Memory.ReleaseJob(ctx, jobID)
}

// TestNoClaimReleaseSpinDuringGap is the regression guard for the production spam:
// "release job — no ready account" every ~1s. After one successful poll, the account
// enters its inter-call gap; further RunOnce calls must sleep WITHOUT ClaimJobs or
// ReleaseJob.
func TestNoClaimReleaseSpinDuringGap(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mem := signalstore.NewMemory()
	for i := 0; i < 5; i++ {
		_, _ = mem.InsertJob(ctx, signalstore.WatcherJob{
			CampaignID: "c1", JobKind: signalstore.JobPainKeywords,
			TargetKeyword: "kw", Status: signalstore.StatusPending,
		})
	}
	repo := &countingRepo{Memory: mem}

	const gap = 500 * time.Millisecond
	pool := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads:  100,
		MinGap:      gap,
		MaxGap:      gap,
		BurstWindow: time.Hour,
		BurstCap:    50,
	}))
	pool.Add("u", "cookie")

	var polls atomic.Int64
	stub := &countingStub{n: &polls}

	w := watcher.New(repo, pool, stub, nil)
	w.RequireAccount = true
	w.IdleSleep = 50 * time.Millisecond
	w.StaleAfter = time.Second
	w.JobsPerTick = 12

	// --- phase 1: first ready poll ---
	_, _, err := w.RunOnce(ctx)
	if err != nil && ctx.Err() == nil {
		t.Fatal(err)
	}
	if polls.Load() != 1 {
		t.Fatalf("phase1: expected exactly 1 poll, got %d", polls.Load())
	}
	claimsAfterPoll := repo.claims.Load()
	releasesAfterPoll := repo.releases.Load()
	if claimsAfterPoll != 1 {
		t.Fatalf("phase1: expected 1 ClaimJobs, got %d", claimsAfterPoll)
	}
	if releasesAfterPoll != 0 {
		t.Fatalf("phase1: expected 0 releases on success path, got %d", releasesAfterPoll)
	}

	// --- phase 2: force long cooling so no tick can become ready ---
	acct := pool.Accounts()[0]
	// RecordSuccess already set nextAllowed ≈ now+gap; push it further so the
	// short sleeps inside RunOnce cannot exhaust the wait.
	acct.RecordSuccess(time.Now().Add(30 * time.Second)) // burns budget + far nextAllowed

	// Drain any remaining gap from the first RecordSuccess by waiting past it,
	// but nextAllowed is still far (30s+gap from RecordSuccess above).
	// Actually RecordSuccess sets nextAllowed = now.Add(gap) relative to the
	// *argument* time — so nextAllowed = now+30s+gap. Good.

	claimsBeforeGapSpam := repo.claims.Load()
	releasesBeforeGapSpam := repo.releases.Load()
	pollsBeforeGapSpam := polls.Load()

	// Many rapid RunOnce while cooling — must not claim or release.
	for i := 0; i < 8; i++ {
		// Cap per-call with a short context so we don't wait the full 15s sleep.
		tickCtx, tickCancel := context.WithTimeout(ctx, 80*time.Millisecond)
		_, _, _ = w.RunOnce(tickCtx)
		tickCancel()
		if ctx.Err() != nil {
			break
		}
	}

	claimsGap := repo.claims.Load() - claimsBeforeGapSpam
	releasesGap := repo.releases.Load() - releasesBeforeGapSpam
	pollsGap := polls.Load() - pollsBeforeGapSpam

	if claimsGap != 0 {
		t.Fatalf("SPIN: ClaimJobs during account gap: +%d claims (total=%d)", claimsGap, repo.claims.Load())
	}
	if releasesGap != 0 {
		t.Fatalf("SPIN: ReleaseJob during account gap: +%d releases (total=%d)", releasesGap, repo.releases.Load())
	}
	if pollsGap != 0 {
		t.Fatalf("SPIN: polled during account gap: +%d", pollsGap)
	}

	t.Logf("healthy scheduler: claims=%d releases=%d polls=%d (gap phase: +0/+0/+0)",
		repo.claims.Load(), repo.releases.Load(), polls.Load())
}

// TestGapSleepDoesNotClaimEvenWhenJobsQueued proves the pre-claim gate:
// with account cooling and many pending jobs, a full RunOnce (allowed to sleep)
// still never calls ClaimJobs while wait > 0. After the gap expires it may claim once.
func TestGapSleepDoesNotClaimEvenWhenJobsQueued(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	mem := signalstore.NewMemory()
	for i := 0; i < 12; i++ {
		_, _ = mem.InsertJob(ctx, signalstore.WatcherJob{
			CampaignID: "c-queue", JobKind: signalstore.JobPainKeywords,
			TargetKeyword: "kw", Status: signalstore.StatusPending,
		})
	}
	repo := &countingRepo{Memory: mem}

	const gap = 200 * time.Millisecond
	pool := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads:  100,
		MinGap:      gap,
		MaxGap:      gap,
		BurstWindow: time.Hour,
		BurstCap:    50,
	}))
	pool.Add("u", "cookie")
	// Put account into gap immediately.
	pool.Accounts()[0].RecordSuccess(time.Now())

	var polls atomic.Int64
	w := watcher.New(repo, pool, &countingStub{n: &polls}, nil)
	w.RequireAccount = true
	w.StaleAfter = time.Second
	w.JobsPerTick = 12

	// First RunOnce: should sleep ~gap, then either claim once (if recheck ready)
	// or return without claim. Must never release.
	_, _, err := w.RunOnce(ctx)
	if err != nil && ctx.Err() == nil {
		t.Fatal(err)
	}
	if repo.releases.Load() != 0 {
		t.Fatalf("must never ReleaseJob on gap path, releases=%d", repo.releases.Load())
	}
	// At most one claim after sleep+recheck (account becomes ready).
	if repo.claims.Load() > 1 {
		t.Fatalf("expected at most 1 claim after one gap sleep, got %d", repo.claims.Load())
	}
	// With recheck after sleep, we should typically poll once when gap is short.
	if polls.Load() > 1 {
		t.Fatalf("expected at most 1 poll, got %d", polls.Load())
	}
	t.Logf("gap+queue: claims=%d releases=%d polls=%d", repo.claims.Load(), repo.releases.Load(), polls.Load())
}

// TestClaimLimitEqualsReadyAccounts ensures we never claim more jobs than ready accounts
// (which used to leave a batch of claims that then all hit "no ready account" and release).
func TestClaimLimitEqualsReadyAccounts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	mem := signalstore.NewMemory()
	for i := 0; i < 20; i++ {
		_, _ = mem.InsertJob(ctx, signalstore.WatcherJob{
			CampaignID: "c-limit", JobKind: signalstore.JobPainKeywords,
			TargetKeyword: "kw", Status: signalstore.StatusPending,
		})
	}
	repo := &countingRepo{Memory: mem}

	pool := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads:  100,
		MinGap:      time.Millisecond,
		MaxGap:      time.Millisecond,
		BurstWindow: time.Hour,
		BurstCap:    50,
	}))
	// Single account → at most 1 job claimed per tick.
	pool.Add("only", "cookie")

	var polls atomic.Int64
	w := watcher.New(repo, pool, &countingStub{n: &polls}, nil)
	w.RequireAccount = true
	w.StaleAfter = 0 // every job always claimable if pending
	w.JobsPerTick = 12

	_, _, err := w.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if polls.Load() != 1 {
		t.Fatalf("single account must process exactly 1 job/tick, polls=%d", polls.Load())
	}
	if repo.releases.Load() != 0 {
		t.Fatalf("must not release when claim limit matches ready accounts, releases=%d", repo.releases.Load())
	}
	// Remaining jobs still pending (never stamped).
	pending := 0
	list, _ := mem.ListJobs(ctx, "c-limit")
	for _, j := range list {
		if j.Status == signalstore.StatusPending && j.LastPolledAt == nil {
			pending++
		}
	}
	if pending < 19 {
		t.Fatalf("expected >=19 unclaimed pending jobs, pending_unclaimed=%d", pending)
	}
}

type countingStub struct {
	n *atomic.Int64
}

func (c *countingStub) Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]watcher.Finding, error) {
	if c.n != nil {
		c.n.Add(1)
	}
	return []watcher.Finding{{
		PersonLinkedInURL: "https://linkedin.com/in/test-person",
		PersonName:        "Test Person",
		PersonTitle:       "VP Sales at Acme SaaS",
		CompanyName:       "Acme SaaS",
		SourceURL:         "https://www.linkedin.com/feed/update/urn:li:activity:1",
		TextSnippet:       "How much does this cost for our team?",
		SignalKind:        signalstore.KindPainPost,
	}}, nil
}
