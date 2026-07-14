package voyager_test

import (
	"context"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestFetchReadsOnlyICPMatchedFromStore(t *testing.T) {
	ctx := context.Background()
	mem := signalstore.NewMemory()
	campaign := "camp-fetch"

	if _, err := mem.InsertSignal(ctx, signalstore.Signal{
		CampaignID:        campaign,
		SignalKind:        signalstore.KindCompetitorEngagement,
		PersonLinkedInURL: "https://linkedin.com/in/alice",
		PersonName:        "Alice Matched",
		PersonTitle:       "VP Sales",
		CompanyName:       "Acme",
		CompanyDomain:     "acme.com",
		SourceURL:         "https://linkedin.com/company/rival/posts/1",
		TextSnippet:       "liked competitor post",
		ICPMatch:          true,
		ObservedAt:        time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := mem.InsertSignal(ctx, signalstore.Signal{
		CampaignID:        campaign,
		SignalKind:        signalstore.KindPainPost,
		PersonLinkedInURL: "https://linkedin.com/in/nope",
		PersonName:        "No Match",
		PersonTitle:       "Intern",
		ICPMatch:          false,
		ObservedAt:        time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := mem.InsertSignal(ctx, signalstore.Signal{
		CampaignID:        campaign,
		SignalKind:        signalstore.KindHiring,
		PersonLinkedInURL: "https://linkedin.com/in/hire",
		PersonName:        "Hiring Mgr",
		PersonTitle:       "Head of Sales",
		CompanyName:       "Beta",
		ICPMatch:          true,
		ObservedAt:        time.Now().Add(-time.Second),
	}); err != nil {
		t.Fatal(err)
	}

	p := voyager.New(mem, voyager.WithCampaignID(campaign))
	if caps := p.Capabilities(); len(caps) == 0 {
		t.Fatal("expected capabilities when store is set")
	}

	res, err := p.Fetch(ctx, provider.FetchRequest{
		Capability: provider.FindLinkedInSignals,
		ICP:        provider.ICP{MaxPeople: 50},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.People) != 2 {
		t.Fatalf("want 2 people (icp_match only), got %d: %+v", len(res.People), names(res.People))
	}
	// Priority: hiring (#2 intent) before competitor engagement (#3).
	if res.People[0].FullName != "Hiring Mgr" {
		t.Fatalf("want Hiring Mgr first by priority, got %s", res.People[0].FullName)
	}
	if len(res.People[0].Signals) == 0 || res.People[0].Signals[0].Kind != provider.SignalHiring {
		t.Fatalf("want SignalHiring on hiring lead, got %+v", res.People[0].Signals)
	}
	// Alice (competitor engagement) still present with post signal.
	var aliceOK bool
	for _, pe := range res.People {
		if pe.FullName == "Alice Matched" {
			aliceOK = true
			if len(pe.Signals) == 0 || pe.Signals[0].Kind != provider.SignalPost {
				t.Fatalf("want SignalPost on competitor engagement, got %+v", pe.Signals)
			}
		}
	}
	if !aliceOK {
		t.Fatal("Alice Matched missing from ICP-matched fetch")
	}

	// Hiring capability should only return hiring/job_change kinds.
	hire, err := p.Fetch(ctx, provider.FetchRequest{
		Capability: provider.FindHiringSignals,
		ICP:        provider.ICP{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(hire.People) != 1 || hire.People[0].FullName != "Hiring Mgr" {
		t.Fatalf("hiring filter failed: %+v", names(hire.People))
	}
}

func TestFetchNoLiveLinkedInRequired(t *testing.T) {
	// Empty cookies / no HTTP client — Fetch still works from store.
	mem := signalstore.NewMemory()
	ctx := context.Background()
	_, _ = mem.InsertSignal(ctx, signalstore.Signal{
		CampaignID: "c", SignalKind: signalstore.KindPainPost,
		PersonLinkedInURL: "https://linkedin.com/in/x", PersonName: "X",
		ICPMatch: true,
	})
	p := voyager.New(mem, voyager.WithCampaignID("c"), voyager.WithAccountsConfigured(false))
	res, err := p.Fetch(ctx, provider.FetchRequest{Capability: provider.SearchPeople})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.People) != 1 {
		t.Fatalf("got %d people", len(res.People))
	}
}

func TestInertWithoutStore(t *testing.T) {
	p := voyager.New(nil)
	if len(p.Capabilities()) != 0 {
		t.Fatal("expected inert capabilities")
	}
	_, err := p.Fetch(context.Background(), provider.FetchRequest{Capability: provider.FindLinkedInSignals})
	if err == nil {
		t.Fatal("expected error without store")
	}
}

func names(people []provider.Person) []string {
	out := make([]string, len(people))
	for i, p := range people {
		out[i] = p.FullName
	}
	return out
}
