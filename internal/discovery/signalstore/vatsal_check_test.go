package signalstore_test

import (
	"encoding/json"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// Regression: "CRO" must not match inside the word "across".
func TestCRODoesNotMatchAcross(t *testing.T) {
	full := "CFO-Track Finance Leader | FP&A | Capital Raising | $7M Raised across Seed & Series A | Global Experience | CA + MBA"
	raw := `["VP Sales","CRO","Head of Sales","GTM","Demand Generation"]`
	var titles []string
	if err := json.Unmarshal([]byte(raw), &titles); err != nil {
		t.Fatal(err)
	}
	icp := signalstore.ICPCriteria{Titles: titles}
	if signalstore.MatchICP(full, "", "", icp) {
		t.Fatal("must not match CRO via substring of 'across'")
	}
	if signalstore.MatchICP("CRO at Acme", "", "", icp) != true {
		t.Fatal("real CRO title must still match")
	}
}
