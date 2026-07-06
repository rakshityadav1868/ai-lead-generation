package discovery

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
)

// TestDefaultConfigRecallFirst locks in the recall-first posture: Discovery
// must collect broadly (hundreds to thousands of candidates) before Research
// filters. A regression that shrinks these budgets silently kills recall.
func TestDefaultConfigRecallFirst(t *testing.T) {
	cfg := DefaultConfig(llm.NewMockProvider())

	if cfg.MaxCompanies < 300 {
		t.Errorf("MaxCompanies=%d too low for recall-first discovery (want >=300)", cfg.MaxCompanies)
	}
	// MaximumPages is the GLOBAL page budget — the primary recall lever. The
	// legacy value of 5 capped discovery at ~50 URLs.
	if cfg.MaximumPages < 200 {
		t.Errorf("MaximumPages (global page budget)=%d too low for recall-first discovery (want >=200)", cfg.MaximumPages)
	}
	if cfg.MaxTotalCompanyQueries < 40 || cfg.MaxTotalPostQueries < 40 {
		t.Errorf("query caps too low: company=%d post=%d (want >=40 each)",
			cfg.MaxTotalCompanyQueries, cfg.MaxTotalPostQueries)
	}
	if cfg.MaximumQueries < 100 {
		t.Errorf("MaximumQueries=%d too low (want >=100)", cfg.MaximumQueries)
	}
}

// TestPoolLimitsProjection verifies the config→pool projection and that it
// normalizes into a usable allocation.
func TestPoolLimitsProjection(t *testing.T) {
	cfg := DefaultConfig(llm.NewMockProvider())
	l := cfg.PoolLimits()

	if l.MinTabs <= 0 || l.MaxTabs < l.MinTabs {
		t.Errorf("pool limits invalid after projection: %+v", l)
	}
	if l.MaxConcurrentRequests < l.MaxTabs {
		// Not required by Normalize, but the defaults should give headroom.
		t.Errorf("expected concurrency ceiling >= max tabs, got %+v", l)
	}
}
