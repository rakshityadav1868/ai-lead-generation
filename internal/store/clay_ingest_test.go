package store

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestClayLeadContactPreview_LinkedInAndEmail(t *testing.T) {
	lead := clay.PersonLead{
		SignalKind:  signalstore.KindJobChange,
		Name:        "Grace Hopper",
		Title:       "CTO",
		CompanyName: "Compile Co",
		LinkedInURL: "https://www.linkedin.com/in/grace-hopper",
		Email:       "grace@compile.example",
	}
	rows := ClayLeadContactPreview(lead)
	if len(rows) < 2 {
		t.Fatalf("expected linkedin+email rows, got %+v", rows)
	}
	var li, em string
	for _, r := range rows {
		switch r.Type {
		case "linkedin":
			li = r.Value
		case "email":
			em = r.Value
		}
	}
	if !strings.Contains(li, "/in/grace-hopper") {
		t.Fatalf("linkedin %q", li)
	}
	if em != "grace@compile.example" {
		t.Fatalf("email %q", em)
	}
	// Sources should mark clay.
	if len(rows[0].Sources) == 0 {
		t.Fatal("empty sources")
	}
	foundClay := false
	for _, s := range rows[0].Sources {
		if s == "clay" {
			foundClay = true
		}
	}
	if !foundClay {
		// email path also tags clay
		for _, r := range rows {
			for _, s := range r.Sources {
				if s == "clay" {
					foundClay = true
				}
			}
		}
	}
	if !foundClay {
		t.Fatalf("expected clay in sources: %+v", rows)
	}
}

func TestWarmLeadContactRows_EmailOptional(t *testing.T) {
	rows := WarmLeadContactRows("https://www.linkedin.com/in/x", "", []string{"clay"})
	if len(rows) != 1 || rows[0].Type != "linkedin" {
		t.Fatalf("linkedin-only: %+v", rows)
	}
	rows = WarmLeadContactRows("https://www.linkedin.com/in/x", "a@b.com", []string{"clay"})
	if len(rows) != 2 {
		t.Fatalf("want 2 rows: %+v", rows)
	}
}

func TestWarmLeadConfidence_PriorityOrder(t *testing.T) {
	jc := WarmLeadConfidence(signalstore.KindJobChange)
	hi := WarmLeadConfidence(signalstore.KindHiring)
	ce := WarmLeadConfidence(signalstore.KindCompetitorEngagement)
	if !(jc > hi && hi > ce) {
		t.Fatalf("confidence order job_change(%d) > hiring(%d) > competitor(%d)", jc, hi, ce)
	}
}
