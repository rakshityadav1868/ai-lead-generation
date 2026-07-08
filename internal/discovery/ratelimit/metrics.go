package ratelimit

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// StopReason describes why a query stopped crawling pages.
type StopReason string

const (
	StopCompleted  StopReason = "Completed"
	Stop429        StopReason = "429"
	StopCaptcha    StopReason = "Captcha"
	StopLogin      StopReason = "Login"
	StopTimeout    StopReason = "Timeout"
	StopNoNextPage StopReason = "NoNextPage"
	StopEmpty      StopReason = "EmptyResults"
	StopCancelled  StopReason = "Cancelled"
)

// QueryStats records the full outcome of a single search query execution.
type QueryStats struct {
	Query          string
	SearchType     string
	PagesTarget    int
	PagesCrawled   int
	CompaniesFound int
	StopReason     StopReason
	Duration       time.Duration
}

// Collector accumulates rate-limit events and per-query results across all
// workers. All methods are thread-safe.
type Collector struct {
	mu            sync.Mutex
	queryStats    []QueryStats
	count429      int64
	countCaptcha  int64
	countLogin    int64
	countTimeout  int64
	totalRequests int64
}

// NewCollector creates a zeroed metrics collector.
func NewCollector() *Collector { return &Collector{} }

// Record429 increments the HTTP 429 counter.
func (c *Collector) Record429() { atomic.AddInt64(&c.count429, 1) }

// RecordCaptcha increments the CAPTCHA-hit counter.
func (c *Collector) RecordCaptcha() { atomic.AddInt64(&c.countCaptcha, 1) }

// RecordLogin increments the login-wall counter.
func (c *Collector) RecordLogin() { atomic.AddInt64(&c.countLogin, 1) }

// RecordTimeout increments the timeout counter.
func (c *Collector) RecordTimeout() { atomic.AddInt64(&c.countTimeout, 1) }

// RecordRequest increments the total-requests counter.
func (c *Collector) RecordRequest() { atomic.AddInt64(&c.totalRequests, 1) }

// Count429 returns the current 429 count.
func (c *Collector) Count429() int64 { return atomic.LoadInt64(&c.count429) }

// AddQueryStats appends query-level results (thread-safe).
func (c *Collector) AddQueryStats(qs QueryStats) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.queryStats = append(c.queryStats, qs)
}

// PrintReport writes the rate-limit summary and per-query table to stdout.
// cbActivations/Recoveries and longestPause come from the CircuitBreaker;
// currentConcurrency comes from the Semaphore.
func (c *Collector) PrintReport(cbActivations, cbRecoveries int, longestPause time.Duration, currentConcurrency int) {
	total := atomic.LoadInt64(&c.totalRequests)
	r429 := atomic.LoadInt64(&c.count429)
	rCap := atomic.LoadInt64(&c.countCaptcha)
	rLog := atomic.LoadInt64(&c.countLogin)
	rTim := atomic.LoadInt64(&c.countTimeout)

	fmt.Printf("\n══════════════════════════════════════════════════\n")
	fmt.Printf("  RATE LIMIT METRICS\n")
	fmt.Printf("══════════════════════════════════════════════════\n")
	fmt.Printf("  Total Requests:             %d\n", total)
	fmt.Printf("  HTTP 429 Count:             %d\n", r429)
	fmt.Printf("  Captcha Count:              %d\n", rCap)
	fmt.Printf("  Login-Wall Count:           %d\n", rLog)
	fmt.Printf("  Timeout Count:              %d\n", rTim)
	fmt.Printf("  Circuit Breaker Trips:      %d\n", cbActivations)
	fmt.Printf("  Circuit Breaker Recoveries: %d\n", cbRecoveries)
	fmt.Printf("  Longest CB Pause:           %v\n", longestPause)
	fmt.Printf("  Current Concurrency:        %d\n", currentConcurrency)
	fmt.Printf("══════════════════════════════════════════════════\n")

	c.mu.Lock()
	stats := make([]QueryStats, len(c.queryStats))
	copy(stats, c.queryStats)
	c.mu.Unlock()

	if len(stats) == 0 {
		fmt.Printf("\n  (no per-query statistics recorded)\n\n")
		return
	}

	// Sort by stop reason (alphabetical), then by query string.
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].StopReason != stats[j].StopReason {
			return stats[i].StopReason < stats[j].StopReason
		}
		return stats[i].Query < stats[j].Query
	})

	fmt.Printf("\n  PER-QUERY STATISTICS  (%d queries)\n", len(stats))
	fmt.Printf("  %-42s %-10s %6s %7s %7s  %-12s  %s\n",
		"Query", "Type", "Target", "Crawled", "Found", "StopReason", "Duration")
	fmt.Printf("  %s\n", "─────────────────────────────────────────────────────────────────────────────────────────────────────────")
	for _, s := range stats {
		q := s.Query
		if len(q) > 40 {
			q = q[:37] + "..."
		}
		fmt.Printf("  %-42s %-10s %6d %7d %7d  %-12s  %v\n",
			q, s.SearchType, s.PagesTarget, s.PagesCrawled, s.CompaniesFound, s.StopReason, s.Duration.Round(time.Millisecond))
	}
	fmt.Printf("══════════════════════════════════════════════════\n\n")
}
