package discovery

import (
	"fmt"
	"sync"
	"time"
)

type MetricsTracker struct {
	mu sync.Mutex

	// Phase Start/End Timestamps
	TotalStart time.Time
	TotalEnd   time.Time

	PlannerStart time.Time
	PlannerEnd   time.Time

	ExpansionStart time.Time
	ExpansionEnd   time.Time

	GraphBuildStart time.Time
	GraphBuildEnd   time.Time

	SavingStart time.Time
	SavingEnd   time.Time

	// Cumulative Stage Active Times
	SearchActiveTime time.Duration
	SearchCount      int

	CollectActiveTime time.Duration
	CollectCount      int

	// Browser Operations
	BrowserStartupTime time.Duration
	NavigationTime     time.Duration
	NavigationCount    int
	WaitingTime        time.Duration // Time spent in WaitVisible
	WaitingCount       int

	// CPU & LLM Operations
	ParseTime          time.Duration
	ParseCount         int
	MergeTime          time.Duration
	MergeCount         int
	SignalExtractTime  time.Duration
	SignalExtractCount int
	QualifyTime        time.Duration
	QualifyCount       int

	// Queue & Cache stats
	QueueWaitTime     time.Duration
	QueueWaitCount    int
	CacheHits         int
	CacheMisses       int
	DuplicatesAvoided int

	// Concurrency
	PeakConcurrentPages int
	activePages         int
}

var GlobalTracker = &MetricsTracker{
	TotalStart: time.Now(),
}

func (m *MetricsTracker) RecordPlanner(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	// helper method
}

func (m *MetricsTracker) AddSearch(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.SearchActiveTime += d
	m.SearchCount++
}

func (m *MetricsTracker) AddCollect(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.CollectActiveTime += d
	m.CollectCount++
}

func (m *MetricsTracker) AddNavigation(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.NavigationTime += d
	m.NavigationCount++
}

func (m *MetricsTracker) AddWaiting(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.WaitingTime += d
	m.WaitingCount++
}

func (m *MetricsTracker) AddParse(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ParseTime += d
	m.ParseCount++
}

func (m *MetricsTracker) AddMerge(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.MergeTime += d
	m.MergeCount++
}

func (m *MetricsTracker) AddSignalExtract(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.SignalExtractTime += d
	m.SignalExtractCount++
}

func (m *MetricsTracker) AddQualify(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.QualifyTime += d
	m.QualifyCount++
}

func (m *MetricsTracker) AddQueueWait(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.QueueWaitTime += d
	m.QueueWaitCount++
}

func (m *MetricsTracker) AddCacheHit() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.CacheHits++
}

func (m *MetricsTracker) AddCacheMiss() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.CacheMisses++
}

func (m *MetricsTracker) AddDuplicateAvoided() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.DuplicatesAvoided++
}

func (m *MetricsTracker) IncrementActivePages() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.activePages++
	if m.activePages > m.PeakConcurrentPages {
		m.PeakConcurrentPages = m.activePages
	}
}

func (m *MetricsTracker) DecrementActivePages() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.activePages--
	if m.activePages < 0 {
		m.activePages = 0
	}
}

func (m *MetricsTracker) PrintReport(configuredWorkers int) {
	m.mu.Lock()
	defer m.mu.Unlock()

	totalRuntime := time.Since(m.TotalStart)
	if !m.TotalEnd.IsZero() {
		totalRuntime = m.TotalEnd.Sub(m.TotalStart)
	}

	plannerTime := m.PlannerEnd.Sub(m.PlannerStart)
	if m.PlannerStart.IsZero() {
		plannerTime = 0
	}

	expansionTime := m.ExpansionEnd.Sub(m.ExpansionStart)
	if m.ExpansionStart.IsZero() {
		expansionTime = 0
	}

	graphBuildTime := m.GraphBuildEnd.Sub(m.GraphBuildStart)
	if m.GraphBuildStart.IsZero() {
		graphBuildTime = 0
	}

	savingTime := m.SavingEnd.Sub(m.SavingStart)
	if m.SavingStart.IsZero() {
		savingTime = 0
	}

	avgNavigation := time.Duration(0)
	if m.NavigationCount > 0 {
		avgNavigation = m.NavigationTime / time.Duration(m.NavigationCount)
	}

	avgParse := time.Duration(0)
	if m.ParseCount > 0 {
		avgParse = m.ParseTime / time.Duration(m.ParseCount)
	}

	avgMerge := time.Duration(0)
	if m.MergeCount > 0 {
		avgMerge = m.MergeTime / time.Duration(m.MergeCount)
	}

	avgQueueWait := time.Duration(0)
	if m.QueueWaitCount > 0 {
		avgQueueWait = m.QueueWaitTime / time.Duration(m.QueueWaitCount)
	}

	cacheHitRate := 0.0
	totalCacheQueries := m.CacheHits + m.CacheMisses
	if totalCacheQueries > 0 {
		cacheHitRate = float64(m.CacheHits) / float64(totalCacheQueries) * 100.0
	}

	fmt.Println()
	fmt.Println("======================================================")
	fmt.Println(" Performance Summary")
	fmt.Println("======================================================")
	fmt.Printf("Total Runtime:             %s\n", totalRuntime.Round(time.Millisecond))
	fmt.Printf("Planner Stage:             %s\n", plannerTime.Round(time.Millisecond))
	fmt.Printf("Query Expansion:           %s\n", expansionTime.Round(time.Millisecond))
	fmt.Printf("Search Cumulative:         %s (%d searches)\n", m.SearchActiveTime.Round(time.Millisecond), m.SearchCount)
	fmt.Printf("Collection Cumulative:     %s (%d pages collected)\n", m.CollectActiveTime.Round(time.Millisecond), m.CollectCount)
	fmt.Printf("Browser Startup:           %s\n", m.BrowserStartupTime.Round(time.Millisecond))
	fmt.Printf("Graph Build Stage:         %s\n", graphBuildTime.Round(time.Millisecond))
	fmt.Printf("Saving Stage:              %s\n", savingTime.Round(time.Millisecond))
	fmt.Println("------------------------------------------------------")
	fmt.Printf("Workers Configured:        %d\n", configuredWorkers)
	fmt.Printf("Peak Concurrent Pages:     %d\n", m.PeakConcurrentPages)
	fmt.Printf("Average Queue Wait:        %s\n", avgQueueWait.Round(time.Microsecond))
	fmt.Printf("Average Navigation:        %s\n", avgNavigation.Round(time.Millisecond))
	fmt.Printf("Average Parse:             %s\n", avgParse.Round(time.Microsecond))
	fmt.Printf("Average Merge:             %s\n", avgMerge.Round(time.Microsecond))
	fmt.Printf("Browser Selector Waiting:   %s (%d waits)\n", m.WaitingTime.Round(time.Millisecond), m.WaitingCount)
	fmt.Printf("Signal Extraction:         %s (%d companies)\n", m.SignalExtractTime.Round(time.Millisecond), m.SignalExtractCount)
	fmt.Printf("Qualification:             %s (%d companies)\n", m.QualifyTime.Round(time.Millisecond), m.QualifyCount)
	fmt.Printf("Cache Hit Rate:            %.1f%% (%d hits / %d misses)\n", cacheHitRate, m.CacheHits, m.CacheMisses)
	fmt.Printf("Duplicates Avoided:        %d\n", m.DuplicatesAvoided)
	fmt.Println("======================================================")
	fmt.Println()
}
