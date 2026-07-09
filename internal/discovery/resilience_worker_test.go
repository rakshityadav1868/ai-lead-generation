package discovery

import (
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
)

func TestEngine_VerifyAccountingInvariant(t *testing.T) {
	cfg := DefaultConfig(nil)
	cfg.CollectWorkers = 3
	cfg.MaxRetries = 2

	e := &Engine{
		cfg:                 cfg,
		processedCompanyIDs: make(map[string]bool),
		failedCompanyIDs:    make(map[string]bool),
		skippedCompanyIDs:   make(map[string]bool),
		retryQueue:          make(map[string]RetryItem),
		globalSeen:          make(map[string]bool),
		discoveryState:      StateRunning,
	}

	urls := []types.DiscoveredURL{
		{URL: "https://www.linkedin.com/company/comp1", SourceQuery: "query1"},
		{URL: "https://www.linkedin.com/company/comp2", SourceQuery: "query1"},
		{URL: "https://www.linkedin.com/company/comp3", SourceQuery: "query1"},
		{URL: "https://www.linkedin.com/company/comp4", SourceQuery: "query1"},
		{URL: "https://www.linkedin.com/company/comp5", SourceQuery: "query1"},
	}

	// Populate target company URLs
	for _, u := range urls {
		norm := normalizer.NormalizeURL(u.URL)
		e.targetCompanyURLs = append(e.targetCompanyURLs, types.DiscoveredURL{
			URL:         norm,
			SourceQuery: u.SourceQuery,
		})
	}

	// 1. Initial invariant: processed(0) + failed(0) + skipped(0) + retry_queue(0) + remaining(5) = 5
	if err := e.VerifyAccountingInvariant(); err != nil {
		t.Fatalf("Initial invariant failed: %v", err)
	}

	// 2. Add processed, failed, skipped
	p1 := normalizer.NormalizeURL(urls[0].URL)
	f1 := normalizer.NormalizeURL(urls[1].URL)
	s1 := normalizer.NormalizeURL(urls[2].URL)

	e.processedCompanyIDs[p1] = true
	e.failedCompanyIDs[f1] = true
	e.skippedCompanyIDs[s1] = true

	// invariant: processed(1) + failed(1) + skipped(1) + retry_queue(0) + remaining(2) = 5
	if err := e.VerifyAccountingInvariant(); err != nil {
		t.Fatalf("Mid-state invariant failed: %v", err)
	}

	// 3. Add to retry queue
	r1 := normalizer.NormalizeURL(urls[3].URL)
	e.retryQueue[r1] = RetryItem{
		URL:       urls[3].URL,
		Query:     urls[3].SourceQuery,
		Attempts:  1,
		NextRetry: time.Now().Add(10 * time.Second),
	}

	// invariant: processed(1) + failed(1) + skipped(1) + retry_queue(1) + remaining(1) = 5
	if err := e.VerifyAccountingInvariant(); err != nil {
		t.Fatalf("Retry-state invariant failed: %v", err)
	}
}
