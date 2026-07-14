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

// leadFarmStub promotes one ICP buyer per poll (for batch target tests).
type leadFarmStub struct {
	n atomic.Int64
}

func (s *leadFarmStub) Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]watcher.Finding, error) {
	_ = ctx
	_ = account
	i := s.n.Add(1)
	return []watcher.Finding{{
		SignalKind:        signalstore.KindPainPost,
		PersonName:        "Buyer Person",
		PersonTitle:       "VP Sales at Acme SaaS",
		CompanyName:       "Acme SaaS",
		PersonLinkedInURL: "https://www.linkedin.com/in/buyer-person-" + itoa(int(i)),
		SourceURL:         "https://www.linkedin.com/feed/update/urn:li:activity:" + itoa(int(i)),
		TextSnippet:       "We need better sales automation for our team",
	}}, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [16]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func TestRunBatchHitsLeadTarget(t *testing.T) {
	ctx := context.Background()
	mem := signalstore.NewMemory()
	// Many pending jobs so batch can keep claiming.
	for i := 0; i < 80; i++ {
		_, _ = mem.InsertJob(ctx, signalstore.WatcherJob{
			CampaignID: "batch-c", JobKind: signalstore.JobPainKeywords,
			TargetKeyword: "kw", Status: signalstore.StatusPending,
			ICPTitles: []string{"VP Sales"},
		})
	}
	pool := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads: 500, MinGap: time.Nanosecond, MaxGap: time.Nanosecond,
		BurstWindow: time.Hour, BurstCap: 500,
	}))
	pool.Add("u", "cookie")

	w := watcher.New(mem, pool, &leadFarmStub{}, nil)
	w.RequireAccount = true
	w.StaleAfter = 0
	w.JobsPerTick = 5
	w.IdleSleep = time.Millisecond

	res, err := w.RunBatch(ctx, 10, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !res.HitTarget {
		t.Fatalf("expected hit target, got %+v", res)
	}
	if res.LeadsWritten < 10 {
		t.Fatalf("leads=%d want >=10", res.LeadsWritten)
	}
}

func TestDuplicatePromoteDoesNotCountTwice(t *testing.T) {
	ctx := context.Background()
	mem := signalstore.NewMemory()
	_, _ = mem.InsertJob(ctx, signalstore.WatcherJob{
		CampaignID: "dup-c", JobKind: signalstore.JobPainKeywords,
		TargetKeyword: "kw", Status: signalstore.StatusPending,
		ICPTitles: []string{"VP Sales"},
	})
	// Same LinkedIn URL every poll → only 1 unique lead.
	stub := watcher.StubPoller{Findings: []watcher.Finding{{
		PersonName: "Same Person", PersonTitle: "VP Sales at Acme SaaS", CompanyName: "Acme SaaS",
		PersonLinkedInURL: "https://www.linkedin.com/in/same-person-once",
		SourceURL:         "https://www.linkedin.com/feed/update/urn:li:activity:99",
		TextSnippet:       "need sales automation",
		SignalKind:        signalstore.KindPainPost,
	}}}
	pool := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads: 50, MinGap: time.Nanosecond, MaxGap: time.Nanosecond,
		BurstWindow: time.Hour, BurstCap: 50,
	}))
	pool.Add("u", "cookie")
	w := watcher.New(mem, pool, stub, nil)
	w.RequireAccount = true
	w.StaleAfter = 0
	w.JobsPerTick = 1
	w.IdleSleep = time.Millisecond

	// Run several ticks manually
	var total int
	for i := 0; i < 5; i++ {
		_, written, err := w.RunOnce(ctx)
		if err != nil {
			t.Fatal(err)
		}
		total += written
	}
	if total != 1 {
		t.Fatalf("unique leads must be 1, got written sum=%d", total)
	}
}

func TestRunBatchStopsOnDeadline(t *testing.T) {
	ctx := context.Background()
	mem := signalstore.NewMemory()
	_, _ = mem.InsertJob(ctx, signalstore.WatcherJob{
		CampaignID: "batch-d", JobKind: signalstore.JobPainKeywords,
		TargetKeyword: "kw", Status: signalstore.StatusPending,
		ICPTitles: []string{"VP Sales"},
	})
	// Account always cooling → no leads, batch should exit on deadline.
	pool := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads: 10, MinGap: time.Hour, MaxGap: time.Hour,
		BurstWindow: time.Hour, BurstCap: 1,
	}))
	pool.Add("u", "cookie")
	pool.Accounts()[0].RecordSuccess(time.Now())

	w := watcher.New(mem, pool, &leadFarmStub{}, nil)
	w.RequireAccount = true
	w.IdleSleep = 10 * time.Millisecond

	res, err := w.RunBatch(ctx, 50, 200*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	if !res.HitDeadline {
		t.Fatalf("expected deadline, got %+v", res)
	}
	if res.HitTarget {
		t.Fatal("should not hit 50-lead target with cooling account")
	}
}
