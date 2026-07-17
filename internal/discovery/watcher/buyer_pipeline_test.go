package watcher_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/voyager"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/watcher"
)

// multiKindStub returns one finding per signal kind for the claimed job's kind.
type multiKindStub struct{}

func (multiKindStub) Poll(ctx context.Context, account *voyager.Account, job signalstore.WatcherJob) ([]watcher.Finding, error) {
	_ = ctx
	_ = account
	byJob := map[string]watcher.Finding{
		signalstore.JobCompetitorPosts: {
			SignalKind:        signalstore.KindCompetitorEngagement,
			PersonName:        "Alice Buyer",
			PersonTitle:       "VP Sales | B2B SaaS",
			PersonLinkedInURL: "https://www.linkedin.com/in/alice-buyer-vp",
			CompanyName:       "Acme Software",
			SourceURL:         "https://www.linkedin.com/feed/update/urn:li:activity:7476000",
			TextSnippet:       "How much does this cost for our sales team?",
		},
		signalstore.JobPainKeywords: {
			SignalKind:        signalstore.KindPainPost,
			PersonName:        "Bob Pain",
			PersonTitle:       "Head of Sales | SaaS",
			PersonLinkedInURL: "https://www.linkedin.com/in/bob-pain-sales",
			CompanyName:       "PipelineCo SaaS",
			SourceURL:         "https://www.linkedin.com/feed/update/urn:li:activity:7476001",
			TextSnippet:       "We cannot find good sales prospecting tools",
		},
		signalstore.JobHiring: {
			SignalKind:        signalstore.KindHiring,
			PersonName:        "Cara Hire",
			PersonTitle:       "CRO at SaaS startup",
			PersonLinkedInURL: "https://www.linkedin.com/in/cara-hire-cro",
			CompanyName:       "ScaleSaaS",
			PersonLocation:    "Austin, Texas",
			TextSnippet:       "We're hiring AEs - building out the AE org",
			SourceURL:         "https://www.linkedin.com/feed/update/urn:li:activity:hire1",
		},
		signalstore.JobJobChange: {
			SignalKind:        signalstore.KindJobChange,
			PersonName:        "Dan Join",
			PersonTitle:       "Sales Director | B2B SaaS",
			PersonLinkedInURL: "https://www.linkedin.com/in/dan-join-sales",
			CompanyName:       "Northstar AI",
			TextSnippet:       "Excited to join Northstar as Sales Director",
			Evidence:          []string{signalstore.EvidenceLinkedInRecentlyChangedJobs},
		},
		signalstore.JobFunding: {
			SignalKind:        signalstore.KindFunding,
			PersonName:        "Eve Raise",
			PersonTitle:       "Head of Growth | SaaS",
			PersonLinkedInURL: "https://www.linkedin.com/in/eve-raise-growth",
			CompanyName:       "Outbounds AI",
			TextSnippet:       "We raised our Series A to scale outbound",
		},
	}
	// Junk that must never promote on competitor job.
	if job.JobKind == signalstore.JobCompetitorPosts {
		staff := watcher.Finding{
			SignalKind:        signalstore.KindCompetitorEngagement,
			PersonName:        "Katie Parkes",
			PersonTitle:       "Director of Social @ Apollo.io",
			PersonLinkedInURL: "https://www.linkedin.com/in/katie-parkes-apollo",
			CompanyName:       "Apollo.io",
			TextSnippet:       "Thanks everyone!",
		}
		return []watcher.Finding{byJob[job.JobKind], staff}, nil
	}
	f, ok := byJob[job.JobKind]
	if !ok {
		return nil, nil
	}
	return []watcher.Finding{f}, nil
}

func TestFiveSignalBuyerPipelinePromotesOnlyRealBuyers(t *testing.T) {
	ctx := context.Background()
	mem := signalstore.NewMemory()
	titles := []string{"VP Sales", "Head of Sales", "CRO", "Sales Director", "Head of Growth"}
	n, err := mem.RegisterCampaignJobs(ctx, "camp-five",
		[]string{"https://www.linkedin.com/company/apolloio"},
		[]string{"sales prospecting tools"},
		titles,
		nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	if n < 5 {
		t.Fatalf("expected >=5 jobs (all signal kinds), got %d", n)
	}

	pool := voyager.NewPool(voyager.WithPoolLimits(voyager.AccountLimits{
		DailyReads: 50, MinGap: time.Nanosecond, MaxGap: time.Nanosecond,
		BurstWindow: time.Hour, BurstCap: 50,
	}))
	pool.Add("u", "cookie")

	w := watcher.New(mem, pool, multiKindStub{}, nil)
	w.RequireAccount = true
	// One account → one job/tick. After claim, job is not due until StaleAfter;
	// use a long stale so job_change does not monopolize every tick.
	w.StaleAfter = time.Hour
	w.JobsPerTick = 1

	// Process all signal kinds (job_change first, then hiring, competitor, pain, funding…).
	for i := 0; i < 12; i++ {
		_, _, err := w.RunOnce(ctx)
		if err != nil {
			t.Fatal(err)
		}
	}

	all, err := mem.ListSignals(ctx, "camp-five", false)
	if err != nil {
		t.Fatal(err)
	}
	matched, err := mem.ListSignals(ctx, "camp-five", true)
	if err != nil {
		t.Fatal(err)
	}

	// Must have ICP match for each of the five kinds.
	need := map[string]bool{
		signalstore.KindCompetitorEngagement: false,
		signalstore.KindPainPost:             false,
		signalstore.KindHiring:               false,
		signalstore.KindJobChange:            false,
		signalstore.KindFunding:              false,
	}
	for _, s := range matched {
		if s.ICPMatch && strings.Contains(s.PersonLinkedInURL, "/in/") {
			need[s.SignalKind] = true
		}
		// Staff never matched
		if strings.Contains(strings.ToLower(s.PersonName), "katie") && s.ICPMatch {
			t.Fatal("competitor staff must not be icp_match")
		}
	}
	for kind, ok := range need {
		if !ok {
			t.Fatalf("missing ICP buyer for signal kind %s (matched=%d all=%d)", kind, len(matched), len(all))
		}
	}
	// At least one non-match audit row for staff if inserted
	staffSeen := false
	for _, s := range all {
		if strings.Contains(strings.ToLower(s.PersonName), "katie") {
			staffSeen = true
			if s.ICPMatch {
				t.Fatal("katie staff icp_match")
			}
		}
	}
	if !staffSeen {
		t.Log("staff finding may have been dropped before insert - ok if EvaluateBuyer rejects before insert? Actually we still insert with match=false")
	}
}
