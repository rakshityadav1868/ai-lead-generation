package harvest

import (
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// profileStartedMonthsAgo builds a minimal HarvestAPI profile row whose current
// ("Present") role started n months ago.
func profileStartedMonthsAgo(n int) map[string]any {
	start := time.Now().AddDate(0, -n, 0)
	return map[string]any{
		"firstName":   "Jane",
		"lastName":    "Doe",
		"linkedinUrl": "https://linkedin.com/in/janedoe",
		"experience": []any{
			map[string]any{
				"position":    "VP of Sales",
				"companyName": "Acme",
				"endDate":     map[string]any{"text": "Present"},
				"startDate": map[string]any{
					"year":  float64(start.Year()),
					"month": float64(int(start.Month())),
				},
			},
		},
	}
}

func hasJobChange(p provider.Person) bool {
	for _, s := range p.Signals {
		if s.Kind == provider.SignalJobChange {
			return true
		}
	}
	return false
}

func TestJobChangeSignal_RecentRoleTagged(t *testing.T) {
	p, ok := mapProfile(profileStartedMonthsAgo(1)) // ~30 days
	if !ok {
		t.Fatal("mapProfile returned !ok for a valid row")
	}
	if !hasJobChange(p) {
		t.Fatalf("expected job-change signal for a 1-month-old role, got signals %+v", p.Signals)
	}
}

func TestJobChangeSignal_TenuredRoleNotTagged(t *testing.T) {
	p, ok := mapProfile(profileStartedMonthsAgo(18)) // long-tenured
	if !ok {
		t.Fatal("mapProfile returned !ok for a valid row")
	}
	if hasJobChange(p) {
		t.Fatalf("did not expect job-change signal for an 18-month-old role, got %+v", p.Signals)
	}
}

func TestJobChangeSignal_UnknownStartNotTagged(t *testing.T) {
	// No startDate → tenure unknown → must not be flagged as new.
	raw := map[string]any{
		"firstName":   "No",
		"lastName":    "Date",
		"linkedinUrl": "https://linkedin.com/in/nodate",
		"experience": []any{
			map[string]any{
				"position": "VP Sales",
				"endDate":  map[string]any{"text": "Present"},
			},
		},
	}
	p, ok := mapProfile(raw)
	if !ok {
		t.Fatal("mapProfile returned !ok")
	}
	if hasJobChange(p) {
		t.Fatalf("unknown start date must not be flagged as job change, got %+v", p.Signals)
	}
}
