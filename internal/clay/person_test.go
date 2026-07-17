package clay_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestToSignal_AndContacts(t *testing.T) {
	p := clay.PersonLead{
		SignalKind:  "job_change",
		Name:        "Ada Lovelace",
		Title:       "VP Engineering",
		CompanyName: "Analytic Engines",
		LinkedInURL: "https://www.linkedin.com/in/ada-lovelace",
		Email:       "ada@analytic.example",
		Snippet:     "Excited to join as VP Engineering",
	}
	sig := clay.ToSignal("camp-1", p)
	if !sig.ICPMatch {
		t.Fatal("expected ICPMatch true for Clay-filtered lead")
	}
	if sig.SignalKind != signalstore.KindJobChange {
		t.Fatalf("kind %q", sig.SignalKind)
	}
	if sig.Email != "ada@analytic.example" {
		t.Fatalf("email %q", sig.Email)
	}
	if len(sig.SourceTags) == 0 || sig.SourceTags[0] != "clay" {
		t.Fatalf("source tags %v", sig.SourceTags)
	}
	contacts := clay.ContactEntries(p)
	if len(contacts) < 2 {
		t.Fatalf("want linkedin+email, got %+v", contacts)
	}
	var hasLI, hasEM bool
	for _, c := range contacts {
		if c.Type == "linkedin" && c.Value == p.LinkedInURL {
			hasLI = true
		}
		if c.Type == "email" && c.Value == p.Email {
			hasEM = true
		}
	}
	if !hasLI || !hasEM {
		t.Fatalf("contacts missing fields: %+v", contacts)
	}
}

func TestSortPersonLeads_Priority(t *testing.T) {
	in := []clay.PersonLead{
		{Name: "C", SignalKind: signalstore.KindCompetitorEngagement, CompanyName: "X"},
		{Name: "A", SignalKind: signalstore.KindHiring, CompanyName: "Y"},
		{Name: "B", SignalKind: signalstore.KindJobChange, CompanyName: "Z"},
	}
	out := clay.SortPersonLeads(in)
	if out[0].SignalKind != signalstore.KindJobChange {
		t.Fatalf("first=%s", out[0].SignalKind)
	}
	if out[1].SignalKind != signalstore.KindHiring {
		t.Fatalf("second=%s", out[1].SignalKind)
	}
	if out[2].SignalKind != signalstore.KindCompetitorEngagement {
		t.Fatalf("third=%s", out[2].SignalKind)
	}
	// Confidence order matches product.
	if clay.WarmLeadConfidence(signalstore.KindJobChange) <= clay.WarmLeadConfidence(signalstore.KindHiring) {
		t.Fatal("job_change confidence should beat hiring")
	}
	if clay.WarmLeadConfidence(signalstore.KindHiring) <= clay.WarmLeadConfidence(signalstore.KindCompetitorEngagement) {
		t.Fatal("hiring confidence should beat competitor")
	}
}
