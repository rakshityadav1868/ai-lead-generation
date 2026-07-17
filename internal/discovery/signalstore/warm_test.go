package signalstore_test

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestIsCompetitorStaff(t *testing.T) {
	comp := "https://www.linkedin.com/company/11x-ai"
	if !signalstore.IsCompetitorStaff("CEO at 11x", "11x", "Prabhav Jain", comp) {
		t.Fatal("expected CEO at 11x to be competitor staff")
	}
	if !signalstore.IsCompetitorStaff("VP Sales at 11x | Building GTM", "", "Greg", comp) {
		t.Fatal("expected VP at 11x to be staff")
	}
	if signalstore.IsCompetitorStaff("VP Sales at Acme", "Acme Corp", "Alice", comp) {
		t.Fatal("Acme VP should NOT be competitor staff")
	}
	if signalstore.IsCompetitorStaff("Partner at a16z", "Andreessen Horowitz", "Joe", comp) {
		t.Fatal("a16z partner should not be filtered as 11x staff")
	}
}

func TestSignalLabelExplicit(t *testing.T) {
	if got := signalstore.SignalLabel(signalstore.KindCompetitorEngagement); got == "" {
		t.Fatal("empty label")
	}
	if got := signalstore.SignalLabel(signalstore.KindPainPost); got == "" {
		t.Fatal("empty pain label")
	}
	jc := signalstore.SignalLabel(signalstore.KindJobChange)
	if jc == "" {
		t.Fatal("empty job-change label")
	}
	if !strings.Contains(strings.ToLower(jc), "job change") {
		t.Fatalf("job-change label = %q", jc)
	}
}

func TestCommentShowsInterest(t *testing.T) {
	if !signalstore.CommentShowsInterest("How much does this cost for our sales team?") {
		t.Fatal("buying question should count")
	}
	if !signalstore.CommentShowsInterest("Interested - does this integrate with Salesforce?") {
		t.Fatal("interested + integrate should count")
	}
	if signalstore.CommentShowsInterest("not interested, stop messaging") {
		t.Fatal("disinterest should drop")
	}
	// Empty text still allowed (API often omits body; person filters still apply).
	if !signalstore.CommentShowsInterest("") {
		t.Fatal("empty comment body should pass (staff/person filters still apply)")
	}
	if signalstore.CommentShowsInterest("Congrats! 🔥") {
		t.Fatal("short cheerleading should not count")
	}
	if !signalstore.CommentShowsInterest("We have been looking for something like this for our outbound team for months now.") {
		t.Fatal("substantive comment should count")
	}
}

func TestApolloStaffDetected(t *testing.T) {
	comp := "https://www.linkedin.com/company/apolloio"
	if !signalstore.IsCompetitorStaff(
		"Director of Social & Community @ Apollo.io | Ex-Shopify",
		"",
		"Katie Parkes",
		comp,
	) {
		t.Fatal("Katie @ Apollo.io must be competitor staff")
	}
	if signalstore.IsCompetitorStaff("VP Sales at Acme", "Acme", "Alice", comp) {
		t.Fatal("Acme VP should not be apollo staff")
	}
}

func TestFactorsAIPeerStaffNotBuyer(t *testing.T) {
	// Watching Apollo should still drop Factors.ai employees (peer product).
	apollo := "https://www.linkedin.com/company/apolloio"
	if !signalstore.IsCompetitorStaffAny(
		"Demand Generation @ Factors.ai",
		"Factors.ai",
		"Abhishek Singh",
		apollo,
	) {
		t.Fatal("Factors.ai employee must be treated as competitor/peer staff")
	}
	// Company field alone
	if !signalstore.IsCompetitorStaffAny(
		"Lead Generation | Demand Generation",
		"Factors.ai",
		"Abhishek Singh",
		apollo,
	) {
		t.Fatal("company Factors.ai must trigger peer filter")
	}
	ev := signalstore.EvaluateBuyer(
		signalstore.KindCompetitorEngagement,
		"Abhishek Singh",
		"Lead Generation | Demand Generation",
		"Factors.ai",
		"https://www.linkedin.com/in/gtmabhisingh",
		"",
		"interested in pricing",
		apollo,
		signalstore.ICPCriteria{Titles: signalstore.DefaultSalesBuyerTitles()},
	)
	if ev.Match || ev.Promote {
		t.Fatalf("Factors.ai employee must not promote: %+v", ev)
	}
}

func TestJobChangePromotableWhenBuyerGatePasses(t *testing.T) {
	// Promote flag is open for all five kinds; EvaluateBuyer still blocks junk.
	if !signalstore.ShouldPromoteToContacts(signalstore.KindJobChange) {
		t.Fatal("job_change should be promotable when EvaluateBuyer passes")
	}
	if !signalstore.ShouldPromoteToContacts(signalstore.KindCompetitorEngagement) {
		t.Fatal("competitor engagement should still promote when quality gates pass")
	}
	if !signalstore.ShouldPromoteToContacts(signalstore.KindFunding) {
		t.Fatal("funding should be promotable when EvaluateBuyer passes")
	}
}
