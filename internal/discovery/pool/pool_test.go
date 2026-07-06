package pool

import "testing"

func TestPlanNoWork(t *testing.T) {
	a := Plan(DefaultLimits(), 0, 0)
	if a.TotalTabs() != 0 {
		t.Errorf("no queries should allocate 0 tabs, got %+v", a)
	}
}

func TestPlanZeroRoleGetsZeroTabs(t *testing.T) {
	// No post queries → no post tabs of either kind.
	a := Plan(DefaultLimits(), 20, 0)
	if a.PostSearchTabs != 0 || a.PostCollectTabs != 0 {
		t.Errorf("no post queries must yield 0 post tabs, got %+v", a)
	}
	if a.CompanySearchTabs < 1 || a.CompanyCollectTabs < 1 {
		t.Errorf("company work must get search+collect tabs, got %+v", a)
	}

	// No company queries → no company tabs.
	b := Plan(DefaultLimits(), 0, 15)
	if b.CompanySearchTabs != 0 || b.CompanyCollectTabs != 0 {
		t.Errorf("no company queries must yield 0 company tabs, got %+v", b)
	}
	if b.PostSearchTabs < 1 || b.PostCollectTabs < 1 {
		t.Errorf("post work must get search+collect tabs, got %+v", b)
	}
}

func TestPlanRespectsBounds(t *testing.T) {
	l := Limits{MinTabs: 4, MaxTabs: 24, MaxConcurrentRequests: 100, SearchShare: 0.4, TabsPerQuery: 0.5}

	// Tiny work clamps up to MinTabs.
	small := Plan(l, 1, 1)
	if small.TotalTabs() < l.MinTabs {
		t.Errorf("total %d below MinTabs %d", small.TotalTabs(), l.MinTabs)
	}

	// Huge work clamps down to MaxTabs.
	big := Plan(l, 500, 500)
	if big.TotalTabs() > l.MaxTabs {
		t.Errorf("total %d exceeds MaxTabs %d", big.TotalTabs(), l.MaxTabs)
	}
}

func TestPlanHardCeilingWins(t *testing.T) {
	// MaxConcurrentRequests below MaxTabs must cap the total.
	l := Limits{MinTabs: 4, MaxTabs: 80, MaxConcurrentRequests: 12, SearchShare: 0.4, TabsPerQuery: 1.0}
	a := Plan(l, 200, 200)
	if a.TotalTabs() > 12 {
		t.Errorf("total %d exceeds hard ceiling 12: %+v", a.TotalTabs(), a)
	}
}

func TestPlanCollectionFavored(t *testing.T) {
	l := Limits{MinTabs: 8, MaxTabs: 40, MaxConcurrentRequests: 100, SearchShare: 0.4, TabsPerQuery: 1.0}
	a := Plan(l, 30, 30)
	searchTotal := a.CompanySearchTabs + a.PostSearchTabs
	collectTotal := a.CompanyCollectTabs + a.PostCollectTabs
	if collectTotal < searchTotal {
		t.Errorf("collection (%d) should get at least as many tabs as search (%d): %+v",
			collectTotal, searchTotal, a)
	}
}

func TestPlanCompanyCollectionFavoredOverPosts(t *testing.T) {
	l := DefaultLimits()
	l.MaxTabs = 40
	l.TabsPerQuery = 1.0
	// Equal query counts, but company collection should be favored.
	a := Plan(l, 20, 20)
	if a.CompanyCollectTabs < a.PostCollectTabs {
		t.Errorf("company collection (%d) should be >= post collection (%d): %+v",
			a.CompanyCollectTabs, a.PostCollectTabs, a)
	}
}

func TestPlanEveryActiveRoleGetsATab(t *testing.T) {
	// Enough total tabs that all four roles can be staffed.
	l := Limits{MinTabs: 8, MaxTabs: 40, MaxConcurrentRequests: 100, SearchShare: 0.4, TabsPerQuery: 1.0}
	a := Plan(l, 10, 10)
	if a.CompanySearchTabs < 1 || a.PostSearchTabs < 1 || a.CompanyCollectTabs < 1 || a.PostCollectTabs < 1 {
		t.Errorf("all four roles have work and should each get >=1 tab: %+v", a)
	}
}

func TestNormalizeFixesInvertedBounds(t *testing.T) {
	l := Limits{MinTabs: 30, MaxTabs: 10, MaxConcurrentRequests: 50}.Normalize()
	if l.MaxTabs < l.MinTabs {
		t.Errorf("MaxTabs should be raised to >= MinTabs, got %+v", l)
	}
}

func TestNormalizeDoesNotRaiseHardCeiling(t *testing.T) {
	// The hard ceiling must be preserved even below MaxTabs — it is the cap.
	l := Limits{MinTabs: 4, MaxTabs: 80, MaxConcurrentRequests: 10}.Normalize()
	if l.MaxConcurrentRequests != 10 {
		t.Errorf("hard ceiling must not be raised, got %d", l.MaxConcurrentRequests)
	}
}

func TestPlanCollectorsBoundsAndZero(t *testing.T) {
	l := DefaultLimits()

	if c, p := PlanCollectors(l, 0, 0); c != 0 || p != 0 {
		t.Errorf("no URLs → 0 collectors, got %d/%d", c, p)
	}
	// Company-only URLs get all collectors on the company side.
	if c, p := PlanCollectors(l, 50, 0); c < 1 || p != 0 {
		t.Errorf("company-only URLs should staff only company collectors, got %d/%d", c, p)
	}
	// Heavy load clamps to bounds.
	c, p := PlanCollectors(l, 1000, 1000)
	if c+p > l.MaxTabs {
		t.Errorf("collectors %d exceed MaxTabs %d", c+p, l.MaxTabs)
	}
	if c < p {
		t.Errorf("company collection should be favored, got company=%d post=%d", c, p)
	}
}

func TestPlanCollectorsHardCeiling(t *testing.T) {
	l := Limits{MinTabs: 4, MaxTabs: 80, MaxConcurrentRequests: 10, TabsPerQuery: 1.0}
	c, p := PlanCollectors(l, 500, 500)
	if c+p > 10 {
		t.Errorf("collectors %d exceed hard ceiling 10", c+p)
	}
}

func TestPlanDeterministic(t *testing.T) {
	l := DefaultLimits()
	first := Plan(l, 17, 9)
	for i := 0; i < 50; i++ {
		if Plan(l, 17, 9) != first {
			t.Fatal("Plan must be deterministic for identical inputs")
		}
	}
}
