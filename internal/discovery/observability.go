package discovery

import (
	"fmt"
	"sync"
	"time"
)

var GlobalRateLimitManager interface{}

type MetricsTracker struct {
	mu sync.Mutex

	// Metrics to be printed in Summary
	TotalStart         time.Time
	TotalEnd           time.Time
	PlannerQueries     int
	ExpandedQueries    int
	CompaniesFound     int
	PostsFound         int
	CompaniesParsed    int
	CompaniesQualified int
	DiscoveryGraphSize int
}

var GlobalTracker = &MetricsTracker{
	TotalStart: time.Now(),
}

// Stubs for backward compatibility
func (m *MetricsTracker) RecordPlanner(d time.Duration) {}
func (m *MetricsTracker) AddSearch(d time.Duration) {}
func (m *MetricsTracker) AddCollect(d time.Duration) {}
func (m *MetricsTracker) AddNavigation(d time.Duration) {}
func (m *MetricsTracker) AddWaiting(d time.Duration) {}
func (m *MetricsTracker) AddParse(d time.Duration) {}
func (m *MetricsTracker) AddMerge(d time.Duration) {}
func (m *MetricsTracker) AddSignalExtract(d time.Duration) {}
func (m *MetricsTracker) AddQualify(d time.Duration) {}
func (m *MetricsTracker) AddQueueWait(d time.Duration) {}
func (m *MetricsTracker) AddCacheHit() {}
func (m *MetricsTracker) AddCacheMiss() {}
func (m *MetricsTracker) AddDuplicateAvoided() {}
func (m *MetricsTracker) IncrementActivePages() {}
func (m *MetricsTracker) DecrementActivePages() {}
func (m *MetricsTracker) IncrementActiveTabs() {}
func (m *MetricsTracker) DecrementActiveTabs(d time.Duration) {}
func (m *MetricsTracker) AddWorkerActiveTime(d time.Duration) {}
func (m *MetricsTracker) AddJobCompleted(jobType string) {}
func (m *MetricsTracker) AddHTMLCacheHit() {}
func (m *MetricsTracker) AddHTMLCacheMiss() {}
func (m *MetricsTracker) AddSearchCacheHit() {}
func (m *MetricsTracker) AddSearchCacheMiss() {}
func (m *MetricsTracker) RecordBrowserRestart() {}
func (m *MetricsTracker) RecordTabCrash() {}

type WorkerStats struct {
	ID            int
	JobsCompleted int
	ActiveTime    time.Duration
	TotalTime     time.Duration
}

func (m *MetricsTracker) PrintReport(configuredWorkers int, stats []WorkerStats) {
	m.mu.Lock()
	defer m.mu.Unlock()

	duration := time.Since(m.TotalStart)
	if !m.TotalEnd.IsZero() {
		duration = m.TotalEnd.Sub(m.TotalStart)
	}

	fmt.Println()
	fmt.Println("──────────────────────────────────────────────────────")
	fmt.Println("  Discovery Summary")
	fmt.Println("──────────────────────────────────────────────────────")
	fmt.Printf("  Planner Queries:      %d\n", m.PlannerQueries)
	fmt.Printf("  Expanded Queries:     %d\n", m.ExpandedQueries)
	fmt.Printf("  Companies Found:      %d\n", m.CompaniesFound)
	fmt.Printf("  Posts Found:          %d\n", m.PostsFound)
	fmt.Printf("  Companies Parsed:     %d\n", m.CompaniesParsed)
	fmt.Printf("  Companies Qualified:  %d\n", m.CompaniesQualified)
	fmt.Printf("  Discovery Graph Size: %d\n", m.DiscoveryGraphSize)
	fmt.Printf("  Total Duration:       %s\n", duration.Round(time.Millisecond))
	fmt.Println("──────────────────────────────────────────────────────")
	fmt.Println()
}
