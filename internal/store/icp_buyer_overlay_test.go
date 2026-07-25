package store

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
)

// The people-search fields have no campaign columns, so the ICP blob is the
// only place they can come from.
func TestApplyICPJSONOverlayReadsBuyerDiscoveryFields(t *testing.T) {
	raw := []byte(`{
		"job_titles": ["CMO"],
		"target_buyers": ["CMO who owns pipeline"],
		"buyer_titles": ["Head of Growth", "VP Marketing", "Founder"],
		"pain_points": ["our pipeline dried up"],
		"search_keywords": ["demand gen", "growth marketing"]
	}`)

	var cfg campaign.CampaignConfig
	applyICPJSONOverlay(&cfg, raw)

	if got := len(cfg.IdealCustomer.BuyerTitles); got != 3 {
		t.Errorf("buyer_titles = %d, want 3: %v", got, cfg.IdealCustomer.BuyerTitles)
	}
	if got := len(cfg.IdealCustomer.SearchKeywords); got != 2 {
		t.Errorf("search_keywords = %d, want 2: %v", got, cfg.IdealCustomer.SearchKeywords)
	}
	if got := len(cfg.IdealCustomer.PainPoints); got != 1 {
		t.Errorf("pain_points = %d, want 1: %v", got, cfg.IdealCustomer.PainPoints)
	}
	if got := len(cfg.IdealCustomer.TargetBuyers); got != 1 {
		t.Errorf("target_buyers = %d, want 1: %v", got, cfg.IdealCustomer.TargetBuyers)
	}
}

// Campaigns generated before these fields existed must still produce a
// searchable title list, or discovery plans from nothing and finds nobody.
func TestApplyICPJSONOverlayFallsBackToDecisionMakerRoles(t *testing.T) {
	raw := []byte(`{"job_titles": ["Head of Sales", "CTO"]}`)

	var cfg campaign.CampaignConfig
	applyICPJSONOverlay(&cfg, raw)

	if len(cfg.IdealCustomer.BuyerTitles) == 0 {
		t.Fatal("buyer_titles empty for a legacy ICP; discovery would search nothing")
	}
	if len(cfg.IdealCustomer.BuyerTitles) != len(cfg.DecisionMakerRoles) {
		t.Errorf("buyer_titles = %v, want the decision-maker roles %v",
			cfg.IdealCustomer.BuyerTitles, cfg.DecisionMakerRoles)
	}
}

// The double-encoded jsonb bug that hid need_triggers must not hide these too.
func TestApplyICPJSONOverlayHandlesDoubleEncodedBlob(t *testing.T) {
	raw := []byte(`"{\"buyer_titles\":[\"Head of Growth\",\"VP Marketing\"]}"`)

	var cfg campaign.CampaignConfig
	applyICPJSONOverlay(&cfg, raw)

	if got := len(cfg.IdealCustomer.BuyerTitles); got != 2 {
		t.Errorf("buyer_titles = %d, want 2 from double-encoded blob: %v",
			got, cfg.IdealCustomer.BuyerTitles)
	}
}
