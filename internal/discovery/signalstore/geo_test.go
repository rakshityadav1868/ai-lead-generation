package signalstore_test

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestGeoIDsForLocations(t *testing.T) {
	ids := signalstore.GeoIDsForLocations([]string{
		"United States", "United Kingdom", "Canada", "Australia", "United States",
	})
	if len(ids) != 4 {
		t.Fatalf("want 4 unique geo ids, got %v", ids)
	}
	// US geo id
	foundUS := false
	for _, id := range ids {
		if id == "103644278" {
			foundUS = true
		}
	}
	if !foundUS {
		t.Fatalf("missing US geo id in %v", ids)
	}
}

func TestLocationICPFitRejectsIndiaLocal(t *testing.T) {
	allow := []string{"United States", "United Kingdom", "Canada", "Australia"}

	// Cookie-local Jaipur suggestion — the production bug.
	ok, why := signalstore.LocationICPFit("Jaipur", "VP Sales", "Some Co", allow)
	if ok {
		t.Fatalf("Jaipur must be rejected: %s", why)
	}
	if !strings.Contains(strings.ToLower(why), "india") && !strings.Contains(strings.ToLower(why), "jaipur") {
		t.Fatalf("reason=%q", why)
	}

	// Title stuffed with Indian city.
	ok, _ = signalstore.LocationICPFit("", "Director of Sales @ Courtyard By Marriott, Agra", "Marriott", allow)
	if ok {
		t.Fatal("Agra in title must be rejected")
	}

	// US location should pass.
	ok, why = signalstore.LocationICPFit("San Francisco Bay Area", "VP Sales", "Acme SaaS", allow)
	if !ok {
		t.Fatalf("SF must pass: %s", why)
	}

	// Indianapolis must NOT match "india" substring.
	ok, why = signalstore.LocationICPFit("Indianapolis, Indiana, United States", "CRO", "Acme", allow)
	if !ok {
		t.Fatalf("Indianapolis is US, must pass: %s", why)
	}
}

func TestEvaluateBuyerRejectsIndiaJobChangeSuggestion(t *testing.T) {
	icp := signalstore.ICPCriteria{
		Titles:     []string{"VP Sales", "CRO", "Sales Director"},
		Industries: signalstore.DefaultB2BICPIndustries(),
		Locations:  []string{"United States", "United Kingdom", "Canada", "Australia"},
	}
	// Even with real join language, Jaipur location fails geo for US/UK/CA/AU ICP.
	ev := signalstore.EvaluateBuyerWithSource(
		signalstore.KindJobChange,
		"Dhanraj Gochar",
		"Associate Vice President",
		"Local Co SaaS",
		"https://www.linkedin.com/in/dhanraj-gochar-8b220492",
		"",
		"Excited to join Local Co as Associate Vice President",
		"https://www.linkedin.com/in/dhanraj-gochar-8b220492",
		"",
		"Jaipur",
		icp,
	)
	if ev.Match || ev.Promote {
		t.Fatalf("India local suggestion must not promote: %+v", ev)
	}
}
