package gather

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

func TestTierFor(t *testing.T) {
	cases := []struct {
		companyDomain string
		url           string
		want          research.Tier
	}{
		{"acme.io", "https://acme.io/pricing", research.Tier1},
		{"acme.io", "https://docs.acme.io/api", research.Tier1},
		{"acme.io", "https://www.linkedin.com/company/acme", research.Tier1},
		{"acme.io", "https://github.com/acme/acme", research.Tier2},
		{"acme.io", "https://blog.someone.com/post", research.Tier2},
		{"acme.io", "https://medium.com/@founder/post", research.Tier2},
		{"acme.io", "https://www.prnewswire.com/release", research.Tier2},
		{"acme.io", "https://www.crunchbase.com/organization/acme", research.Tier3},
		{"acme.io", "https://techcrunch.com/2026/01/01/acme", research.Tier3},
		{"acme.io", "https://reddit.com/r/saas", research.Tier3},
		{"", "https://acme.io", research.Tier3}, // unknown company domain → cannot be Tier 1
	}
	for _, tc := range cases {
		if got := TierFor(tc.companyDomain, tc.url); got != tc.want {
			t.Errorf("TierFor(%q, %q) = %d, want %d", tc.companyDomain, tc.url, got, tc.want)
		}
	}
}

func TestBudget(t *testing.T) {
	b := NewBudget(2)
	if !b.Allow() || !b.Allow() {
		t.Fatal("first two allocations should pass")
	}
	if b.Allow() {
		t.Fatal("third allocation should be denied")
	}
	if b.Used() != 2 {
		t.Fatalf("used = %d, want 2", b.Used())
	}
}
