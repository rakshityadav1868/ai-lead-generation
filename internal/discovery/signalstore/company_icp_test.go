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

func TestHasRealEmployerRejectsSelfEmployed(t *testing.T) {
	cases := []struct{ title, company string }{
		{"Vice President of Sales", "Self-employed"},
		{"VP Sales", ""},
		{"VP Sales · Self-employed", ""},
		{"Freelance VP Sales", "Freelance"},
	}
	for _, c := range cases {
		ok, why := signalstore.HasRealEmployer(c.title, c.company)
		if ok {
			t.Fatalf("expected reject for title=%q company=%q got ok why=%s", c.title, c.company, why)
		}
	}
	ok, emp := signalstore.HasRealEmployer("VP Sales at Rippling", "")
	if !ok || !strings.Contains(strings.ToLower(emp), "rippling") {
		t.Fatalf("expected Rippling employer, got ok=%v emp=%q", ok, emp)
	}
}

func TestEvaluateBuyerRejectsSelfEmployedVPSales(t *testing.T) {
	icp := salesICP()
	icp.Industries = signalstore.DefaultB2BICPIndustries()
	ev := signalstore.EvaluateBuyerWithSource(
		signalstore.KindPainPost,
		"Vishnu Teli",
		"Vice President of Sales",
		"Self-employed",
		"https://www.linkedin.com/in/vishnu-teli-417aa3275",
		"",
		"Struggling with lead generation and sales prospecting tools",
		"https://www.linkedin.com/feed/update/urn:li:activity:9",
		"",
		"",
		icp,
	)
	if ev.Match || ev.Promote {
		t.Fatalf("self-employed VP must never promote: %+v", ev)
	}
}

func TestEvaluateBuyerRejectsRealtyEvenWithVPSalesTitle(t *testing.T) {
	icp := salesICP()
	icp.Industries = signalstore.DefaultB2BICPIndustries()
	ev := signalstore.EvaluateBuyerWithSource(
		signalstore.KindPainPost,
		"Aditya Kapoor",
		"Vice President-Sales @ Great Value Realty | Driving Strategic Growth",
		"Great Value Realty",
		"https://www.linkedin.com/in/aditya-kapoor-realty",
		"",
		"Struggling with sales prospecting tools for our realty pipeline",
		"https://www.linkedin.com/feed/update/urn:li:activity:8",
		"",
		"",
		icp,
	)
	if ev.Match || ev.Promote {
		t.Fatalf("realty VP must not promote: %+v", ev)
	}
	if !strings.Contains(strings.ToLower(ev.Reason), "icp") &&
		!strings.Contains(strings.ToLower(ev.Reason), "realty") &&
		!strings.Contains(strings.ToLower(ev.Reason), "outside") &&
		!strings.Contains(strings.ToLower(ev.Reason), "company") {
		t.Fatalf("reason=%q", ev.Reason)
	}
}
