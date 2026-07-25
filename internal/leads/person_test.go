package leads_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/leads"
)

func TestSortPersonLeads_Priority(t *testing.T) {
	in := []leads.PersonLead{
		{Name: "C", SignalKind: signalstore.KindCompetitorEngagement, CompanyName: "X"},
		{Name: "A", SignalKind: signalstore.KindHiring, CompanyName: "Y"},
		{Name: "B", SignalKind: signalstore.KindJobChange, CompanyName: "Z"},
	}
	out := leads.SortPersonLeads(in)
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
	if leads.WarmLeadConfidence(signalstore.KindJobChange) <= leads.WarmLeadConfidence(signalstore.KindHiring) {
		t.Fatal("job_change confidence should beat hiring")
	}
	if leads.WarmLeadConfidence(signalstore.KindHiring) <= leads.WarmLeadConfidence(signalstore.KindCompetitorEngagement) {
		t.Fatal("hiring confidence should beat competitor")
	}
}
