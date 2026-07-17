package gather

import (
	"context"
	"math/rand"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/market/search"
)

// Searcher runs one web search query. Seam interface for tests; the
// production implementation wraps market/search.Client.
type Searcher interface {
	Search(query string) ([]search.Result, error)
}

// RateLimitedSearcher serializes searches with jittered delays. The keyless
// DuckDuckGo endpoint is fragile - all research workers share one instance.
type RateLimitedSearcher struct {
	inner    Searcher
	minDelay time.Duration
	maxDelay time.Duration

	mu       sync.Mutex
	lastCall time.Time
}

// NewRateLimitedSearcher wraps a Searcher with global jittered rate limiting.
func NewRateLimitedSearcher(inner Searcher, minDelay, maxDelay time.Duration) *RateLimitedSearcher {
	if maxDelay < minDelay {
		maxDelay = minDelay
	}
	return &RateLimitedSearcher{inner: inner, minDelay: minDelay, maxDelay: maxDelay}
}

// Search waits for the politeness window, then delegates.
func (r *RateLimitedSearcher) Search(query string) ([]search.Result, error) {
	r.mu.Lock()
	delay := r.minDelay
	if span := r.maxDelay - r.minDelay; span > 0 {
		delay += time.Duration(rand.Int63n(int64(span)))
	}
	if wait := delay - time.Since(r.lastCall); wait > 0 {
		time.Sleep(wait)
	}
	r.lastCall = time.Now()
	r.mu.Unlock()

	return r.inner.Search(query)
}

// SearchWithContext honors ctx cancellation before issuing the query.
func (r *RateLimitedSearcher) SearchWithContext(ctx context.Context, query string) ([]search.Result, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return r.Search(query)
}
