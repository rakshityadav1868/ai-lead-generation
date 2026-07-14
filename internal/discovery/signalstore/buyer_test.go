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
	}
}

// TestEvaluateBuyerFiveSignals drives the SHIPPED EvaluateBuyer gate for all five kinds.
func TestEvaluateBuyerFiveSignals(t *testing.T) {
	icp := salesICP()
	comp := "https://www.linkedin.com/company/apolloio"

	// One valid buyer per signal kind.
	buyers := []struct {
		kind, name, title, li, snip, company string
	}{
		{signalstore.KindCompetitorEngagement, "Alice Buyer", "VP Sales at Acme", "https://www.linkedin.com/in/alice-buyer-vp", "How much does this cost for our team?", "Acme"},
		{signalstore.KindPainPost, "Bob Pain", "Head of Sales | B2B SaaS", "https://www.linkedin.com/in/bob-pain-sales", "Struggling with sales prospecting tools for our team", "Acme"},
		{signalstore.KindHiring, "Cara Hire", "CRO at ScaleCo", "https://www.linkedin.com/in/cara-hire-cro", "Hiring AE team", "ScaleCo"},
		{signalstore.KindJobChange, "Dan Join", "Sales Director", "https://www.linkedin.com/in/dan-join-sales", "Excited to join Acme as Sales Director next month", "Acme"},
		{signalstore.KindFunding, "Eve Raise", "Head of Growth", "https://www.linkedin.com/in/eve-raise-growth", "We raised our Series A to grow GTM", "StartCo"},
	}
	for _, b := range buyers {
		ct := ""
		if b.kind == signalstore.KindCompetitorEngagement {
			ct = comp
		}
		ev := signalstore.EvaluateBuyer(b.kind, b.name, b.title, b.company, b.li, "", b.snip, ct, icp)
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

func TestJobChangeWithLinkedInFilterEvidenceNoForgedSnippet(t *testing.T) {
	icp := salesICP()
	// No join language in snippet — only LinkedIn path evidence.
	ev := signalstore.EvaluateBuyer(
		signalstore.KindJobChange,
		"Dan Join", "Sales Director", "Acme",
		"https://www.linkedin.com/in/dan-join-sales", "",
		"Helping B2B teams grow", // not job-change language
		"",
		icp,
		signalstore.EvidenceLinkedInRecentlyChangedJobs,
	)
	if !ev.Match || !ev.Promote {
		t.Fatalf("LinkedIn recently-changed-jobs evidence + ICP should promote: %+v", ev)
	}
	// Without evidence, same snippet must fail.
	ev2 := signalstore.EvaluateBuyer(
		signalstore.KindJobChange,
		"Dan Join", "Sales Director", "Acme",
		"https://www.linkedin.com/in/dan-join-sales", "",
		"Helping B2B teams grow",
		"",
		icp,
	)
	if ev2.Match {
		t.Fatal("without path evidence or join language, job_change must not match")
	}
}
