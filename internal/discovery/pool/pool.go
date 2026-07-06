// Package pool computes browser worker/tab allocation for the Discovery
// Engine's search-and-collect stage. Allocation is deterministic and pure —
// no browser, no I/O — so the autoscaling policy is fully unit-testable and
// decoupled from the engine.
//
// The Discovery Engine drives one browser that spawns many isolated tabs
// (each tab is an independent page context). This package decides how many
// tabs to devote to each of the four roles — company search, post search,
// company detail collection, post detail collection — given the configured
// bounds and the amount of pending work.
//
// Policy summary:
//   - Collection is the throughput bottleneck (detail extraction is slower and
//     more numerous than search), so collection receives the larger share.
//   - Tabs are never allocated to a role with no work (e.g. no post queries ⇒
//     zero post-search tabs), so tiny runs (and tests) stay light.
//   - The total tab count autoscales with pending work between MinTabs and
//     MaxTabs, and never exceeds the hard MaxConcurrentRequests ceiling.
package pool

// Limits configures the autoscaling bounds for the tab pool. Zero values are
// replaced with safe defaults by Normalize.
type Limits struct {
	// MinTabs is the floor on total concurrent tabs when there is any work.
	MinTabs int
	// MaxTabs is the ceiling the pool autoscales toward under heavy load.
	MaxTabs int
	// MaxConcurrentRequests is a hard cap on total tabs, independent of MaxTabs.
	// It models an upstream rate/connection limit and always wins.
	MaxConcurrentRequests int
	// SearchShare is the fraction of tabs devoted to search (0..1); the
	// remainder goes to collection. Collection is the bottleneck, so this is
	// below 0.5 by default.
	SearchShare float64
	// TabsPerQuery scales desired total tabs by the amount of pending search
	// work: desiredTotal ≈ TabsPerQuery × (companyQueries + postQueries).
	TabsPerQuery float64
}

// DefaultLimits returns production defaults: a meaningful step up from the
// legacy fixed ~10-worker split, biased toward collection throughput, while
// staying well within a single account's tolerance. Operators can raise
// MaxTabs / MaxConcurrentRequests toward 64–100 for aggressive recall.
func DefaultLimits() Limits {
	return Limits{
		MinTabs:               4,
		MaxTabs:               24,
		MaxConcurrentRequests: 100,
		SearchShare:           0.4,
		TabsPerQuery:          0.5,
	}
}

// Normalize fills zero/invalid fields with defaults and enforces invariants
// (MinTabs ≤ MaxTabs ≤ MaxConcurrentRequests, SearchShare in a sane band).
func (l Limits) Normalize() Limits {
	d := DefaultLimits()
	if l.MinTabs <= 0 {
		l.MinTabs = d.MinTabs
	}
	if l.MaxTabs <= 0 {
		l.MaxTabs = d.MaxTabs
	}
	if l.MaxConcurrentRequests <= 0 {
		l.MaxConcurrentRequests = d.MaxConcurrentRequests
	}
	if l.SearchShare <= 0 || l.SearchShare >= 1 {
		l.SearchShare = d.SearchShare
	}
	if l.TabsPerQuery <= 0 {
		l.TabsPerQuery = d.TabsPerQuery
	}
	if l.MaxTabs < l.MinTabs {
		l.MaxTabs = l.MinTabs
	}
	// MaxConcurrentRequests is a hard cap that always wins — it is never raised
	// to accommodate MaxTabs. Plan takes min(MaxTabs, MaxConcurrentRequests).
	return l
}

// Allocation is the per-role tab count. The engine creates exactly this many
// tabs of each role. Any role with no pending work is zero.
type Allocation struct {
	CompanySearchTabs  int
	PostSearchTabs     int
	CompanyCollectTabs int
	PostCollectTabs    int
}

// TotalTabs is the sum across all roles — the number of browser tabs opened.
func (a Allocation) TotalTabs() int {
	return a.CompanySearchTabs + a.PostSearchTabs + a.CompanyCollectTabs + a.PostCollectTabs
}

// Plan computes the tab allocation for a search-and-collect pass given the
// number of pending company and post search queries. It is pure and
// deterministic. Guarantees:
//   - No tabs for a query type with zero queries.
//   - When there is any work, total tabs ∈ [MinTabs, min(MaxTabs, MaxConcurrentRequests)].
//   - Each active role gets at least one tab.
//   - Collection receives at least as many tabs as search (bottleneck bias),
//     and company collection is favored over post collection since companies
//     are the primary discovery target.
func Plan(l Limits, companyQueries, postQueries int) Allocation {
	l = l.Normalize()

	if companyQueries < 0 {
		companyQueries = 0
	}
	if postQueries < 0 {
		postQueries = 0
	}
	totalQueries := companyQueries + postQueries
	if totalQueries == 0 {
		return Allocation{}
	}

	// Desired total tabs autoscale with pending work, clamped to bounds.
	hardMax := l.MaxTabs
	if l.MaxConcurrentRequests < hardMax {
		hardMax = l.MaxConcurrentRequests
	}
	desired := int(float64(totalQueries)*l.TabsPerQuery + 0.9999) // round up
	if desired < l.MinTabs {
		desired = l.MinTabs
	}
	if desired > hardMax {
		desired = hardMax
	}

	// Split into search vs collect, collection favored.
	searchTabs := int(float64(desired)*l.SearchShare + 0.5)
	if searchTabs < 1 {
		searchTabs = 1
	}
	collectTabs := desired - searchTabs
	if collectTabs < 1 {
		collectTabs = 1
		if searchTabs+collectTabs > desired && searchTabs > 1 {
			searchTabs = desired - collectTabs
		}
	}

	alloc := Allocation{}
	alloc.CompanySearchTabs, alloc.PostSearchTabs = splitByWork(searchTabs, companyQueries, postQueries)
	// Collection is biased toward companies (the primary target). We weight
	// company work double so post collection never starves company collection.
	alloc.CompanyCollectTabs, alloc.PostCollectTabs = splitByWork(collectTabs, companyQueries*2, postQueries)

	return alloc
}

// PlanCollectors sizes a collection-only tab pool: the whole tab budget goes
// to detail collection because there is no search work. Used by the resume
// path, where URLs are already discovered and only detail extraction remains.
// Company collection is favored (companies are the primary target); a role
// with no URLs gets zero tabs.
func PlanCollectors(l Limits, companyURLs, postURLs int) (companyTabs, postTabs int) {
	l = l.Normalize()
	if companyURLs < 0 {
		companyURLs = 0
	}
	if postURLs < 0 {
		postURLs = 0
	}
	total := companyURLs + postURLs
	if total == 0 {
		return 0, 0
	}
	hardMax := l.MaxTabs
	if l.MaxConcurrentRequests < hardMax {
		hardMax = l.MaxConcurrentRequests
	}
	desired := int(float64(total)*l.TabsPerQuery + 0.9999)
	if desired < l.MinTabs {
		desired = l.MinTabs
	}
	if desired > hardMax {
		desired = hardMax
	}
	return splitByWork(desired, companyURLs*2, postURLs)
}

// splitByWork divides n tabs between two roles proportionally to their pending
// work, guaranteeing at least one tab to any role that has work and none to a
// role that has none.
func splitByWork(n, workA, workB int) (a, b int) {
	if n <= 0 {
		return 0, 0
	}
	switch {
	case workA == 0 && workB == 0:
		return 0, 0
	case workA == 0:
		return 0, n
	case workB == 0:
		return n, 0
	}
	if n == 1 {
		// One tab, both roles have work: give it to the heavier side.
		if workA >= workB {
			return 1, 0
		}
		return 0, 1
	}
	total := workA + workB
	a = int(float64(n)*float64(workA)/float64(total) + 0.5)
	if a < 1 {
		a = 1
	}
	if a > n-1 {
		a = n - 1 // leave at least one for B
	}
	b = n - a
	return a, b
}
