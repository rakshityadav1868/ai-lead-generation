package signalstore_test

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func salesICP() signalstore.ICPCriteria {
	return signalstore.ICPCriteria{
		Titles: []string{
			"VP Sales", "Head of Sales", "CRO", "Sales Director",
			"Revenue Operations Manager", "Director of Business Development",
			"Head of Growth", "Chief Revenue Officer",
		},
		Industries: signalstore.DefaultB2BICPIndustries(),
		Locations:  []string{"United States", "United Kingdom", "Canada", "Australia"},
	}
}

// TestEvaluateBuyerFiveSignals drives the SHIPPED EvaluateBuyer gate for all five kinds.
func TestEvaluateBuyerFiveSignals(t *testing.T) {
	icp := salesICP()
	comp := "https://www.linkedin.com/company/apolloio"

	// One valid buyer per signal kind (real proof language - no filter free-pass).
	buyers := []struct {
		kind, name, title, li, snip, company, source string
	}{
		{signalstore.KindCompetitorEngagement, "Alice Buyer", "VP Sales | B2B SaaS", "https://www.linkedin.com/in/alice-buyer-vp", "How much does this cost for our team?", "Acme SaaS", "https://www.linkedin.com/feed/update/urn:li:activity:1"},
		{signalstore.KindPainPost, "Bob Pain", "Head of Sales | B2B SaaS", "https://www.linkedin.com/in/bob-pain-sales", "Struggling with sales prospecting tools for our team - any recommendations?", "Acme SaaS", "https://www.linkedin.com/feed/update/urn:li:activity:2"},
		{signalstore.KindHiring, "Cara Hire", "CRO at Scale SaaS", "https://www.linkedin.com/in/cara-hire-cro", "We're hiring AEs to grow our sales team", "Scale SaaS", "https://www.linkedin.com/feed/update/urn:li:activity:3"},
		{signalstore.KindJobChange, "Dan Join", "Sales Director | B2B SaaS", "https://www.linkedin.com/in/dan-join-sales", "Excited to join Acme as Sales Director next month", "Acme SaaS", ""},
		{signalstore.KindFunding, "Eve Raise", "Head of Growth | SaaS", "https://www.linkedin.com/in/eve-raise-growth", "We raised our Series A to grow GTM", "Start SaaS", "https://www.linkedin.com/feed/update/urn:li:activity:4"},
	}
	for _, b := range buyers {
		ct := ""
		if b.kind == signalstore.KindCompetitorEngagement {
			ct = comp
		}
		ev := signalstore.EvaluateBuyerWithSource(b.kind, b.name, b.title, b.company, b.li, "", b.snip, b.source, ct, "San Francisco Bay Area", icp)
		// (location is campaign ICP geo - never cookie locality)
		if !ev.Match || !ev.Promote {
			t.Fatalf("%s buyer should match+promote: %+v", b.kind, ev)
		}
		if !strings.Contains(strings.ToLower(ev.Reason), "icp") {
			t.Fatalf("%s reason should cite ICP, got %q", b.kind, ev.Reason)
		}
		if !strings.Contains(b.li, "/in/") {
			t.Fatalf("url must be /in/: %s", b.li)
		}
	}
}

func TestEvaluateBuyerRejectsCompetitorStaff(t *testing.T) {
	icp := salesICP()
	comp := "https://www.linkedin.com/company/apolloio"
	ev := signalstore.EvaluateBuyer(
		signalstore.KindCompetitorEngagement,
		"Katie Parkes",
		"Director of Social & Community @ Apollo.io | Ex-Shopify",
		"Apollo.io",
		"https://www.linkedin.com/in/katie-parkes",
		"",
		"Thanks for engaging!",
		comp,
		icp,
	)
	if ev.Match || ev.Promote {
		t.Fatalf("Apollo staff must never be a buyer: %+v", ev)
	}
	if !strings.Contains(strings.ToLower(ev.Reason), "competitor") {
		t.Fatalf("reason should mention competitor staff, got %q", ev.Reason)
	}
}

func TestEvaluateBuyerRejectsJunkAndNonICP(t *testing.T) {
	icp := salesICP()
	// UI junk
	ev := signalstore.EvaluateBuyer(signalstore.KindPainPost, "Available Positions", "Technical Lead", "", "https://linkedin.com/in/available-positions", "", "pain", "", icp)
	if ev.Match {
		t.Fatal("junk name must not match")
	}
	// Real person, wrong title
	ev = signalstore.EvaluateBuyer(signalstore.KindPainPost, "Luke Marketer", "B2B SaaS Content Marketer", "Agency", "https://www.linkedin.com/in/luke-marketer", "", "sales tips", "", icp)
	if ev.Match {
		t.Fatal("content marketer is not sales-buyer ICP")
	}
	// Job change without role-change language
	ev = signalstore.EvaluateBuyer(signalstore.KindJobChange, "Dan Join", "Sales Director", "Acme", "https://www.linkedin.com/in/dan-join-sales", "", "Great post about leadership", "", icp)
	if ev.Match {
		t.Fatal("job_change without join language must fail")
	}
	// Funding without funding language
	ev = signalstore.EvaluateBuyer(signalstore.KindFunding, "Eve Raise", "Head of Growth", "StartCo", "https://www.linkedin.com/in/eve-raise-growth", "", "Loving our product roadmap", "", icp)
	if ev.Match {
		t.Fatal("funding without raise language must fail")
	}
}

func TestLooksLikeJobChangeAndFunding(t *testing.T) {
	if !signalstore.LooksLikeJobChange("Excited to join Stripe as VP Sales", "") {
		t.Fatal("expected job change")
	}
	if signalstore.LooksLikeJobChange("Congrats on the launch!", "VP Sales") {
		t.Fatal("congrats is not job change")
	}
	if !signalstore.LooksLikeFunding("We raised our Series A led by a16z", "") {
		t.Fatal("expected funding")
	}
	if signalstore.LooksLikeFunding("Hiring sales reps", "CRO") {
		t.Fatal("hiring is not funding")
	}
}

func TestShouldPromoteAllFiveKinds(t *testing.T) {
	for _, k := range []string{
		signalstore.KindCompetitorEngagement,
		signalstore.KindPainPost,
		signalstore.KindHiring,
		signalstore.KindJobChange,
		signalstore.KindFunding,
	} {
		if !signalstore.ShouldPromoteToContacts(k) {
			t.Fatalf("kind %s should be promotable after EvaluateBuyer", k)
		}
	}
}

func TestICPMatchPromotesStrongBuyerWithoutJobChange(t *testing.T) {
	icp := salesICP()
	// CRO at a SaaS company - not a 90d job-change, still a great ICP lead.
	ev := signalstore.EvaluateBuyerWithSource(
		signalstore.KindICPMatch,
		"Alex Cramer", "Chief Revenue Officer (CRO)", "Cresta",
		"https://www.linkedin.com/in/alexcramer", "",
		"Strong ICP fit: CRO at Cresta - title + company match your ICP",
		"",
		"",
		"San Francisco Bay Area",
		icp,
	)
	if !ev.Match || !ev.Promote {
		t.Fatalf("ICP match should promote: %+v", ev)
	}
	// Same person as job_change without proof must fail.
	ev2 := signalstore.EvaluateBuyer(
		signalstore.KindJobChange,
		"Alex Cramer", "CRO", "Cresta",
		"https://www.linkedin.com/in/alexcramer", "",
		"CRO at Cresta",
		"",
		icp,
	)
	if ev2.Match {
		t.Fatalf("job_change without date/language must not match: %+v", ev2)
	}
}

func TestHiringRequiresPostProof(t *testing.T) {
	icp := salesICP()
	// People-search activelyHiring (even with geo) without a post URL - reject.
	evGeo := signalstore.EvaluateBuyerWithSource(
		signalstore.KindHiring,
		"Drew Davis", "VP of Sales", "SomeCo SaaS",
		"https://www.linkedin.com/in/drew-davis-test", "",
		"VP of Sales",
		"", // no post proof
		"",
		"New York, United States",
		icp,
		signalstore.EvidenceLinkedInActivelyHiringGeo,
	)
	if evGeo.Match || evGeo.Promote {
		t.Fatalf("geo activelyHiring without post must NOT promote: %+v", evGeo)
	}
	// Junk voyager chrome snippet + profile - reject.
	evJunk := signalstore.EvaluateBuyerWithSource(
		signalstore.KindHiring,
		"Amanda P", "VP of Sales", "Fathom",
		"https://www.linkedin.com/in/amandapuzin", "",
		"6K followers | com.linkedin.voyager.dash.deco.search.SimpleInsight",
		"https://www.linkedin.com/in/amandapuzin",
		"",
		"United States",
		icp,
		signalstore.EvidenceLinkedInActivelyHiringGeo,
	)
	if evJunk.Match || evJunk.Promote {
		t.Fatalf("voyager chrome must NOT promote: %+v", evJunk)
	}
	// Real hiring POST + language → promote.
	ev2 := signalstore.EvaluateBuyerWithSource(
		signalstore.KindHiring,
		"Drew Davis", "VP of Sales", "SomeCo SaaS",
		"https://www.linkedin.com/in/drew-davis-test", "",
		"We're hiring SDRs and AEs to join our sales team",
		"https://www.linkedin.com/feed/update/urn:li:activity:999001",
		"",
		"New York, United States",
		icp,
	)
	if !ev2.Match || !ev2.Promote {
		t.Fatalf("hiring post + language should promote: %+v", ev2)
	}
}

func TestJobChangeRejectsPathEvidenceAlone(t *testing.T) {
	icp := salesICP()
	icp.Industries = signalstore.DefaultB2BICPIndustries()
	icp.Locations = []string{"United States", "United Kingdom", "Canada", "Australia"}

	// Bare filter WITHOUT geo - MUST NOT promote (India cookie free-pass bug).
	ev := signalstore.EvaluateBuyer(
		signalstore.KindJobChange,
		"Dan Join", "Sales Director", "Acme SaaS",
		"https://www.linkedin.com/in/dan-join-sales", "",
		"Helping B2B teams grow",
		"",
		icp,
		signalstore.EvidenceLinkedInRecentlyChangedJobs,
	)
	if ev.Match || ev.Promote {
		t.Fatalf("bare filter without geo must NOT promote: %+v", ev)
	}

	// Geo-scoped search alone is shortlist only - must NOT promote without profile date.
	evGeo := signalstore.EvaluateBuyerWithSource(
		signalstore.KindJobChange,
		"Dan Join", "Sales Director", "Acme SaaS",
		"https://www.linkedin.com/in/dan-join-sales", "",
		"Sales Director at Acme SaaS",
		"",
		"",
		"San Francisco Bay Area",
		icp,
		signalstore.EvidenceLinkedInRecentlyChangedJobsGeo,
	)
	if evGeo.Match || evGeo.Promote {
		t.Fatalf("geo search alone must NOT promote (need profile date): %+v", evGeo)
	}

	// Profile experience date within window → promote (ground truth).
	evProf := signalstore.EvaluateBuyerWithSource(
		signalstore.KindJobChange,
		"Dan Join", "Sales Director", "Acme SaaS",
		"https://www.linkedin.com/in/dan-join-sales", "",
		"Current role started May 2026 (~60 days ago) - within 90-day strategic window · Sales Director at Acme SaaS",
		"",
		"",
		"San Francisco Bay Area",
		icp,
		signalstore.EvidenceProfileCurrentRoleRecent,
	)
	if !evProf.Match || !evProf.Promote {
		t.Fatalf("profile current-role date should promote: %+v", evProf)
	}

	// Real join announcement → promote.
	ev2 := signalstore.EvaluateBuyer(
		signalstore.KindJobChange,
		"Dan Join", "Sales Director", "Acme SaaS",
		"https://www.linkedin.com/in/dan-join-sales", "",
		"Excited to join Acme SaaS as Sales Director!",
		"",
		icp,
	)
	if !ev2.Match || !ev2.Promote {
		t.Fatalf("real join language should promote: %+v", ev2)
	}
}
