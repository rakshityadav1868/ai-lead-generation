package voyager_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
)

func TestCompanyUniversalName(t *testing.T) {
	cases := map[string]string{
		"https://www.linkedin.com/company/hubspot/":     "hubspot",
		"https://linkedin.com/company/gong-io":          "gong-io",
		"HubSpot Sales Hub":                             "hubspot-sales-hub",
		"ZoomInfo":                                      "zoominfo",
		"linkedin.com/company/salesloft?trk=x":          "salesloft",
		"  https://www.linkedin.com/company/Outreach/ ": "outreach",
	}
	for in, want := range cases {
		got := voyager.CompanyUniversalName(in)
		if got != want {
			t.Errorf("CompanyUniversalName(%q)=%q want %q", in, got, want)
		}
	}
}

func TestCompanyUpdatesPathUsesUniversalNameNotRawURNName(t *testing.T) {
	p := voyager.CompanyUpdatesPath("HubSpot Sales Hub")
	if contains(p, "fsd_company:HubSpot") {
		t.Fatalf("must not embed display name in fsd_company URN: %s", p)
	}
	if !contains(p, "companyUniversalName=hubspot-sales-hub") && !contains(p, "hubspot-sales-hub") {
		t.Fatalf("expected universal name slug in path: %s", p)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 ||
		(func() bool {
			for i := 0; i+len(sub) <= len(s); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
			return false
		})())
}
