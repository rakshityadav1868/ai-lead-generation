package discovery

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/collector"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/navigator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/post"
	lsearch "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type jobType string

const (
	jobCollectCompany jobType = "collect_company" // Priority 1
	jobCollectPost    jobType = "collect_post"    // Priority 2
	jobSearchMention  jobType = "search_mention"   // Priority 3
	jobSearchCompany  jobType = "search_company"   // Priority 4
	jobSearchPost     jobType = "search_post"      // Priority 4
)

type workerJob struct {
	Type            jobType
	Query           string
	URL             string
	SearchType      types.SearchType
	PageNum         int
	ParentQuery     string
	ExpansionType   string
	PlannerCategory string
	SourceQuery     string
	
	// Pending Post Evidences to attach when candidate is parsed
	PendingPostEvidences []types.PostEvidence

	// Observability
	SubmittedAt     time.Time
	
	// Trackers & Collectors
	tracker         *BatchTracker
	collector       *BatchCollector
	resultChan      chan jobResult
}

type jobResult struct {
	Discovered  []types.DiscoveredURL
	Pages       []types.RawPage
	Company     *types.RawPage
	MentionURL  string
	Err         error
}

type parseJob struct {
	URL             string
	HTML            string
	Type            string // "company" or "post"
	SourceQuery     string
	ParentQuery     string
	ExpansionType   string
	PlannerCategory string
	FetchedAt       time.Time
	
	// Evidences to attach
	PendingPostEvidences []types.PostEvidence

	tracker         *BatchTracker
	collector       *BatchCollector
}

type mergeJob struct {
	Candidate merge.CandidateCompany
	tracker   *BatchTracker
	collector *BatchCollector
}

// BatchTracker coordinates job completion across browser, parse, and merge stages
type BatchTracker struct {
	mu           sync.Mutex
	pendingTasks int
	doneChan     chan struct{}
	once         sync.Once
}

func NewBatchTracker() *BatchTracker {
	return &BatchTracker{
		doneChan: make(chan struct{}),
	}
}

func (bt *BatchTracker) Add(n int) {
	if n <= 0 {
		return
	}
	bt.mu.Lock()
	defer bt.mu.Unlock()
	bt.pendingTasks += n
}

func (bt *BatchTracker) Done() {
	bt.mu.Lock()
	defer bt.mu.Unlock()
	bt.pendingTasks--
	if bt.pendingTasks <= 0 {
		bt.once.Do(func() {
			close(bt.doneChan)
		})
	}
}

func (bt *BatchTracker) Wait() {
	<-bt.doneChan
}

// BatchCollector aggregates final results thread-safely
type BatchCollector struct {
	mu             sync.Mutex
	discoveredURLs []types.DiscoveredURL
	rawPages       []types.RawPage
	candidates     []merge.CandidateCompany
}

func (bc *BatchCollector) AddDiscovered(u types.DiscoveredURL) {
	bc.mu.Lock()
	defer bc.mu.Unlock()
	bc.discoveredURLs = append(bc.discoveredURLs, u)
}

func (bc *BatchCollector) AddPage(p types.RawPage) {
	bc.mu.Lock()
	defer bc.mu.Unlock()
	bc.rawPages = append(bc.rawPages, p)
}

func (bc *BatchCollector) AddCandidate(c merge.CandidateCompany) {
	bc.mu.Lock()
	defer bc.mu.Unlock()
	bc.candidates = append(bc.candidates, c)
}

// PriorityQueue implementation using slice-based queues and cond var
type PriorityQueue struct {
	mu     sync.Mutex
	cond   *sync.Cond
	jobs   [5][]workerJob
	closed bool
}

func NewPriorityQueue() *PriorityQueue {
	pq := &PriorityQueue{}
	pq.cond = sync.NewCond(&pq.mu)
	return pq
}

func (pq *PriorityQueue) Push(job workerJob) {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	if pq.closed {
		return
	}
	priority := 4
	switch job.Type {
	case jobCollectCompany:
		priority = 1
	case jobCollectPost:
		priority = 2
	case jobSearchMention:
		priority = 3
	}
	pq.jobs[priority] = append(pq.jobs[priority], job)
	pq.cond.Signal()
}

func (pq *PriorityQueue) Pop() (workerJob, bool) {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	for {
		if pq.closed && pq.empty() {
			return workerJob{}, false
		}
		for p := 1; p <= 4; p++ {
			if len(pq.jobs[p]) > 0 {
				job := pq.jobs[p][0]
				pq.jobs[p] = pq.jobs[p][1:]
				return job, true
			}
		}
		if pq.closed {
			return workerJob{}, false
		}
		pq.cond.Wait()
	}
}

func (pq *PriorityQueue) empty() bool {
	for p := 1; p <= 4; p++ {
		if len(pq.jobs[p]) > 0 {
			return false
		}
	}
	return true
}

func (pq *PriorityQueue) Close() {
	pq.mu.Lock()
	defer pq.mu.Unlock()
	pq.closed = true
	pq.cond.Broadcast()
}

// Worker represents a browser worker borrowing tabs
type Worker struct {
	id             int
	engine         *Engine
	jobsCompleted  int
	totalActiveTime time.Duration
	totalStartTime time.Time
}

func (w *Worker) start(ctx context.Context, wg *sync.WaitGroup) {
	defer wg.Done()
	w.totalStartTime = time.Now()

	for {
		job, ok := w.engine.jobsQueue.Pop()
		if !ok {
			return
		}

		select {
		case <-ctx.Done():
			return
		default:
		}

		// Record queue wait
		wait := time.Since(job.SubmittedAt)
		w.engine.metricsTracker.AddQueueWait(wait)

		w.process(ctx, job)
	}
}

func (w *Worker) process(ctx context.Context, job workerJob) {
	startActive := time.Now()
	w.jobsCompleted++

	w.engine.metricsTracker.AddJobCompleted(string(job.Type))

	// Borrow a tab from pool
	w.engine.metricsTracker.IncrementActiveTabs()
	tab, err := w.engine.tabPool.Acquire(ctx)
	if err != nil {
		w.engine.metricsTracker.DecrementActiveTabs(0)
		w.engine.logger.Error("Failed to acquire tab from pool", "error", err)
		w.engine.metricsTracker.RecordTabCrash()
		panic(fmt.Sprintf("Catastrophic Browser/Tab Failure: %v", err))
	}

	nav := navigator.New(tab, w.engine.cfg.Search)
	searchEngine := lsearch.New(nav, w.engine.cfg.DebugBrowser)
	compCollector := collector.NewCompanyCollector(nav, w.engine.cfg.DebugBrowser)
	postCollector := collector.NewPostCollector(nav, w.engine.cfg.DebugBrowser)

	var res jobResult
	var collectErr error
	var page *types.RawPage

	switch job.Type {
	case jobSearchCompany:
		allocatedPages := w.engine.budgetManager.AllocateBudget(job.Query, job.PlannerCategory, w.engine.tracker)
		if allocatedPages > 0 {
			w.engine.logger.Info(fmt.Sprintf("Searching LinkedIn Companies (Worker %d)", w.id), "query", job.Query, "allocated_pages", allocatedPages)

			onPageComplete := func(pageNum int, pageResults []types.DiscoveredURL) bool {
				w.engine.budgetManager.RecordCrawl(job.PlannerCategory, 1)

				newCount := 0
				duplicateCount := 0
				for _, r := range pageResults {
					r.ParentQuery = job.ParentQuery
					r.ExpansionType = job.ExpansionType
					r.PlannerCategory = job.PlannerCategory
					r.SourceQuery = job.Query

					isDup := w.engine.isGlobalDuplicate(r.URL)
					if isDup {
						duplicateCount++
					} else {
						newCount++
					}

					if job.collector != nil {
						job.collector.AddDiscovered(r)
					}

					if !isDup {
						// Enqueue Collect Company job
						w.engine.enqueueJob(job.tracker, workerJob{
							Type:            jobCollectCompany,
							URL:             r.URL,
							SourceQuery:     job.Query,
							ParentQuery:     job.ParentQuery,
							ExpansionType:   job.ExpansionType,
							PlannerCategory: job.PlannerCategory,
							tracker:         job.tracker,
							collector:       job.collector,
							SubmittedAt:     time.Now(),
						})
					}
				}

				w.engine.tracker.RecordPage(job.Query, job.PlannerCategory, newCount, duplicateCount, 0)
				totalPageFound := newCount + duplicateCount
				var dupRate float64
				if totalPageFound > 0 {
					dupRate = float64(duplicateCount) / float64(totalPageFound)
				}

				w.engine.logger.Info("Page Crawled",
					"query", job.Query,
					"page", pageNum,
					"new_companies", newCount,
					"duplicate_rate", fmt.Sprintf("%.0f%%", dupRate*100),
					"efficiency", fmt.Sprintf("%.1f companies/page", float64(totalPageFound)))

				if pageNum >= 2 && dupRate >= w.engine.cfg.MaximumDuplicateRate {
					w.engine.logger.Info("Stopping query early: duplicate rate exceeded threshold", "query", job.Query, "dup_rate", dupRate, "max", w.engine.cfg.MaximumDuplicateRate)
					w.engine.budgetManager.RecordPagesSaved(allocatedPages - pageNum)
					return false
				}
				if w.engine.budgetManager.RemainingPages() <= 0 {
					w.engine.logger.Info("Stopping query early: global page budget exhausted", "query", job.Query)
					w.engine.budgetManager.RecordPagesSaved(allocatedPages - pageNum)
					return false
				}
				return true
			}

			startQ := time.Now()
			discovered, sErr := searchEngine.Search(ctx, job.Query, types.SearchTypeCompany, allocatedPages, onPageComplete)
			w.engine.tracker.RecordDuration(job.Query, time.Since(startQ))
			w.engine.metricsTracker.AddSearch(time.Since(startQ))
			res.Discovered = discovered
			res.Err = sErr
		}

	case jobSearchPost:
		allocatedPages := w.engine.budgetManager.AllocateBudget(job.Query, job.PlannerCategory, w.engine.tracker)
		if allocatedPages > 0 {
			w.engine.logger.Info(fmt.Sprintf("Searching LinkedIn Posts (Worker %d)", w.id), "query", job.Query, "allocated_pages", allocatedPages)

			onPageComplete := func(pageNum int, pageResults []types.DiscoveredURL) bool {
				w.engine.budgetManager.RecordCrawl(job.PlannerCategory, 1)

				newCount := 0
				duplicateCount := 0
				for _, r := range pageResults {
					r.ParentQuery = job.ParentQuery
					r.ExpansionType = job.ExpansionType
					r.PlannerCategory = job.PlannerCategory
					r.SourceQuery = job.Query

					isDup := w.engine.isGlobalDuplicate(r.URL)
					if isDup {
						duplicateCount++
					} else {
						newCount++
					}

					if job.collector != nil {
						job.collector.AddDiscovered(r)
					}

					if !isDup {
						// Enqueue Collect Post job
						w.engine.enqueueJob(job.tracker, workerJob{
							Type:            jobCollectPost,
							URL:             r.URL,
							SourceQuery:     job.Query,
							ParentQuery:     job.ParentQuery,
							ExpansionType:   job.ExpansionType,
							PlannerCategory: job.PlannerCategory,
							tracker:         job.tracker,
							collector:       job.collector,
							SubmittedAt:     time.Now(),
						})
					}
				}

				w.engine.tracker.RecordPage(job.Query, job.PlannerCategory, 0, 0, newCount)
				totalPageFound := newCount + duplicateCount
				var dupRate float64
				if totalPageFound > 0 {
					dupRate = float64(duplicateCount) / float64(totalPageFound)
				}

				w.engine.logger.Info("Page Crawled",
					"query", job.Query,
					"page", pageNum,
					"new_posts", newCount,
					"duplicate_rate", fmt.Sprintf("%.0f%%", dupRate*100),
					"efficiency", fmt.Sprintf("%.1f posts/page", float64(totalPageFound)))

				if pageNum >= 2 && dupRate >= w.engine.cfg.MaximumDuplicateRate {
					w.engine.logger.Info("Stopping query early: duplicate rate exceeded threshold", "query", job.Query, "dup_rate", dupRate, "max", w.engine.cfg.MaximumDuplicateRate)
					w.engine.budgetManager.RecordPagesSaved(allocatedPages - pageNum)
					return false
				}
				if w.engine.budgetManager.RemainingPages() <= 0 {
					w.engine.logger.Info("Stopping query early: global page budget exhausted", "query", job.Query)
					w.engine.budgetManager.RecordPagesSaved(allocatedPages - pageNum)
					return false
				}
				return true
			}

			startQ := time.Now()
			discovered, sErr := searchEngine.Search(ctx, job.Query, types.SearchTypePost, allocatedPages, onPageComplete)
			w.engine.tracker.RecordDuration(job.Query, time.Since(startQ))
			w.engine.metricsTracker.AddSearch(time.Since(startQ))
			res.Discovered = discovered
			res.Err = sErr
		}

	case jobCollectCompany:
		startCollect := time.Now()
		page, collectErr = compCollector.Collect(ctx, job.URL, job.SourceQuery)
		w.engine.metricsTracker.AddCollect(time.Since(startCollect))
		res.Err = collectErr
		res.Company = page

	case jobCollectPost:
		startCollect := time.Now()
		page, collectErr = postCollector.Collect(ctx, job.URL, job.SourceQuery)
		w.engine.metricsTracker.AddCollect(time.Since(startCollect))
		res.Err = collectErr

	case jobSearchMention:
		startSearch := time.Now()
		results, sErr := searchEngine.Search(ctx, job.Query, types.SearchTypeCompany, 1, nil)
		w.engine.metricsTracker.AddSearch(time.Since(startSearch))
		if sErr == nil && len(results) > 0 {
			resURL := normalizer.NormalizeURL(results[0].URL)
			res.MentionURL = resURL
			if resURL != "" {
				nameKey := strings.ToLower(strings.TrimSpace(job.Query))
				w.engine.cache.SetMention(nameKey, resURL)

				collectJob := workerJob{
					Type:                 jobCollectCompany,
					URL:                  resURL,
					SourceQuery:          job.SourceQuery,
					ParentQuery:          job.ParentQuery,
					ExpansionType:        job.ExpansionType,
					PlannerCategory:      job.PlannerCategory,
					PendingPostEvidences: job.PendingPostEvidences,
					tracker:              job.tracker,
					collector:            job.collector,
					SubmittedAt:          time.Now(),
				}
				w.engine.enqueueJob(job.tracker, collectJob)
			}
		}
		res.Err = sErr
	}

	// Release tab back to pool
	w.engine.tabPool.Release(tab)
	activeDur := time.Since(startActive)
	w.engine.metricsTracker.DecrementActiveTabs(activeDur)
	w.totalActiveTime += activeDur
	w.engine.metricsTracker.AddWorkerActiveTime(activeDur)

	// Propagate RawPage HTML to Parse Stage
	if collectErr == nil && page != nil {
		pageType := "company"
		if job.Type == jobCollectPost {
			pageType = "post"
		}
		w.engine.enqueueParseJob(job.tracker, parseJob{
			URL:                  job.URL,
			HTML:                 page.HTML,
			Type:                 pageType,
			SourceQuery:          job.SourceQuery,
			ParentQuery:          job.ParentQuery,
			ExpansionType:        job.ExpansionType,
			PlannerCategory:      job.PlannerCategory,
			FetchedAt:            page.FetchedAt,
			PendingPostEvidences: job.PendingPostEvidences,
			tracker:              job.tracker,
			collector:            job.collector,
		})
	}

	if job.resultChan != nil {
		job.resultChan <- res
	}

	if job.tracker != nil {
		job.tracker.Done()
	}
}

// Parser Worker loop
type ParserWorker struct {
	id     int
	engine *Engine
}

func (pw *ParserWorker) start(ctx context.Context, wg *sync.WaitGroup) {
	defer wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case job, ok := <-pw.engine.parseQueue:
			if !ok {
				return
			}
			pw.process(ctx, job)
		}
	}
}

func (pw *ParserWorker) process(ctx context.Context, job parseJob) {
	defer func() {
		if job.tracker != nil {
			job.tracker.Done()
		}
	}()

	rawPage := types.RawPage{
		URL:       job.URL,
		HTML:      job.HTML,
		Type:      job.Type,
		FetchedAt: job.FetchedAt,
	}

	if job.collector != nil {
		job.collector.AddPage(rawPage)
	}

	if job.Type == "company" {
		startParse := time.Now()
		entity, err := parser.ParseCompany(rawPage)
		pw.engine.metricsTracker.AddParse(time.Since(startParse))
		if err != nil || entity == nil {
			return
		}

		c := merge.CandidateCompany{
			Name:                entity.Name,
			LinkedInURL:         job.URL,
			Website:             entity.Website,
			About:               entity.About,
			Description:         entity.Description,
			Industry:            entity.Industry,
			EmployeeCount:       entity.Employees,
			Followers:           entity.Followers,
			Headquarters:        entity.Headquarters,
			Founded:             entity.Founded,
			CompanyType:         entity.CompanyType,
			Specialities:        entity.Specialties,
			WebsiteDomain:       cleanDomain(entity.Website),
			ProfileCompleteness: "Low",
			Evidences: []graph.Evidence{
				{
					PageURL:    job.URL,
					PageType:   "company",
					Snippet:    entity.About,
					Confidence: 80,
				},
			},
			DiscoverySources:      []string{"LinkedIn Company Search"},
			DiscoveredFromQueries: []string{job.SourceQuery},
			FirstSeen:             job.FetchedAt.Format(time.RFC3339),
			LastSeen:              job.FetchedAt.Format(time.RFC3339),
			LastUpdated:           job.FetchedAt.Format(time.RFC3339),
			ParentQuery:           job.ParentQuery,
			ExpansionType:         job.ExpansionType,
			PlannerCategory:       job.PlannerCategory,
		}

		if len(job.PendingPostEvidences) > 0 {
			c.PostEvidences = append(c.PostEvidences, job.PendingPostEvidences...)
			c.Rebuild()
		}

		if validateCandidate(&c) == nil {
			pw.engine.enqueueMergeJob(job.tracker, mergeJob{Candidate: c, tracker: job.tracker, collector: job.collector})
		}
	} else if job.Type == "post" {
		startParse := time.Now()
		res := post.Resolve(job.URL, job.HTML)
		pw.engine.metricsTracker.AddParse(time.Since(startParse))
		if res == nil || res.RejectedReason != "" {
			return
		}

		// Process Direct resolved candidates (Level 1–4)
		for _, candidate := range res.Candidates {
			if candidate.LinkedInURL == "" {
				continue
			}

			normURL := normalizer.NormalizeURL(candidate.LinkedInURL)
			pe := res.BuildPostEvidence(candidate)

			// Try cache
			if cachedPage, found := pw.engine.cache.GetPage(normURL); found {
				pw.engine.metricsTracker.AddHTMLCacheHit()
				entity, parseErr := parser.ParseCompany(*cachedPage)
				if parseErr == nil && entity != nil {
					c := merge.CandidateCompany{
						Name:                entity.Name,
						LinkedInURL:         normURL,
						Website:             entity.Website,
						About:               entity.About,
						Description:         entity.Description,
						Industry:            entity.Industry,
						EmployeeCount:       entity.Employees,
						Followers:           entity.Followers,
						Headquarters:        entity.Headquarters,
						Founded:             entity.Founded,
						CompanyType:         entity.CompanyType,
						Specialities:        entity.Specialties,
						WebsiteDomain:       cleanDomain(entity.Website),
						ProfileCompleteness: "Low",
						PostEvidences:       []types.PostEvidence{pe},
						DiscoverySources:      []string{"LinkedIn Post Search"},
						DiscoveredFromQueries: []string{job.SourceQuery},
						FirstSeen:             job.FetchedAt.Format(time.RFC3339),
						LastSeen:              job.FetchedAt.Format(time.RFC3339),
						LastUpdated:           job.FetchedAt.Format(time.RFC3339),
						ParentQuery:           job.ParentQuery,
						ExpansionType:         job.ExpansionType,
						PlannerCategory:       job.PlannerCategory,
					}
					pw.engine.enqueueMergeJob(job.tracker, mergeJob{Candidate: c, tracker: job.tracker, collector: job.collector})
				}
			} else {
				pw.engine.metricsTracker.AddHTMLCacheMiss()
				// Cache miss: enqueue Collect Company browser task
				collectJob := workerJob{
					Type:                 jobCollectCompany,
					URL:                  normURL,
					SourceQuery:          job.SourceQuery,
					ParentQuery:          job.ParentQuery,
					ExpansionType:        job.ExpansionType,
					PlannerCategory:      job.PlannerCategory,
					PendingPostEvidences: []types.PostEvidence{pe},
					tracker:              job.tracker,
					collector:            job.collector,
					SubmittedAt:          time.Now(),
				}
				pw.engine.enqueueJob(job.tracker, collectJob)
			}
		}

		// Queue mention resolution candidates (Level 5–6)
		for _, candidate := range res.Candidates {
			if candidate.LinkedInURL == "" && candidate.CompanyName != "" {
				pe := res.BuildPostEvidence(candidate)
				nameKey := strings.ToLower(strings.TrimSpace(candidate.CompanyName))

				if cachedURL, found := pw.engine.cache.GetMention(nameKey); found {
					pw.engine.metricsTracker.AddSearchCacheHit()
					if cachedURL != "" {
						collectJob := workerJob{
							Type:                 jobCollectCompany,
							URL:                  cachedURL,
							SourceQuery:          job.SourceQuery,
							ParentQuery:          job.ParentQuery,
							ExpansionType:        job.ExpansionType,
							PlannerCategory:      job.PlannerCategory,
							PendingPostEvidences: []types.PostEvidence{pe},
							tracker:              job.tracker,
							collector:            job.collector,
							SubmittedAt:          time.Now(),
						}
						pw.engine.enqueueJob(job.tracker, collectJob)
					}
				} else {
					pw.engine.metricsTracker.AddSearchCacheMiss()
					// Enqueue mention search job
					mentionJob := workerJob{
						Type:                 jobSearchMention,
						Query:                candidate.CompanyName,
						PendingPostEvidences: []types.PostEvidence{pe},
						tracker:              job.tracker,
						collector:            job.collector,
						SubmittedAt:          time.Now(),
					}
					pw.engine.enqueueJob(job.tracker, mentionJob)
				}
			}
		}
	}
}

// Merge Worker loop
type MergeWorker struct {
	engine *Engine
}

func (mw *MergeWorker) start(ctx context.Context, wg *sync.WaitGroup) {
	defer wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case job, ok := <-mw.engine.mergeQueue:
			if !ok {
				return
			}
			mw.process(job)
		}
	}
}

func (mw *MergeWorker) process(job mergeJob) {
	defer func() {
		if job.tracker != nil {
			job.tracker.Done()
		}
	}()

	startMerge := time.Now()
	if job.collector != nil {
		job.collector.AddCandidate(job.Candidate)
	}
	mw.engine.metricsTracker.AddMerge(time.Since(startMerge))
}
