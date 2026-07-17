package signalstore_test

import (
	"context"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestInsertAndListICPMatchFilter(t *testing.T) {
	ctx := context.Background()
	m := signalstore.NewMemory()
	campaign := "camp-1"

	matched, err := m.InsertSignal(ctx, signalstore.Signal{
		CampaignID:        campaign,
		SignalKind:        signalstore.KindCompetitorEngagement,
		PersonLinkedInURL: "https://linkedin.com/in/alice",
		PersonName:        "Alice",
		PersonTitle:       "VP Sales",
		ICPMatch:          true,
		ObservedAt:        time.Now().Add(-time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	if matched.ID == "" {
		t.Fatal("expected generated id")
	}

	if _, err := m.InsertSignal(ctx, signalstore.Signal{
		CampaignID:        campaign,
		SignalKind:        signalstore.KindPainPost,
		PersonLinkedInURL: "https://linkedin.com/in/bob",
		PersonName:        "Bob",
		PersonTitle:       "Intern",
		ICPMatch:          false,
	}); err != nil {
		t.Fatal(err)
	}

	all, err := m.ListSignals(ctx, campaign, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 {
		t.Fatalf("want 2 signals, got %d", len(all))
	}

	only, err := m.ListSignals(ctx, campaign, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(only) != 1 {
		t.Fatalf("want 1 icp_match signal, got %d", len(only))
	}
	if only[0].PersonName != "Alice" {
		t.Fatalf("want Alice, got %s", only[0].PersonName)
	}
}

func TestRegisterJobsAndClaim(t *testing.T) {
	ctx := context.Background()
	m := signalstore.NewMemory()
	n, err := m.RegisterCampaignJobs(ctx, "c1",
		[]string{"https://linkedin.com/company/acme"},
		[]string{"can't find leads"},
		[]string{"VP Sales"},
		[]string{"vp"},
	)
	if err != nil {
		t.Fatal(err)
	}
	// 1 competitor + 1 keyword + hiring + job_change + funding = 5
	if n != 5 {
		t.Fatalf("want 5 jobs, got %d", n)
	}
	jobs, err := m.ClaimJobs(ctx, 10, time.Minute, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 5 {
		t.Fatalf("want 5 claimed, got %d", len(jobs))
	}
	// Immediate reclaim should be empty (staleAfter not elapsed).
	again, err := m.ClaimJobs(ctx, 10, time.Hour, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(again) != 0 {
		t.Fatalf("want 0 re-claim, got %d", len(again))
	}
}

func TestMatchICP(t *testing.T) {
	ok := signalstore.MatchICP("VP of Sales", "Acme", "acme.com", signalstore.ICPCriteria{
		Titles: []string{"VP Sales", "Head of Sales"},
	})
	if !ok {
		t.Fatal("expected title match on VP of Sales vs VP Sales substring - check: contains vp sales?")
	}
	// "VP of Sales" contains neither "vp sales" nor "head of sales" as contiguous -
	// fix: titles should match token-wise OR we use broader contains. Documented
	// behavior uses substring; "vp sales" is not in "vp of sales". Assert seniority.
	ok = signalstore.MatchICP("VP of Sales", "Acme", "acme.com", signalstore.ICPCriteria{
		Seniorities: []string{"vp"},
	})
	if !ok {
		t.Fatal("expected seniority vp to match VP of Sales")
	}
	ok = signalstore.MatchICP("Junior Intern", "Acme", "acme.com", signalstore.ICPCriteria{
		Titles: []string{"VP Sales"},
	})
	if ok {
		t.Fatal("expected non-match for intern vs VP Sales")
	}
	// Empty criteria accepts.
	if !signalstore.MatchICP("anything", "", "", signalstore.ICPCriteria{}) {
		t.Fatal("empty criteria should accept")
	}
}

func TestPriorityOrder(t *testing.T) {
	now := time.Now()
	// Job change highest, then hiring, competitor, funding.
	in := []signalstore.Signal{
		{SignalKind: signalstore.KindFunding, PersonName: "F", ObservedAt: now},
		{SignalKind: signalstore.KindHiring, PersonName: "H", ObservedAt: now},
		{SignalKind: signalstore.KindCompetitorEngagement, PersonName: "C", ObservedAt: now},
		{SignalKind: signalstore.KindJobChange, PersonName: "J", ObservedAt: now},
	}
	out := signalstore.SortSignalsByPriority(in)
	if out[0].PersonName != "J" || out[1].PersonName != "H" || out[2].PersonName != "C" || out[3].PersonName != "F" {
		t.Fatalf("bad order: %v %v %v %v", out[0].PersonName, out[1].PersonName, out[2].PersonName, out[3].PersonName)
	}
}
