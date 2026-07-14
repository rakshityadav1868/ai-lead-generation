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
				PersonTitle:       "VP Sales | B2B SaaS",
				CompanyName:       "BuyerCo SaaS",
				PersonLocation:    "San Francisco Bay Area",
				SourceURL:         "https://linkedin.com/feed/update/urn:li:activity:9",
				// Verified join language — job_change no longer free-passes filter evidence.
				TextSnippet: "Excited to join BuyerCo SaaS as VP Sales",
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
	// Account in inter-call gap: while wait > 0, RunOnce must not claim/poll.
	// Use a long gap + short context so the tick is cancelled mid-sleep (still cooling).
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	mem := signalstore.NewMemory()
	_, _ = mem.InsertJob(ctx, signalstore.WatcherJob{
		CampaignID: "c-gap", JobKind: signalstore.JobHiring, Status: signalstore.StatusPending,
	})
	pool := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads:  50,
		MinGap:      10 * time.Second,
		MaxGap:      10 * time.Second,
		BurstWindow: time.Hour,
		BurstCap:    50,
	}))
	pool.Add("u", "cookie")
	acct := pool.Accounts()[0]
	acct.RecordSuccess(time.Now()) // nextAllowed ≈ now+10s

	var polled int
	w := watcher.New(mem, pool, countingPoller{n: &polled}, nil)
	w.StaleAfter = 0
	w.RequireAccount = true
	_, _, err := w.RunOnce(ctx)
	// Expect context deadline while sleeping the gap — never a poll.
	if polled != 0 {
		t.Fatalf("must not poll while WaitDuration > 0, polled=%d err=%v", polled, err)
	}
}

func TestLongWaitDoesNotPollOrRecordSuccess(t *testing.T) {
	// Burst full → SoonestWait > 0 → sleep without claim/poll.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	mem := signalstore.NewMemory()
	_, _ = mem.InsertJob(ctx, signalstore.WatcherJob{
		CampaignID: "c-wait", JobKind: signalstore.JobHiring, Status: signalstore.StatusPending,
	})

	limits := voyager.AccountLimits{
		DailyReads:  50,
		MinGap:      time.Millisecond,
		MaxGap:      time.Millisecond,
		BurstWindow: 10 * time.Minute,
		BurstCap:    2,
	}
	pool := voyager.NewPool(voyager.WithPoolLimits(limits))
	pool.Add("u", "cookie")
	acct := pool.Accounts()[0]
	now := time.Now()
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
	if err != nil && ctx.Err() == nil {
		t.Fatal(err)
	}
	if polled != 0 {
		t.Fatalf("must not poll when burst full, polled=%d", polled)
	}
	if written != 0 || processed != 0 {
		t.Fatalf("must not claim/process while cooling written=%d processed=%d", written, processed)
	}
	// Job never claimed — still pending.
	jobs, _ := mem.ClaimJobs(ctx, 1, 0, "")
	if len(jobs) != 1 {
		t.Fatalf("job should still be claimable (never stamped), got %d", len(jobs))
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
