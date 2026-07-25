package store

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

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
