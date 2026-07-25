package main

import (
	"strings"
	"testing"
)

func contains(list []string, want string) bool {
	for _, s := range list {
		if strings.EqualFold(strings.TrimSpace(s), want) {
			return true
		}
	}
	return false
}

// A model that omits every people-search field must still yield a searchable
// plan, because an empty buyer_titles list means the people search finds nobody.
func TestHardenBuyerDiscoveryBackfillsFromCompanyGateFields(t *testing.T) {
	icp := &generatedICP{
		JobTitles:  []string{"Head of Sales", "CTO"},
		Keywords:   []string{"can't find enough leads", "outbound is not converting"},
		Industries: []string{"B2B SaaS"},
		BuyerPersonas: []map[string]any{
			{"title": "VP Sales", "why": "owns the pipeline number"},
		},
	}

	hardenBuyerDiscovery(icp)

	if len(icp.BuyerTitles) < minBuyerTitles {
		t.Errorf("buyer_titles = %d titles, want >= %d: %v",
			len(icp.BuyerTitles), minBuyerTitles, icp.BuyerTitles)
	}
	// The seed title and its seniority variants must both survive.
	if !contains(icp.BuyerTitles, "Head of Sales") {
		t.Errorf("buyer_titles lost the seed title: %v", icp.BuyerTitles)
	}
	if !contains(icp.BuyerTitles, "VP of Sales") {
		t.Errorf("buyer_titles missing seniority variant of the seed: %v", icp.BuyerTitles)
	}
	if !contains(icp.PainPoints, "can't find enough leads") {
		t.Errorf("pain_points not backfilled from keywords: %v", icp.PainPoints)
	}
	if len(icp.SearchKeywords) == 0 {
		t.Error("search_keywords not backfilled")
	}
	if !contains(icp.TargetBuyers, "VP Sales — owns the pipeline number") {
		t.Errorf("target_buyers not backfilled from personas: %v", icp.TargetBuyers)
	}
}

// Good model output must pass through untouched — hardening backfills, it does
// not overwrite.
func TestHardenBuyerDiscoveryKeepsModelOutput(t *testing.T) {
	titles := []string{
		"Head of Growth", "VP Marketing", "Director of Demand Gen",
		"Growth Manager", "Head of Revenue", "CMO", "Founder", "Head of GTM",
	}
	icp := &generatedICP{
		JobTitles:      []string{"CMO"},
		BuyerTitles:    append([]string{}, titles...),
		PainPoints:     []string{"our pipeline dried up"},
		SearchKeywords: []string{"demand gen"},
		TargetBuyers:   []string{"CMO who owns pipeline"},
	}

	hardenBuyerDiscovery(icp)

	if len(icp.BuyerTitles) != len(titles) {
		t.Errorf("buyer_titles mutated: got %v, want %v", icp.BuyerTitles, titles)
	}
	if len(icp.PainPoints) != 1 || icp.PainPoints[0] != "our pipeline dried up" {
		t.Errorf("pain_points mutated: %v", icp.PainPoints)
	}
	if len(icp.SearchKeywords) != 1 || icp.SearchKeywords[0] != "demand gen" {
		t.Errorf("search_keywords mutated: %v", icp.SearchKeywords)
	}
}

func TestBareFunctionStripsSeniority(t *testing.T) {
	cases := map[string]string{
		"Head of Sales":            "Sales",
		"VP of Engineering":        "Engineering",
		"Director of ML Platform":  "ML Platform",
		"Senior Growth Manager":    "Growth Manager",
		"Founder":                  "Founder",
		"Chief Technology Officer": "Technology Officer",
	}
	for in, want := range cases {
		if got := bareFunction(in); got != want {
			t.Errorf("bareFunction(%q) = %q, want %q", in, got, want)
		}
	}
}
