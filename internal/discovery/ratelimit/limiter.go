// Package ratelimit provides domain-aware rate limiting, a circuit breaker,
// adaptive concurrency, and metrics collection for the Discovery Engine's
// LinkedIn crawler. Only linkedin.com requests are throttled; other domains
// (Google, DuckDuckGo, Yahoo) run at full speed.
package ratelimit

import (
	"context"
	"math/rand"
	"net/url"
	"strings"
	"sync"
	"time"
)

// DomainLimiter enforces per-domain minimum request intervals.
// linkedin.com is paced conservatively (2-3 s); everything else gets a short
// default cooldown (200 ms). Concurrent calls for the same domain are
// serialised: each call reserves the next time-slot before releasing the lock,
// so goroutines naturally queue rather than burst.
type DomainLimiter struct {
	mu              sync.Mutex
	lastRequest     map[string]time.Time
	intervals       map[string]time.Duration // domain suffix → base interval
	defaultInterval time.Duration
	jitterMax       time.Duration
}

// NewDomainLimiter creates a limiter with separate intervals for linkedin.com
// and everything else. jitterMax is the maximum random duration added on top
// of the base interval to de-synchronise workers.
func NewDomainLimiter(linkedInInterval, defaultInterval, jitterMax time.Duration) *DomainLimiter {
	return &DomainLimiter{
		lastRequest: make(map[string]time.Time),
		intervals: map[string]time.Duration{
			"linkedin.com": linkedInInterval,
		},
		defaultInterval: defaultInterval,
		jitterMax:       jitterMax,
	}
}

// Wait blocks until the per-domain cooldown + jitter have elapsed.
// rawURL may be a full URL or just a domain name.
func (l *DomainLimiter) Wait(ctx context.Context, rawURL string) error {
	domain := l.extractDomain(rawURL)

	l.mu.Lock()
	interval := l.defaultInterval
	for suffix, d := range l.intervals {
		if strings.HasSuffix(domain, suffix) {
			interval = d
			break
		}
	}

	last, seen := l.lastRequest[domain]
	if !seen {
		l.lastRequest[domain] = time.Now()
		l.mu.Unlock()
		return nil
	}

	jitter := time.Duration(rand.Int63n(int64(l.jitterMax) + 1))
	needed := interval + jitter
	elapsed := time.Since(last)
	wait := needed - elapsed

	if wait <= 0 {
		l.lastRequest[domain] = time.Now()
		l.mu.Unlock()
		return nil
	}

	// Reserve the next slot before unlocking so concurrent callers get later slots.
	l.lastRequest[domain] = time.Now().Add(wait)
	l.mu.Unlock()

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(wait):
		return nil
	}
}

func (l *DomainLimiter) extractDomain(rawURL string) string {
	if rawURL == "" {
		return "unknown"
	}
	if !strings.Contains(rawURL, "://") {
		rawURL = "https://" + rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return rawURL
	}
	host := u.Host
	if idx := strings.LastIndex(host, ":"); idx != -1 {
		host = host[:idx]
	}
	return host
}
