package clay_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestExport_RequiresCompleteICP(t *testing.T) {
	cfg := campaign.DefaultConfig()
	cfg.DecisionMakerRoles = nil
	_, err := clay.Export(&cfg)
	if err == nil {
		t.Fatal("expected export to fail without titles")
	}

	cfg = campaign.DefaultConfig()
	cfg.IdealCustomer.Countries = []string{"Global"}
	_, err = clay.Export(&cfg)
	if err == nil {
		t.Fatal("expected export to reject Global-only regions")
	}
}

func TestExport_PriorityAndWindow(t *testing.T) {
	cfg := campaign.DefaultConfig()
	cfg.CampaignID = "camp-export-1"
	cfg.JobChangeMaxDays = 150
	cfg.CompetitorURLs = []string{"https://www.linkedin.com/company/example"}

	exp, err := clay.Export(&cfg)
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if exp.JobChangeMaxDays != 150 {
		t.Fatalf("job_change_max_days: got %d want 150", exp.JobChangeMaxDays)
	}
	if len(exp.Titles) == 0 || len(exp.Industries) == 0 || len(exp.Regions) == 0 {
		t.Fatalf("missing ICP fields: %+v", exp)
	}
	if exp.EmployeeMin != 0 || exp.EmployeeMax != 0 {
		t.Fatalf("employee_min/max must be zeroed (labels only): min=%d max=%d", exp.EmployeeMin, exp.EmployeeMax)
	}
	if len(exp.CompanySizes) == 0 {
		t.Fatalf("expected company size labels, got %+v", exp)
	}
	wantOrder := []string{
		signalstore.KindJobChange,
		signalstore.KindHiring,
		signalstore.KindICPMatch,
	}
	if len(exp.PriorityOrder) != 3 {
		t.Fatalf("priority_order len: %v", exp.PriorityOrder)
	}
	for i, k := range wantOrder {
		if exp.PriorityOrder[i] != k {
			t.Fatalf("priority_order[%d]=%q want %q", i, exp.PriorityOrder[i], k)
		}
	}
	// First query must be job_change with window.
	if exp.Queries[0].SignalKind != signalstore.KindJobChange || exp.Queries[0].Priority != 0 {
		t.Fatalf("first query: %+v", exp.Queries[0])
	}
	if exp.Queries[0].WindowDays != 150 {
		t.Fatalf("window days: %d", exp.Queries[0].WindowDays)
	}
	// Three product queries: job_change, hiring, icp_match.
	if len(exp.Queries) != 3 {
		t.Fatalf("queries len: %d want 3 - %+v", len(exp.Queries), exp.Queries)
	}
	if exp.Queries[1].SignalKind != signalstore.KindHiring {
		t.Fatalf("second query should be hiring: %+v", exp.Queries[1])
	}
	if exp.Queries[2].SignalKind != signalstore.KindICPMatch {
		t.Fatalf("third query should be icp_match: %+v", exp.Queries[2])
	}
	seen := map[string]int{}
	for _, q := range exp.Queries {
		if prev, ok := seen[q.SignalKind]; ok && q.Priority != prev {
			t.Fatalf("inconsistent priority for %s", q.SignalKind)
		}
		seen[q.SignalKind] = q.Priority
		if q.SignalKind == signalstore.KindCompetitorEngagement {
			t.Fatalf("competitor must not be in product export queries")
		}
	}
	if seen[signalstore.KindJobChange] != 0 || seen[signalstore.KindHiring] != 1 || seen[signalstore.KindICPMatch] != 2 {
		t.Fatalf("priorities: %+v", seen)
	}
}

func TestExport_SampleJSON(t *testing.T) {
	cfg := campaign.DefaultConfig()
	cfg.CampaignID = "sample-campaign"
	cfg.CompetitorURLs = []string{"https://www.linkedin.com/company/peer"}
	exp, err := clay.Export(&cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(exp, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	// Optional write when SCRATCH is set by goal harness.
	if dir := os.Getenv("GOAL_SCRATCH"); dir != "" {
		_ = os.WriteFile(filepath.Join(dir, "clay-export-sample.json"), b, 0644)
	}
	if !json.Valid(b) {
		t.Fatal("export JSON invalid")
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"titles", "industries", "regions", "job_change_max_days", "priority_order", "queries"} {
		if _, ok := m[key]; !ok {
			t.Fatalf("missing key %s", key)
		}
	}
}
