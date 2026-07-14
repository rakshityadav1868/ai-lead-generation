package signalstore_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestAbhishekFactorsBlocked(t *testing.T) {
	ev := signalstore.EvaluateBuyer(
		signalstore.KindCompetitorEngagement,
		"Abhishek Singh",
		"Lead Generation | Demand Generation",
		"",
		"https://www.linkedin.com/in/gtmabhisingh",
		"",
		"interested",
		"https://www.linkedin.com/company/apolloio/",
		signalstore.ICPCriteria{Titles: signalstore.DefaultSalesBuyerTitles()},
	)
	if ev.Match || ev.Promote {
		t.Fatalf("Abhishek/Factors must not promote: %+v", ev)
	}
}
