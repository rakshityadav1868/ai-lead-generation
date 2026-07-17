package clay_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestExportOptimized_JobChangeOnlyAndCaps(t *testing.T) {
	cfg := campaign.DefaultConfig()
	cfg.CampaignID = "opt-1"
	cfg.DecisionMakerRoles = []string{"CTO", "VP Eng", "EM", "Founder", "CEO", "CPO"}
	cfg.IdealCustomer.Industries = []string{"SaaS", "DevTools", "AI", "MLOps", "Cloud"}
	cfg.IdealCustomer.Countries = []string{"United States", "United Kingdom", "Canada", "Germany"}
	cfg.CompetitorURLs = []string{"https://linkedin.com/company/a", "https://linkedin.com/company/b"}

	exp, err := clay.ExportOptimized(&cfg, clay.ExportOptions{
		MaxLeads:       12,
		MaxTitles:      4,
		MaxIndustries:  3,
		MaxRegions:     2,
		MaxCompetitors: 1,
		JobChangeOnly:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !exp.Optimized {
		t.Fatal("expected Optimized flag")
	}
	if exp.MaxLeads != 12 {
		t.Fatalf("max leads %d", exp.MaxLeads)
	}
	if len(exp.Titles) > 4 {
		t.Fatalf("titles not capped: %v", exp.Titles)
	}
	if len(exp.Industries) > 3 {
		t.Fatalf("industries not capped: %v", exp.Industries)
	}
	if len(exp.Regions) > 2 {
		t.Fatalf("regions not capped: %v", exp.Regions)
	}
	for _, q := range exp.Queries {
		if q.SignalKind != signalstore.KindJobChange {
			t.Fatalf("job_change only expected, got %s", q.SignalKind)
		}
	}
	if exp.JobChangeMaxDays != 150 {
		t.Fatalf("window %d", exp.JobChangeMaxDays)
	}
}

func TestCapLeads(t *testing.T) {
	var leads []clay.PersonLead
	for i := 0; i < 20; i++ {
		leads = append(leads, clay.PersonLead{
			Name: "P", SignalKind: signalstore.KindJobChange, CompanyName: "C",
		})
	}
	out := clay.CapLeads(leads, 12)
	if len(out) != 12 {
		t.Fatalf("got %d", len(out))
	}
}
