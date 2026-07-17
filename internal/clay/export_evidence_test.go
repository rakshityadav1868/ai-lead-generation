package clay_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
)

func TestWriteExportSampleToScratch(t *testing.T) {
	dir := os.Getenv("GOAL_SCRATCH")
	if dir == "" {
		t.Skip("GOAL_SCRATCH not set")
	}
	cfg := campaign.DefaultConfig()
	cfg.CampaignID = "sample-campaign"
	cfg.JobChangeMaxDays = 150
	cfg.CompetitorURLs = []string{"https://www.linkedin.com/company/peer"}
	exp, err := clay.Export(&cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.MarshalIndent(exp, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "clay-export-sample.json")
	if err := os.WriteFile(path, b, 0644); err != nil {
		t.Fatal(err)
	}
	t.Log("wrote", path)
}
