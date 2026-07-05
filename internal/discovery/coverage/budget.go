package coverage

import (
	"sync"
	"time"
)

type SearchBudgetManager struct {
	mu                  sync.Mutex
	maxQueries          int
	maxPages            int
	maxRuntime          time.Duration
	queriesExecuted     int
	pagesCrawled        int
	pagesSaved          int
	pagesSkipped        int
	startTime           time.Time
	strategy            string
	minPagesPerQuery    int
	maxPagesPerQuery    int
	pagesByCategory     map[string]int
	minCompaniesPerPage float64
}

func NewBudgetManager(
	maxQueries int,
	maxPages int,
	maxRuntime time.Duration,
	strategy string,
	minPages int,
	maxPagesPerQuery int,
	minCompaniesPerPage float64,
) *SearchBudgetManager {
	return &SearchBudgetManager{
		maxQueries:          maxQueries,
		maxPages:            maxPages,
		maxRuntime:          maxRuntime,
		strategy:            strategy,
		minPagesPerQuery:    minPages,
		maxPagesPerQuery:    maxPagesPerQuery,
		minCompaniesPerPage: minCompaniesPerPage,
		startTime:           time.Now(),
		pagesByCategory:     make(map[string]int),
	}
}

func (bm *SearchBudgetManager) AllocateBudget(query string, category string, tracker *QueryPerformanceTracker) int {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	if bm.queriesExecuted >= bm.maxQueries {
		bm.pagesSkipped += bm.maxPagesPerQuery
		return 0
	}
	if time.Since(bm.startTime) >= bm.maxRuntime {
		bm.pagesSkipped += bm.maxPagesPerQuery
		return 0
	}
	if bm.pagesCrawled >= bm.maxPages {
		bm.pagesSkipped += bm.maxPagesPerQuery
		return 0
	}

	bm.queriesExecuted++

	basePages := bm.minPagesPerQuery
	switch bm.strategy {
	case "aggressive":
		basePages = bm.maxPagesPerQuery
	case "coverage-first":
		basePages = (bm.minPagesPerQuery + bm.maxPagesPerQuery) / 2
		if basePages < 3 {
			basePages = 3
		}
	default: // balanced
		basePages = (bm.minPagesPerQuery + bm.maxPagesPerQuery) / 2
	}

	categoryPages := bm.pagesByCategory[category]
	totalCategoryPages := 0
	for _, pages := range bm.pagesByCategory {
		totalCategoryPages += pages
	}

	if totalCategoryPages > 10 {
		share := float64(categoryPages) / float64(totalCategoryPages)
		if share > 0.35 {
			basePages = basePages - 2
			if basePages < bm.minPagesPerQuery {
				basePages = bm.minPagesPerQuery
			}
		}
	}

	if tracker != nil {
		categoryEfficiency := tracker.GetCategoryEfficiency(category)
		if categoryEfficiency >= 0 {
			if categoryEfficiency >= bm.minCompaniesPerPage*2 {
				basePages = basePages + 2
				if basePages > bm.maxPagesPerQuery {
					basePages = bm.maxPagesPerQuery
				}
			} else if categoryEfficiency < bm.minCompaniesPerPage {
				basePages = basePages - 1
				if basePages < bm.minPagesPerQuery {
					basePages = bm.minPagesPerQuery
				}
			}
		}
	}

	remainingPages := bm.maxPages - bm.pagesCrawled
	if basePages > remainingPages {
		basePages = remainingPages
	}
	if basePages < bm.minPagesPerQuery {
		basePages = bm.minPagesPerQuery
	}

	bm.pagesSkipped += (bm.maxPagesPerQuery - basePages)

	return basePages
}

func (bm *SearchBudgetManager) RecordCrawl(category string, pages int) {
	bm.mu.Lock()
	bm.pagesCrawled += pages
	bm.pagesByCategory[category] += pages
	bm.mu.Unlock()
}

func (bm *SearchBudgetManager) RecordPagesSaved(saved int) {
	bm.mu.Lock()
	bm.pagesSaved += saved
	bm.mu.Unlock()
}

func (bm *SearchBudgetManager) GetMetrics() (int, int, int) {
	bm.mu.Lock()
	defer bm.mu.Unlock()
	return bm.queriesExecuted, bm.pagesSkipped, bm.pagesSaved
}

func (bm *SearchBudgetManager) RemainingPages() int {
	bm.mu.Lock()
	defer bm.mu.Unlock()
	rem := bm.maxPages - bm.pagesCrawled
	if rem < 0 {
		return 0
	}
	return rem
}

func (bm *SearchBudgetManager) PagesCrawled() int {
	bm.mu.Lock()
	defer bm.mu.Unlock()
	return bm.pagesCrawled
}
