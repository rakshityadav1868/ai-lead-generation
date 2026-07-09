package discovery

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

var GlobalRateLimitManager interface{}

type MetricsTracker struct {
	mu sync.Mutex

	// Core discovery metrics
	TotalStart         time.Time
	TotalEnd           time.Time
	PlannerQueries     int
	ExpandedQueries    int
	CompaniesFound     int
	PostsFound         int
	CompaniesParsed    int
	CompaniesQualified int
	DiscoveryGraphSize int

	// Detailed pipeline metrics
	PagesCrawled     int64         // total search result pages fetched
	SearchCount      int64         // total search queries executed
	TotalSearchTime  time.Duration // cumulative search latency
	DuplicatesAvoided int64        // URLs deduped before collection
}

var GlobalTracker = &MetricsTracker{
	TotalStart: time.Now(),
}

// RecordPlanner records time spent in the planner phase.
func (m *MetricsTracker) RecordPlanner(d time.Duration) {}

// AddSearch records one completed search query.
func (m *MetricsTracker) AddSearch(d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	atomic.AddInt64(&m.SearchCount, 1)
	m.TotalSearchTime += d
}

// IncrementPagesCrawled counts one result page fetched.
func (m *MetricsTracker) IncrementPagesCrawled() {
	atomic.AddInt64(&m.PagesCrawled, 1)
}

// IncrementDuplicateAvoided counts one URL that was de-duped before collection.
func (m *MetricsTracker) IncrementDuplicateAvoided() {
	atomic.AddInt64(&m.DuplicatesAvoided, 1)
}

// AddCollect, AddNavigation, AddWaiting, AddParse, AddMerge — stubs kept for compatibility
func (m *MetricsTracker) AddCollect(d time.Duration)        {}
func (m *MetricsTracker) AddNavigation(d time.Duration)     {}
func (m *MetricsTracker) AddWaiting(d time.Duration)        {}
func (m *MetricsTracker) AddParse(d time.Duration)          {}
func (m *MetricsTracker) AddMerge(d time.Duration)          {}
func (m *MetricsTracker) AddSignalExtract(d time.Duration)  {}
func (m *MetricsTracker) AddQualify(d time.Duration)        {}
func (m *MetricsTracker) AddQueueWait(d time.Duration)      {}
func (m *MetricsTracker) AddCacheHit()                      {}
func (m *MetricsTracker) AddCacheMiss()                     {}
func (m *MetricsTracker) AddDuplicateAvoided()              { m.IncrementDuplicateAvoided() }
func (m *MetricsTracker) IncrementActivePages()             {}
func (m *MetricsTracker) DecrementActivePages()             {}
func (m *MetricsTracker) IncrementActiveTabs()              {}
func (m *MetricsTracker) DecrementActiveTabs(d time.Duration) {}
func (m *MetricsTracker) AddWorkerActiveTime(d time.Duration) {}
func (m *MetricsTracker) AddJobCompleted(jobType string)    {}
func (m *MetricsTracker) AddHTMLCacheHit()                  {}
func (m *MetricsTracker) AddHTMLCacheMiss()                 {}
func (m *MetricsTracker) AddSearchCacheHit()                {}
func (m *MetricsTracker) AddSearchCacheMiss()               {}
func (m *MetricsTracker) RecordBrowserRestart()             {}
func (m *MetricsTracker) RecordTabCrash()                   {}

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

	pages := atomic.LoadInt64(&m.PagesCrawled)
	searches := atomic.LoadInt64(&m.SearchCount)
	dups := atomic.LoadInt64(&m.DuplicatesAvoided)
	avgSearchLatency := time.Duration(0)
	if searches > 0 {
		avgSearchLatency = m.TotalSearchTime / time.Duration(searches)
	}

	fmt.Println()
	fmt.Println("──────────────────────────────────────────────────────")
	fmt.Println("  Discovery Summary")
	fmt.Println("──────────────────────────────────────────────────────")
	fmt.Printf("  Planner Queries:      %d\n", m.PlannerQueries)
	fmt.Printf("  Expanded Queries:     %d\n", m.ExpandedQueries)
	fmt.Printf("  Search Queries Run:   %d\n", searches)
	fmt.Printf("  Pages Crawled:        %d\n", pages)
	fmt.Printf("  Avg Search Latency:   %s\n", avgSearchLatency.Round(time.Millisecond))
	fmt.Printf("  Companies Found:      %d\n", m.CompaniesFound)
	fmt.Printf("  Duplicates Avoided:   %d\n", dups)
	fmt.Printf("  Posts Found:          %d\n", m.PostsFound)
	fmt.Printf("  Companies Parsed:     %d\n", m.CompaniesParsed)
	fmt.Printf("  Companies Qualified:  %d\n", m.CompaniesQualified)
	fmt.Printf("  Discovery Graph Size: %d\n", m.DiscoveryGraphSize)
	fmt.Printf("  Total Duration:       %s\n", duration.Round(time.Millisecond))
	fmt.Println("──────────────────────────────────────────────────────")
	fmt.Println()
}

// computeConfidenceStats computes per-tier confidence counts and average for all
// candidate company nodes in the output graph.
func (e *Engine) computeConfidenceStats(g *graph.KnowledgeGraph) (high, medium, low int, avg float64) {
	if g == nil {
		return
	}
	var total int64
	var count int
	for _, node := range g.Nodes {
		if node.Type == graph.NodeTypeCandidateCompany {
			c := node.Confidence
			total += int64(c)
			count++
			switch {
			case c >= 80:
				high++
			case c >= 50:
				medium++
			default:
				low++
			}
		}
	}
	if count > 0 {
		avg = float64(total) / float64(count)
	}
	return
}

