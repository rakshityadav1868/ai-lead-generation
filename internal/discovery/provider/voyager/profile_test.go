package voyager_test

import (
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
)

func TestPublicIDFromProfileURL(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		// Canonical form the product uses.
		{"https://www.linkedin.com/in/alexcramer/", "alexcramer"},
		{"https://www.linkedin.com/in/alexcramer", "alexcramer"},
		{"https://www.linkedin.com/in/jane-doe-123", "jane-doe-123"},
		{"https://www.linkedin.com/in/jane-doe-123?miniProfileUrn=x", "jane-doe-123"},
		{"https://linkedin.com/in/Jane_Doe/", "Jane_Doe"},
		{"", ""},
		{"https://www.linkedin.com/search/results/people/", ""},
	}
	for _, c := range cases {
		if got := voyager.PublicIDFromProfileURL(c.in); got != c.want {
			t.Fatalf("PublicIDFromProfileURL(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

func TestExtractFsdProfileURN(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"urn:li:fsd_profile:ACoAABObmAYB2juuY", "urn:li:fsd_profile:ACoAABObmAYB2juuY"},
		{"urn:li:fsd_entityResultViewModel:(urn:li:fsd_profile:ACoAABObmAYB2juuY,SEARCH_SRP,DEFAULT)", "urn:li:fsd_profile:ACoAABObmAYB2juuY"},
		{"urn:li:fs_miniProfile:ACoAABObmAYB2juuY", "urn:li:fsd_profile:ACoAABObmAYB2juuY"},
		{"", ""},
	}
	for _, c := range cases {
		if got := voyager.ExtractFsdProfileURN(c.in); got != c.want {
			t.Fatalf("ExtractFsdProfileURN(%q)=%q want %q", c.in, got, c.want)
		}
	}
}

func TestParseCurrentRoleFromProfileJSON(t *testing.T) {
	// Minimal positions payload: present role started 2 months ago + old ended role.
	body := []byte(`{
	  "elements": [
	    {
	      "$type": "com.linkedin.voyager.identity.profile.Position",
	      "title": "VP Sales",
	      "companyName": "Acme SaaS",
	      "dateRange": {
	        "start": {"year": 2018, "month": 3},
	        "end": {"year": 2024, "month": 1}
	      }
	    },
	    {
	      "$type": "com.linkedin.voyager.identity.profile.Position",
	      "title": "CRO",
	      "companyName": "NewCo AI",
	      "dateRange": {
	        "start": {"year": 2026, "month": 5, "day": 1}
	      }
	    }
	  ]
	}`)
	// Override "now" via RoleStartedWithin separately; parse must pick present CRO.
	role, err := voyager.ParseCurrentRoleFromProfileJSON(body)
	if err != nil {
		t.Fatal(err)
	}
	if role.Title != "CRO" {
		t.Fatalf("want current CRO, got %+v", role)
	}
	if role.Company != "NewCo AI" {
		t.Fatalf("company=%q", role.Company)
	}
	if !role.HasStart {
		t.Fatal("expected start date")
	}
	if role.Start.Year() != 2026 || role.Start.Month() != 5 {
		t.Fatalf("start=%v", role.Start)
	}
}

func TestRoleStartedWithin(t *testing.T) {
	now := time.Date(2026, 7, 14, 0, 0, 0, 0, time.UTC)
	// Started 60 days ago → within 90d
	start := now.AddDate(0, 0, -60)
	if !voyager.RoleStartedWithin(start, true, 90, now) {
		t.Fatal("60d should be within 90d")
	}
	// Started 2 years ago → outside
	old := now.AddDate(-2, 0, 0)
	if voyager.RoleStartedWithin(old, true, 90, now) {
		t.Fatal("2y should be outside 90d")
	}
	// No start
	if voyager.RoleStartedWithin(time.Time{}, false, 90, now) {
		t.Fatal("missing start must fail")
	}
	// 6-month window
	start5m := now.AddDate(0, -5, 0)
	if !voyager.RoleStartedWithin(start5m, true, 180, now) {
		t.Fatal("5 months should be within 180d")
	}
}
