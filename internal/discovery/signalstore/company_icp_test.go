package signalstore_test

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestCompanyICPFitRejectsNonICPVerticals(t *testing.T) {
	cases := []struct {
		title, company string
		wantSub        string
	}{
		{"Vice President-Sales @ Great Value Realty", "Great Value Realty", "realty"},
		{"Assistant Vice President Sales at IndusInd Bank", "IndusInd Bank", "bank"},
		{"CEO at The Skillians || D2C Builder", "The Skillians", "d2c"},
		{"VP Sales | Avighna Group | Ultra luxury real estate", "Avighna Group", "real estate"},
	}
	for _, c := range cases {
		ok, why := signalstore.CompanyICPFit(c.title, c.company, "", nil)
		if ok {
			t.Fatalf("expected reject for %q: %s", c.title, why)
		}
		if !strings.Contains(strings.ToLower(why), strings.ToLower(c.wantSub)) &&
			!strings.Contains(strings.ToLower(why), "outside icp") &&
			!strings.Contains(strings.ToLower(why), "does not match") {
			t.Fatalf("reason should mention industry, got %q for %q", why, c.title)
		}
	}
}

func TestCompanyICPFitAllowsB2BTech(t *testing.T) {
	cases := []struct{ title, company string }{
		{"VP Sales | B2B SaaS", "Acme SaaS"},
		{"Head of Sales | AI-Led Digital Transformation | Tech Consulting", "ScaleCo"},
		{"CRO at fintech startup", "PayStack"},
		{"VP Sales at Acme", "Acme"}, // short brand — title gate only
	}
	for _, c := range cases {
		ok, why := signalstore.CompanyICPFit(c.title, c.company, "", signalstore.DefaultB2BICPIndustries())
		if !ok {
			t.Fatalf("expected allow for %q (%s): %s", c.title, c.company, why)
		}
	}
}

func TestEvaluateBuyerRejectsRealtyEvenWithVPSalesTitle(t *testing.T) {
	icp := salesICP()
	icp.Industries = signalstore.DefaultB2BICPIndustries()
	ev := signalstore.EvaluateBuyer(
		signalstore.KindPainPost,
		"Aditya Kapoor",
		"Vice President-Sales @ Great Value Realty | Driving Strategic Growth",
		"Great Value Realty",
		"https://www.linkedin.com/in/aditya-kapoor-realty",
		"",
		"pain",
		"",
		icp,
	)
	if ev.Match || ev.Promote {
		t.Fatalf("realty VP must not promote: %+v", ev)
	}
	if !strings.Contains(strings.ToLower(ev.Reason), "icp") &&
		!strings.Contains(strings.ToLower(ev.Reason), "realty") &&
		!strings.Contains(strings.ToLower(ev.Reason), "outside") {
		t.Fatalf("reason=%q", ev.Reason)
	}
}
