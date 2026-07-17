package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestWriteClayIngestPreviewToScratch(t *testing.T) {
	dir := os.Getenv("GOAL_SCRATCH")
	if dir == "" {
		t.Skip("GOAL_SCRATCH not set")
	}
	leads := []clay.PersonLead{
		{SignalKind: signalstore.KindCompetitorEngagement, Name: "C Comp", Title: "VP Sales", CompanyName: "BuyerCo", LinkedInURL: "https://www.linkedin.com/in/c-comp", Email: "c@buyer.example"},
		{SignalKind: signalstore.KindJobChange, Name: "A Job", Title: "CTO", CompanyName: "NewCo", LinkedInURL: "https://www.linkedin.com/in/a-job", Email: "a@newco.example"},
		{SignalKind: signalstore.KindHiring, Name: "B Hire", Title: "Eng Manager", CompanyName: "HireCo", LinkedInURL: "https://www.linkedin.com/in/b-hire"},
	}
	sorted := clay.SortPersonLeads(leads)
	type row struct {
		Order    int                  `json:"order"`
		Kind     string               `json:"signal_kind"`
		Name     string               `json:"name"`
		Contacts []WarmLeadContactRow `json:"contacts"`
		Conf     int                  `json:"confidence"`
	}
	var out []row
	for i, lead := range sorted {
		out = append(out, row{
			Order:    i + 1,
			Kind:     clay.NormalizeSignalKind(lead.SignalKind),
			Name:     lead.Name,
			Contacts: ClayLeadContactPreview(lead),
			Conf:     clay.WarmLeadConfidence(lead.SignalKind),
		})
	}
	if out[0].Kind != signalstore.KindJobChange {
		t.Fatalf("first kind %s", out[0].Kind)
	}
	// job_change lead must have email contact
	hasEmail := false
	for _, c := range out[0].Contacts {
		if c.Type == "email" && c.Value == "a@newco.example" {
			hasEmail = true
		}
	}
	if !hasEmail {
		t.Fatalf("missing email on first lead: %+v", out[0].Contacts)
	}
	payload := map[string]any{
		"priority_expected": []string{"job_change", "hiring"},
		"first_kind":        out[0].Kind,
		"leads":             out,
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	path := filepath.Join(dir, "clay-contact-ingest.log")
	if err := os.WriteFile(path, b, 0644); err != nil {
		t.Fatal(err)
	}
	t.Log(string(b))
}
