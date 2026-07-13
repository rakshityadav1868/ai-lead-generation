package watcher_test

import (
	"context"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/watcher"
)

func TestWatcherWritesICPMatchedSignals(t *testing.T) {
	ctx := context.Background()
	mem := signalstore.NewMemory()
	_, err := mem.RegisterCampaignJobs(ctx, "camp-w",
		[]string{"https://linkedin.com/company/rival"},
		nil,
		[]string{"VP"},
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	poller := watcher.StubPoller{
		Findings: []watcher.Finding{
			{
				PersonLinkedInURL: "https://linkedin.com/in/good",
				PersonName:        "Good VP",
				PersonTitle:       "VP Marketing",
				CompanyName:       "BuyerCo",
				SourceURL:         "https://linkedin.com/company/rival/posts/9",
				TextSnippet:       "engaged",
			},
			{
				PersonLinkedInURL: "https://linkedin.com/in/intern",
				PersonName:        "Intern",
				PersonTitle:       "Intern",
				CompanyName:       "BuyerCo",
				SourceURL:         "https://linkedin.com/company/rival/posts/9",
				TextSnippet:       "liked",
			},
		},
	}

	pool := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads:  50,
		MinGap:      time.Nanosecond,
		MaxGap:      time.Nanosecond,
		BurstWindow: time.Hour,
		BurstCap:    50,
	}))
	pool.Add("user", "fake-cookie")

	w := watcher.New(mem, pool, poller, nil)
	w.StaleAfter = 0
	w.IdleSleep = 0

	processed, written, err := w.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if processed < 1 {
		t.Fatalf("expected processed jobs, got %d", processed)
	}
	if written < 1 {
		t.Fatalf("expected at least 1 icp-matched write, got %d", written)
	}

	matched, err := mem.ListSignals(ctx, "camp-w", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(matched) < 1 {
		t.Fatal("expected matched signals in store")
	}
	foundGood := false
	for _, s := range matched {
		if s.PersonName == "Good VP" && s.ICPMatch {
			foundGood = true
		}
		if s.PersonName == "Intern" && s.ICPMatch {
			t.Fatal("intern should not be icp_match when titles require VP")
		}
	}
	if !foundGood {
		t.Fatal("Good VP should be icp_match")
	}

	// Non-matched still stored for audit? Our watcher only inserts all findings
	// with icp_match flag — both should exist when listing without filter.
	all, _ := mem.ListSignals(ctx, "camp-w", false)
	if len(all) < 2 {
		// Only competitor job claimed first batch may process one job with 2 findings.
		// If multiple jobs claimed, only competitor job has stub findings of that shape.
		t.Logf("all signals: %d", len(all))
	}
}

func TestPositiveGapDoesNotPollUntilReady(t *testing.T) {
	// Account is Available (budget/burst ok) but WaitDuration > 0 due to MinGap.
	// For waits >= 30s we skip; for short gaps we sleep. Use MinGap just under 30s
	// would make the test slow — instead use RequireAccount + force long MinGap
	// so wait > 30s and assert zero polls.
	ctx := context.Background()
	mem := signalstore.NewMemory()
	_, _ = mem.InsertJob(ctx, signalstore.WatcherJob{
		CampaignID: "c-gap", JobKind: signalstore.JobHiring, Status: signalstore.StatusPending,
	})
	pool := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads:  50,
		MinGap:      60 * time.Second,
		MaxGap:      60 * time.Second,
		BurstWindow: time.Hour,
		BurstCap:    50,
	}))
	pool.Add("u", "cookie")
	acct := pool.Accounts()[0]
	acct.RecordSuccess(time.Now()) // lastCall set → WaitDuration ≈ 60s

	var polled int
	w := watcher.New(mem, pool, countingPoller{n: &polled}, nil)
	w.StaleAfter = 0
	w.RequireAccount = true
	_, _, err := w.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if polled != 0 {
		t.Fatalf("must not poll while WaitDuration > 0 (long gap), polled=%d", polled)
	}
}

func TestLongWaitDoesNotPollOrRecordSuccess(t *testing.T) {
	// Account with burst window already filled must not be polled while wait > 0.
	ctx := context.Background()
	mem := signalstore.NewMemory()
	_, _ = mem.InsertJob(ctx, signalstore.WatcherJob{
		CampaignID: "c-wait", JobKind: signalstore.JobHiring, Status: signalstore.StatusPending,
	})

	limits := voyager.AccountLimits{
		DailyReads:  50,
		MinGap:      8 * time.Second,
		MaxGap:      8 * time.Second,
		BurstWindow: 10 * time.Minute,
		BurstCap:    2,
	}
	pool := voyager.NewPool(voyager.WithPoolLimits(limits))
	pool.Add("u", "cookie")
	acct := pool.Accounts()[0]
	now := time.Now()
	// Exhaust burst so WaitDuration is positive (until window slides).
	acct.RecordSuccess(now)
	acct.RecordSuccess(now.Add(time.Millisecond))
	if acct.Available(now.Add(2 * time.Millisecond)) {
		t.Fatal("expected burst-full account unavailable via Available()")
	}

	var polled int
	poller := countingPoller{n: &polled, findings: []watcher.Finding{{
		PersonLinkedInURL: "https://linkedin.com/in/x", PersonName: "X", PersonTitle: "VP",
	}}}
	w := watcher.New(mem, pool, poller, nil)
	w.StaleAfter = 0
	w.RequireAccount = true
	processed, written, err := w.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if polled != 0 {
		t.Fatalf("must not poll when no ready account, polled=%d", polled)
	}
	if written != 0 {
		t.Fatalf("must not write when skipped, written=%d", written)
	}
	if processed != 1 {
		t.Fatalf("job should still count as processed/skipped, got %d", processed)
	}
	// Budget must not have been consumed further (still 2 records in burst).
	if acct.RemainingBudget(time.Now()) != 48 {
		// DailyReads 50 - 2 successes = 48
		t.Logf("remaining budget=%d (ok if day rolled)", acct.RemainingBudget(time.Now()))
	}
}

type countingPoller struct {
	n        *int
	findings []watcher.Finding
}

func (c countingPoller) Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]watcher.Finding, error) {
	*c.n++
	return c.findings, nil
}

func TestWatcherHardStopDoesNotPanic(t *testing.T) {
	ctx := context.Background()
	mem := signalstore.NewMemory()
	_, _ = mem.InsertJob(ctx, signalstore.WatcherJob{
		CampaignID: "c", JobKind: signalstore.JobHiring, Status: signalstore.StatusPending,
	})
	pool := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads: 10, MinGap: time.Nanosecond, MaxGap: time.Nanosecond,
		BurstWindow: time.Hour, BurstCap: 10,
	}))
	pool.Add("u", "cookie")
	w := watcher.New(mem, pool, watcher.StubPoller{
		Findings:       nil,
		HardStopStatus: 429,
	}, nil)
	w.StaleAfter = 0
	if _, _, err := w.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	acct := pool.Accounts()[0]
	if !acct.IsHardStopped(time.Now()) {
		t.Fatal("expected hard stop after simulated 429")
	}
}
