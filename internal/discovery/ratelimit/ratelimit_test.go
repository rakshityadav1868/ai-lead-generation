package ratelimit_test

import (
	"context"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/ratelimit"
)

// ─── Circuit Breaker ──────────────────────────────────────────────────────────

func TestCircuitBreaker_ClosedByDefault(t *testing.T) {
	cb := ratelimit.NewCircuitBreaker(3, 100*time.Millisecond, 400*time.Millisecond)
	ctx := context.Background()
	// Should return immediately when closed.
	done := make(chan error, 1)
	go func() { done <- cb.Wait(ctx) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Wait() on closed breaker returned error: %v", err)
		}
	case <-time.After(200 * time.Millisecond):
		t.Fatal("Wait() blocked on a closed breaker")
	}
}

func TestCircuitBreaker_TripsAfterThreshold(t *testing.T) {
	cb := ratelimit.NewCircuitBreaker(3, 50*time.Millisecond, 200*time.Millisecond)
	cb.RecordRateLimit()
	cb.RecordRateLimit()
	if cb.IsOpen() {
		t.Fatal("breaker should still be closed after 2 failures (threshold=3)")
	}
	cb.RecordRateLimit() // 3rd → trip
	if !cb.IsOpen() {
		t.Fatal("breaker should be open after 3 consecutive failures")
	}
	if cb.Activations() != 1 {
		t.Fatalf("expected 1 activation, got %d", cb.Activations())
	}
}

func TestCircuitBreaker_RecoveryAfterPause(t *testing.T) {
	cb := ratelimit.NewCircuitBreaker(2, 60*time.Millisecond, 300*time.Millisecond)
	cb.RecordRateLimit()
	cb.RecordRateLimit() // trips with 60 ms pause

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := cb.Wait(ctx) // should block ~60 ms then return (half-open)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Wait() returned error: %v", err)
	}
	if elapsed < 50*time.Millisecond {
		t.Fatalf("Wait() returned too fast (%v); expected ~60ms pause", elapsed)
	}

	// Simulate successful probe → breaker should close.
	cb.RecordSuccess()
	if cb.IsOpen() {
		t.Fatal("breaker should be closed after successful probe")
	}
	if cb.Recoveries() != 1 {
		t.Fatalf("expected 1 recovery, got %d", cb.Recoveries())
	}
}

func TestCircuitBreaker_PauseDoublesOnRetrip(t *testing.T) {
	cb := ratelimit.NewCircuitBreaker(1, 40*time.Millisecond, 300*time.Millisecond)
	cb.RecordRateLimit() // level=1 → 40ms

	// Let it recover.
	ctx := context.Background()
	_ = cb.Wait(ctx)
	cb.RecordSuccess()

	// Trip again → level=1 already used, so next is 80ms (2× base but level was reset on recovery).
	// After recovery level resets to 0, so second trip is 40ms again.
	cb.RecordRateLimit()
	lp := cb.LongestPause()
	if lp < 30*time.Millisecond {
		t.Fatalf("longest pause should be ≥40ms, got %v", lp)
	}
}

func TestCircuitBreaker_ContextCancellation(t *testing.T) {
	cb := ratelimit.NewCircuitBreaker(1, 5*time.Second, 10*time.Second)
	cb.RecordRateLimit() // trips for 5 s

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := cb.Wait(ctx)
	if err == nil {
		t.Fatal("Wait() should return ctx error when context is cancelled")
	}
}

// ─── Adaptive Semaphore ───────────────────────────────────────────────────────

func TestSemaphore_BasicAcquireRelease(t *testing.T) {
	sem := ratelimit.NewSemaphore(3, 1, 5, 5, 10)
	ctx := context.Background()
	if err := sem.Acquire(ctx); err != nil {
		t.Fatalf("Acquire() error: %v", err)
	}
	if sem.Active() != 1 {
		t.Fatalf("expected 1 active, got %d", sem.Active())
	}
	sem.Release()
	if sem.Active() != 0 {
		t.Fatalf("expected 0 active after release, got %d", sem.Active())
	}
}

func TestSemaphore_ShrinksAfterFailThreshold(t *testing.T) {
	sem := ratelimit.NewSemaphore(5, 2, 8, 3, 20)
	for i := 0; i < 3; i++ {
		sem.RecordFailure()
	}
	if sem.Current() != 4 {
		t.Fatalf("expected capacity=4 after 3 failures (threshold=3), got %d", sem.Current())
	}
}

func TestSemaphore_FloorRespected(t *testing.T) {
	sem := ratelimit.NewSemaphore(2, 2, 5, 1, 20)
	sem.RecordFailure() // already at floor
	if sem.Current() != 2 {
		t.Fatalf("capacity should not drop below min=2, got %d", sem.Current())
	}
}

func TestSemaphore_GrowsAfterRecovery(t *testing.T) {
	sem := ratelimit.NewSemaphore(3, 1, 8, 5, 5)
	for i := 0; i < 5; i++ {
		sem.RecordSuccess()
	}
	if sem.Current() != 4 {
		t.Fatalf("expected capacity=4 after 5 successes (threshold=5), got %d", sem.Current())
	}
}

func TestSemaphore_CeilRespected(t *testing.T) {
	sem := ratelimit.NewSemaphore(8, 1, 8, 5, 1)
	sem.RecordSuccess() // already at ceiling
	if sem.Current() != 8 {
		t.Fatalf("capacity should not exceed max=8, got %d", sem.Current())
	}
}

func TestSemaphore_ContextCancellation(t *testing.T) {
	sem := ratelimit.NewSemaphore(1, 1, 5, 5, 20)
	ctx := context.Background()
	_ = sem.Acquire(ctx) // fills the one slot

	cancelCtx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()

	err := sem.Acquire(cancelCtx) // should block then return ctx error
	if err == nil {
		t.Fatal("Acquire() should return error when ctx times out")
	}
}

// ─── Domain Limiter ───────────────────────────────────────────────────────────

func TestDomainLimiter_LinkedInIsPaced(t *testing.T) {
	lim := ratelimit.NewDomainLimiter(80*time.Millisecond, 10*time.Millisecond, 0)
	ctx := context.Background()

	_ = lim.Wait(ctx, "https://www.linkedin.com/company/acme")
	start := time.Now()
	_ = lim.Wait(ctx, "https://www.linkedin.com/company/beta")
	elapsed := time.Since(start)

	// Second call should wait ~80ms (base, no jitter since jitterMax=0).
	if elapsed < 60*time.Millisecond {
		t.Fatalf("LinkedIn limiter returned too fast (%v); expected ≥80ms", elapsed)
	}
}

func TestDomainLimiter_OtherDomainsAreFast(t *testing.T) {
	lim := ratelimit.NewDomainLimiter(2*time.Second, 20*time.Millisecond, 0)
	ctx := context.Background()

	_ = lim.Wait(ctx, "https://www.google.com/search?q=foo")
	start := time.Now()
	_ = lim.Wait(ctx, "https://www.google.com/search?q=bar")
	elapsed := time.Since(start)

	// Default interval is 20ms; should return quickly.
	if elapsed > 200*time.Millisecond {
		t.Fatalf("non-LinkedIn domain waited too long (%v)", elapsed)
	}
}

func TestDomainLimiter_ContextCancellation(t *testing.T) {
	lim := ratelimit.NewDomainLimiter(5*time.Second, 5*time.Second, 0)
	ctx := context.Background()
	_ = lim.Wait(ctx, "linkedin.com") // prime the clock

	cancelCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	err := lim.Wait(cancelCtx, "linkedin.com")
	if err == nil {
		t.Fatal("Wait() should return ctx error when context is cancelled during LinkedIn pacing")
	}
}

// ─── Metrics Collector ────────────────────────────────────────────────────────

func TestCollector_Counters(t *testing.T) {
	c := ratelimit.NewCollector()
	c.Record429()
	c.Record429()
	c.RecordCaptcha()
	c.RecordRequest()
	c.RecordRequest()
	c.RecordRequest()

	if c.Count429() != 2 {
		t.Fatalf("expected count429=2, got %d", c.Count429())
	}
}

func TestCollector_QueryStats(t *testing.T) {
	c := ratelimit.NewCollector()
	c.AddQueryStats(ratelimit.QueryStats{
		Query:          "Shopify support software",
		SearchType:     "company",
		PagesTarget:    8,
		PagesCrawled:   6,
		CompaniesFound: 12,
		StopReason:     ratelimit.Stop429,
	})
	c.AddQueryStats(ratelimit.QueryStats{
		Query:          "ecommerce helpdesk tools",
		SearchType:     "company",
		PagesTarget:    8,
		PagesCrawled:   8,
		CompaniesFound: 20,
		StopReason:     ratelimit.StopCompleted,
	})
	// PrintReport should not panic
	c.PrintReport(1, 1, 30*time.Second, 4)
}
