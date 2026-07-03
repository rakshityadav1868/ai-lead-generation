package discovery

import (
	"context"
	"encoding/json"
	"fmt"
	"io/ioutil"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/collector"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/navigator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	lsearch "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/expansion"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/prioritization"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type PipelineMetrics struct {
	LinkedInCompanyQueries int           `json:"linkedin_company_queries"`
	LinkedInPostQueries    int           `json:"linkedin_post_queries"`
	CompaniesFound         int           `json:"companies_found"`
	PostsFound             int           `json:"posts_found"`
	PagesCrawled           int           `json:"pages_crawled"`
	AverageSearchTime      time.Duration `json:"average_search_time"`
	DuplicateURLsRemoved   int           `json:"duplicate_urls_removed"`
	CompaniesCollected     int           `json:"companies_collected"`
	PostsCollected         int           `json:"posts_collected"`
	TotalDuration          time.Duration `json:"total_duration"`

	// New Metrics
	MergedCompanies           int     `json:"merged_companies"`
	DuplicateCompanies        int     `json:"duplicate_companies"`
	EvidenceAdded             int     `json:"evidence_added"`
	AverageEvidencePerCompany float64 `json:"average_evidence_per_company"`

	// Query Expansion Metrics
	PlannerQueries            int     `json:"planner_queries"`
	ExpandedQueries           int     `json:"expanded_queries"`
	RemovedDuplicates         int     `json:"removed_duplicates"`
	ExpansionRatio            float64 `json:"expansion_ratio"`
	UniqueDiscoveryCategories int     `json:"unique_discovery_categories"`
	CoverageDiversityScore    float64 `json:"coverage_diversity_score"`
	AverageConfidence         float64 `json:"average_confidence"`
}

type Result struct {
	Graph   *graph.KnowledgeGraph
	Metrics *PipelineMetrics
	Plan    *types.PlannerStrategy
}

type Engine struct {
	cfg              Config
	planner          *planner.Planner
	navigator        *navigator.Navigator
	searchEngine     *lsearch.LinkedInSearchEngine
	companyCollector *collector.CompanyCollector
	postCollector    *collector.PostCollector
	signalExtractor  *extractor.SignalExtractor
	prioritizer      *prioritization.Prioritizer
	logger           *slog.Logger
	resume           bool
}

func NewEngine(cfg Config, b browser.Browser, logger *slog.Logger, resume bool) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	nav := navigator.New(b, cfg.Search)
	return &Engine{
		cfg:              cfg,
		planner:          planner.New(cfg.LLMProvider),
		navigator:        nav,
		searchEngine:     lsearch.New(nav, cfg.DebugBrowser),
		companyCollector: collector.NewCompanyCollector(nav, cfg.DebugBrowser),
		postCollector:    collector.NewPostCollector(nav, cfg.DebugBrowser),
		signalExtractor:  extractor.New(cfg.LLMProvider),
		prioritizer:      prioritization.New(cfg.LLMProvider),
		logger:           logger,
		resume:           resume,
	}
}

func (e *Engine) Run(ctx context.Context, marketGraph *graph.KnowledgeGraph, businessGraph *graph.KnowledgeGraph) (*Result, error) {
	if marketGraph == nil {
		return nil, fmt.Errorf("discovery engine: input market graph is nil")
	}

	pipelineStart := time.Now()
	metrics := &PipelineMetrics{}

	// Ensure checkpoint directory exists
	checkpointDir := ".discovery"
	_ = os.MkdirAll(checkpointDir, 0755)

	var plan *types.PlannerStrategy
	var err error

	// --- Stage 1: SDR Planner (Resumable) ---
	plannerPath := filepath.Join(checkpointDir, "planner.json")
	if e.resume {
		if data, err := ioutil.ReadFile(plannerPath); err == nil {
			var loadedPlan types.PlannerStrategy
			if err := json.Unmarshal(data, &loadedPlan); err == nil {
				plan = &loadedPlan
				e.logger.Info("resuming_planner_strategy_from_checkpoint")
			}
		}
	}

	if plan == nil {
		e.logger.Info("discovery_planning_started", "root_url", marketGraph.Metadata.RootURL)
		plan, err = e.planner.Plan(ctx, marketGraph, businessGraph)
		if err != nil {
			return nil, fmt.Errorf("discovery engine: planning failed: %w", err)
		}
		e.logger.Info("discovery_plan_generated",
			"company_queries", len(plan.CompanyQueries),
			"post_queries", len(plan.PostQueries),
		)
		planBytes, _ := json.MarshalIndent(plan, "", "  ")
		_ = ioutil.WriteFile(plannerPath, planBytes, 0644)
	}

	// --- Stage 1.5: Query Expansion Engine (Resumable) ---
	expansionPath := filepath.Join(checkpointDir, "expansion.json")
	var expMetrics *types.PipelineMetrics

	if e.resume {
		if data, err := ioutil.ReadFile(expansionPath); err == nil {
			var checkpoint struct {
				CompanyQueries []types.QueryStrategy `json:"company_queries"`
				PostQueries    []types.QueryStrategy `json:"post_queries"`
				Metrics        types.PipelineMetrics `json:"metrics"`
			}
			if err := json.Unmarshal(data, &checkpoint); err == nil {
				if plan != nil {
					plan.CompanyQueries = checkpoint.CompanyQueries
					plan.PostQueries = checkpoint.PostQueries
					expMetrics = &checkpoint.Metrics
					e.logger.Info("resuming_query_expansion_from_checkpoint",
						"expanded_companies", len(plan.CompanyQueries),
						"expanded_posts", len(plan.PostQueries),
					)
				}
			}
		}
	}

	if expMetrics == nil && plan != nil {
		e.logger.Info("query_expansion_started",
			"original_companies", len(plan.CompanyQueries),
			"original_posts", len(plan.PostQueries),
		)

		expansionEngine := expansion.NewEngine(
			e.cfg.LLMProvider,
			e.cfg.MaxTotalCompanyQueries,
			e.cfg.MaxTotalPostQueries,
			e.cfg.MinConfidenceThreshold,
			e.cfg.MaxDiversityConcentration,
		)

		var expPlan *types.PlannerStrategy
		var expMetricsVal *types.PipelineMetrics
		expPlan, expMetricsVal, err = expansionEngine.Expand(ctx, plan)
		if err != nil {
			return nil, fmt.Errorf("discovery engine: query expansion failed: %w", err)
		}

		plan = expPlan
		expMetrics = expMetricsVal

		e.logger.Info("query_expansion_completed",
			"expanded_companies", len(plan.CompanyQueries),
			"expanded_posts", len(plan.PostQueries),
			"removed_duplicates", expMetrics.RemovedDuplicates,
			"expansion_ratio", expMetrics.ExpansionRatio,
		)

		checkpointData := struct {
			CompanyQueries []types.QueryStrategy `json:"company_queries"`
			PostQueries    []types.QueryStrategy `json:"post_queries"`
			Metrics        types.PipelineMetrics `json:"metrics"`
		}{
			CompanyQueries: plan.CompanyQueries,
			PostQueries:    plan.PostQueries,
			Metrics:        *expMetrics,
		}
		checkpointBytes, _ := json.MarshalIndent(checkpointData, "", "  ")
		_ = ioutil.WriteFile(expansionPath, checkpointBytes, 0644)
	}

	// Copy metrics to main pipeline metrics
	if expMetrics != nil {
		metrics.PlannerQueries = expMetrics.PlannerQueries
		metrics.ExpandedQueries = expMetrics.ExpandedQueries
		metrics.RemovedDuplicates = expMetrics.RemovedDuplicates
		metrics.ExpansionRatio = expMetrics.ExpansionRatio
		metrics.UniqueDiscoveryCategories = expMetrics.UniqueDiscoveryCategories
		metrics.CoverageDiversityScore = expMetrics.CoverageDiversityScore
		metrics.AverageConfidence = expMetrics.AverageConfidence
	}

	metrics.LinkedInCompanyQueries = len(plan.CompanyQueries)
	metrics.LinkedInPostQueries = len(plan.PostQueries)

	// --- Stage 2 & 3: Company & Post Search (Resumable) ---
	var discoveredURLs []types.DiscoveredURL
	searchPath := filepath.Join(checkpointDir, "search.json")
	var rawPages []types.RawPage
	collectorPath := filepath.Join(checkpointDir, "collector.json")

	if e.resume {
		if data, err := ioutil.ReadFile(searchPath); err == nil {
			var loadedURLs []types.DiscoveredURL
			if err := json.Unmarshal(data, &loadedURLs); err == nil {
				discoveredURLs = loadedURLs
				e.logger.Info("resuming_discovered_urls_from_checkpoint", "count", len(discoveredURLs))
			}
		}
		if data, err := ioutil.ReadFile(collectorPath); err == nil {
			var loadedPages []types.RawPage
			if err := json.Unmarshal(data, &loadedPages); err == nil {
				rawPages = loadedPages
				e.logger.Info("resuming_collected_raw_pages_from_checkpoint", "count", len(rawPages))
			}
		}
	}

	if len(discoveredURLs) == 0 && len(rawPages) == 0 {
		e.logger.Info("Starting Concurrent 8-Tab Search & Collect")
		searchStart := time.Now()

		var discoveredMu sync.Mutex
		var pagesMu sync.Mutex
		var seenMu sync.Mutex
		seenURLs := make(map[string]bool)

		companyURLsChan := make(chan types.DiscoveredURL, 1000)
		postURLsChan := make(chan types.DiscoveredURL, 1000)

		// Spawn 8 browser tabs
		// Company Search Tabs
		compSearchTab1, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create company search tab 1: %w", err) }
		defer compSearchTab1.Close()

		compSearchTab2, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create company search tab 2: %w", err) }
		defer compSearchTab2.Close()

		// Company Collection Tabs
		compCollectTab1, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create company collect tab 1: %w", err) }
		defer compCollectTab1.Close()

		compCollectTab2, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create company collect tab 2: %w", err) }
		defer compCollectTab2.Close()

		// Post Search Tabs
		postSearchTab1, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create post search tab 1: %w", err) }
		defer postSearchTab1.Close()

		postSearchTab2, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create post search tab 2: %w", err) }
		defer postSearchTab2.Close()

		// Post Collection Tabs
		postCollectTab1, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create post collect tab 1: %w", err) }
		defer postCollectTab1.Close()

		postCollectTab2, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create post collect tab 2: %w", err) }
		defer postCollectTab2.Close()

		companySearchEngine1 := lsearch.New(navigator.New(compSearchTab1, e.cfg.Search), e.cfg.DebugBrowser)
		companySearchEngine2 := lsearch.New(navigator.New(compSearchTab2, e.cfg.Search), e.cfg.DebugBrowser)

		compCollector1 := collector.NewCompanyCollector(navigator.New(compCollectTab1, e.cfg.Search), e.cfg.DebugBrowser)
		compCollector2 := collector.NewCompanyCollector(navigator.New(compCollectTab2, e.cfg.Search), e.cfg.DebugBrowser)

		postSearchEngine1 := lsearch.New(navigator.New(postSearchTab1, e.cfg.Search), e.cfg.DebugBrowser)
		postSearchEngine2 := lsearch.New(navigator.New(postSearchTab2, e.cfg.Search), e.cfg.DebugBrowser)

		postCollector1 := collector.NewPostCollector(navigator.New(postCollectTab1, e.cfg.Search), e.cfg.DebugBrowser)
		postCollector2 := collector.NewPostCollector(navigator.New(postCollectTab2, e.cfg.Search), e.cfg.DebugBrowser)

		maxPages := plan.SearchBudget.MaxPagesPerQuery
		if maxPages <= 0 {
			maxPages = e.cfg.Search.MaxPages
		}
		if maxPages <= 0 {
			maxPages = 5
		}

		var searchCompWg sync.WaitGroup
		var searchPostWg sync.WaitGroup
		var collectCompWg sync.WaitGroup
		var collectPostWg sync.WaitGroup

		processDiscoveredCompany := func(raw types.DiscoveredURL) {
			norm := normalizer.NormalizeURL(raw.URL)
			key := norm
			if key == "" && raw.CompanyName != "" {
				key = strings.ToLower(strings.TrimSpace(raw.CompanyName))
			}
			if key == "" {
				return
			}

			seenMu.Lock()
			isDuplicate := seenURLs[key]
			if !isDuplicate {
				seenURLs[key] = true
			}
			seenMu.Unlock()

			discoveredMu.Lock()
			discoveredURLs = append(discoveredURLs, raw)
			discoveredMu.Unlock()

			if !isDuplicate {
				companyURLsChan <- raw
			}
		}

		processDiscoveredPost := func(raw types.DiscoveredURL) {
			norm := normalizer.NormalizeURL(raw.URL)
			key := norm
			if key == "" {
				return
			}

			seenMu.Lock()
			isDuplicate := seenURLs[key]
			if !isDuplicate {
				seenURLs[key] = true
			}
			seenMu.Unlock()

			discoveredMu.Lock()
			discoveredURLs = append(discoveredURLs, raw)
			discoveredMu.Unlock()

			if !isDuplicate {
				postURLsChan <- raw
			}
		}

		// Start Search workers
		searchCompWg.Add(2)
		go func() {
			defer searchCompWg.Done()
			for idx, cQuery := range plan.CompanyQueries {
				if idx%2 != 0 { continue }
				e.logger.Info("Searching LinkedIn Companies (Tab 1)", "query", cQuery.Query, "progress", fmt.Sprintf("%d/%d", idx+1, len(plan.CompanyQueries)))
				res, sErr := companySearchEngine1.Search(ctx, cQuery.Query, types.SearchTypeCompany, maxPages)
				if sErr != nil {
					e.logger.Error("company_search_failed", "query", cQuery.Query, "error", sErr)
					continue
				}
				for _, r := range res {
					r.ParentQuery = cQuery.ParentQuery
					r.ExpansionType = cQuery.ExpansionType
					r.PlannerCategory = cQuery.PlannerCategory
					processDiscoveredCompany(r)
				}
				discoveredMu.Lock()
				metrics.PagesCrawled++
				discoveredMu.Unlock()
			}
		}()

		go func() {
			defer searchCompWg.Done()
			for idx, cQuery := range plan.CompanyQueries {
				if idx%2 == 0 { continue }
				e.logger.Info("Searching LinkedIn Companies (Tab 2)", "query", cQuery.Query, "progress", fmt.Sprintf("%d/%d", idx+1, len(plan.CompanyQueries)))
				res, sErr := companySearchEngine2.Search(ctx, cQuery.Query, types.SearchTypeCompany, maxPages)
				if sErr != nil {
					e.logger.Error("company_search_failed", "query", cQuery.Query, "error", sErr)
					continue
				}
				for _, r := range res {
					r.ParentQuery = cQuery.ParentQuery
					r.ExpansionType = cQuery.ExpansionType
					r.PlannerCategory = cQuery.PlannerCategory
					processDiscoveredCompany(r)
				}
				discoveredMu.Lock()
				metrics.PagesCrawled++
				discoveredMu.Unlock()
			}
		}()

		searchPostWg.Add(2)
		go func() {
			defer searchPostWg.Done()
			for idx, pQuery := range plan.PostQueries {
				if idx%2 != 0 { continue }
				e.logger.Info("Searching LinkedIn Posts (Tab 1)", "query", pQuery.Query, "progress", fmt.Sprintf("%d/%d", idx+1, len(plan.PostQueries)))
				res, sErr := postSearchEngine1.Search(ctx, pQuery.Query, types.SearchTypePost, maxPages)
				if sErr != nil {
					e.logger.Error("post_search_failed", "query", pQuery.Query, "error", sErr)
					continue
				}
				for _, r := range res {
					r.ParentQuery = pQuery.ParentQuery
					r.ExpansionType = pQuery.ExpansionType
					r.PlannerCategory = pQuery.PlannerCategory
					processDiscoveredPost(r)
				}
				discoveredMu.Lock()
				metrics.PagesCrawled++
				discoveredMu.Unlock()
			}
		}()

		go func() {
			defer searchPostWg.Done()
			for idx, pQuery := range plan.PostQueries {
				if idx%2 == 0 { continue }
				e.logger.Info("Searching LinkedIn Posts (Tab 2)", "query", pQuery.Query, "progress", fmt.Sprintf("%d/%d", idx+1, len(plan.PostQueries)))
				res, sErr := postSearchEngine2.Search(ctx, pQuery.Query, types.SearchTypePost, maxPages)
				if sErr != nil {
					e.logger.Error("post_search_failed", "query", pQuery.Query, "error", sErr)
					continue
				}
				for _, r := range res {
					r.ParentQuery = pQuery.ParentQuery
					r.ExpansionType = pQuery.ExpansionType
					r.PlannerCategory = pQuery.PlannerCategory
					processDiscoveredPost(r)
				}
				discoveredMu.Lock()
				metrics.PagesCrawled++
				discoveredMu.Unlock()
			}
		}()

		// Start Collection workers
		collectCompWg.Add(2)
		go func() {
			defer collectCompWg.Done()
			for urlTarget := range companyURLsChan {
				e.logger.Info("Collecting Company (Tab 1)", "url", urlTarget.URL)
				page, cErr := compCollector1.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
				if cErr != nil {
					e.logger.Error("company_collect_failed", "url", urlTarget.URL, "error", cErr)
					continue
				}
				page.ParentQuery = urlTarget.ParentQuery
				page.ExpansionType = urlTarget.ExpansionType
				page.PlannerCategory = urlTarget.PlannerCategory
				pagesMu.Lock()
				rawPages = append(rawPages, *page)
				metrics.CompaniesCollected++
				pagesMu.Unlock()
			}
		}()

		go func() {
			defer collectCompWg.Done()
			for urlTarget := range companyURLsChan {
				e.logger.Info("Collecting Company (Tab 2)", "url", urlTarget.URL)
				page, cErr := compCollector2.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
				if cErr != nil {
					e.logger.Error("company_collect_failed", "url", urlTarget.URL, "error", cErr)
					continue
				}
				page.ParentQuery = urlTarget.ParentQuery
				page.ExpansionType = urlTarget.ExpansionType
				page.PlannerCategory = urlTarget.PlannerCategory
				pagesMu.Lock()
				rawPages = append(rawPages, *page)
				metrics.CompaniesCollected++
				pagesMu.Unlock()
			}
		}()

		collectPostWg.Add(2)
		go func() {
			defer collectPostWg.Done()
			for urlTarget := range postURLsChan {
				e.logger.Info("Collecting Post (Tab 1)", "url", urlTarget.URL)
				page, pErr := postCollector1.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
				if pErr != nil {
					e.logger.Error("post_collect_failed", "url", urlTarget.URL, "error", pErr)
					continue
				}
				page.ParentQuery = urlTarget.ParentQuery
				page.ExpansionType = urlTarget.ExpansionType
				page.PlannerCategory = urlTarget.PlannerCategory
				pagesMu.Lock()
				rawPages = append(rawPages, *page)
				metrics.PostsCollected++
				pagesMu.Unlock()
			}
		}()

		go func() {
			defer collectPostWg.Done()
			for urlTarget := range postURLsChan {
				e.logger.Info("Collecting Post (Tab 2)", "url", urlTarget.URL)
				page, pErr := postCollector2.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
				if pErr != nil {
					e.logger.Error("post_collect_failed", "url", urlTarget.URL, "error", pErr)
					continue
				}
				page.ParentQuery = urlTarget.ParentQuery
				page.ExpansionType = urlTarget.ExpansionType
				page.PlannerCategory = urlTarget.PlannerCategory
				pagesMu.Lock()
				rawPages = append(rawPages, *page)
				metrics.PostsCollected++
				pagesMu.Unlock()
			}
		}()

		// Close channels when searches finish
		go func() {
			searchCompWg.Wait()
			close(companyURLsChan)
		}()

		go func() {
			searchPostWg.Wait()
			close(postURLsChan)
		}()

		// Wait for all to finish
		searchCompWg.Wait()
		searchPostWg.Wait()
		collectCompWg.Wait()
		collectPostWg.Wait()

		if metrics.PagesCrawled > 0 {
			metrics.AverageSearchTime = time.Since(searchStart) / time.Duration(metrics.PagesCrawled)
		}

		for _, u := range discoveredURLs {
			if u.Type == "company" {
				metrics.CompaniesFound++
			} else {
				metrics.PostsFound++
			}
		}

		urlsBytes, _ := json.MarshalIndent(discoveredURLs, "", "  ")
		_ = os.WriteFile(searchPath, urlsBytes, 0644)

		pagesBytes, _ := json.MarshalIndent(rawPages, "", "  ")
		_ = os.WriteFile(collectorPath, pagesBytes, 0644)
	}

	// --- Stage 3.5: URL Normalizer & Structured Deduplication ---
	normalizedURLsMap := make(map[string]types.DiscoveredURL)
	duplicateCount := 0
	for _, raw := range discoveredURLs {
		norm := normalizer.NormalizeURL(raw.URL)
		key := norm
		if key == "" {
			if raw.CompanyName != "" {
				key = strings.ToLower(strings.TrimSpace(raw.CompanyName))
			}
		}
		if key == "" {
			continue
		}

		if existing, ok := normalizedURLsMap[key]; ok {
			duplicateCount++
			existing.DiscoveryCount++
			foundQuery := false
			for _, q := range existing.AllQueries {
				if q == raw.SourceQuery {
					foundQuery = true
					break
				}
			}
			if !foundQuery && raw.SourceQuery != "" {
				existing.AllQueries = append(existing.AllQueries, raw.SourceQuery)
			}
			normalizedURLsMap[key] = existing
			continue
		}

		curr := raw
		if norm != "" {
			curr.URL = norm
		}
		curr.FirstQuery = raw.SourceQuery
		if raw.SourceQuery != "" {
			curr.AllQueries = []string{raw.SourceQuery}
		}
		curr.FirstPosition = raw.SearchPosition
		curr.DiscoveryCount = 1
		normalizedURLsMap[key] = curr
	}
	metrics.DuplicateURLsRemoved = duplicateCount

	// --- Stage 4 & 5: Collectors (Resumable) ---
	// rawPages and collectorPath are already declared and loaded above.

	if len(rawPages) == 0 {
		e.logger.Info("Starting Parallel 4-Tab Detail Collection (Resumed Search)")

		// Spawn 4 browser tabs
		compCollectTab1, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create company collect tab 1: %w", err) }
		defer compCollectTab1.Close()

		compCollectTab2, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create company collect tab 2: %w", err) }
		defer compCollectTab2.Close()

		postCollectTab1, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create post collect tab 1: %w", err) }
		defer postCollectTab1.Close()

		postCollectTab2, err := e.navigator.Browser().NewTab()
		if err != nil { return nil, fmt.Errorf("failed to create post collect tab 2: %w", err) }
		defer postCollectTab2.Close()

		compCollector1 := collector.NewCompanyCollector(navigator.New(compCollectTab1, e.cfg.Search), e.cfg.DebugBrowser)
		compCollector2 := collector.NewCompanyCollector(navigator.New(compCollectTab2, e.cfg.Search), e.cfg.DebugBrowser)

		postCollector1 := collector.NewPostCollector(navigator.New(postCollectTab1, e.cfg.Search), e.cfg.DebugBrowser)
		postCollector2 := collector.NewPostCollector(navigator.New(postCollectTab2, e.cfg.Search), e.cfg.DebugBrowser)

		companyURLsChan := make(chan types.DiscoveredURL, 1000)
		postURLsChan := make(chan types.DiscoveredURL, 1000)

		var pagesMu sync.Mutex
		var collectCompWg sync.WaitGroup
		var collectPostWg sync.WaitGroup

		// Start Collection workers
		collectCompWg.Add(2)
		go func() {
			defer collectCompWg.Done()
			for urlTarget := range companyURLsChan {
				e.logger.Info("Collecting Company (Tab 1)", "url", urlTarget.URL)
				page, cErr := compCollector1.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
				if cErr != nil {
					e.logger.Error("company_collect_failed", "url", urlTarget.URL, "error", cErr)
					continue
				}
				page.ParentQuery = urlTarget.ParentQuery
				page.ExpansionType = urlTarget.ExpansionType
				page.PlannerCategory = urlTarget.PlannerCategory
				pagesMu.Lock()
				rawPages = append(rawPages, *page)
				metrics.CompaniesCollected++
				pagesMu.Unlock()
			}
		}()

		go func() {
			defer collectCompWg.Done()
			for urlTarget := range companyURLsChan {
				e.logger.Info("Collecting Company (Tab 2)", "url", urlTarget.URL)
				page, cErr := compCollector2.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
				if cErr != nil {
					e.logger.Error("company_collect_failed", "url", urlTarget.URL, "error", cErr)
					continue
				}
				page.ParentQuery = urlTarget.ParentQuery
				page.ExpansionType = urlTarget.ExpansionType
				page.PlannerCategory = urlTarget.PlannerCategory
				pagesMu.Lock()
				rawPages = append(rawPages, *page)
				metrics.CompaniesCollected++
				pagesMu.Unlock()
			}
		}()

		collectPostWg.Add(2)
		go func() {
			defer collectPostWg.Done()
			for urlTarget := range postURLsChan {
				e.logger.Info("Collecting Post (Tab 1)", "url", urlTarget.URL)
				page, pErr := postCollector1.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
				if pErr != nil {
					e.logger.Error("post_collect_failed", "url", urlTarget.URL, "error", pErr)
					continue
				}
				page.ParentQuery = urlTarget.ParentQuery
				page.ExpansionType = urlTarget.ExpansionType
				page.PlannerCategory = urlTarget.PlannerCategory
				pagesMu.Lock()
				rawPages = append(rawPages, *page)
				metrics.PostsCollected++
				pagesMu.Unlock()
			}
		}()

		go func() {
			defer collectPostWg.Done()
			for urlTarget := range postURLsChan {
				e.logger.Info("Collecting Post (Tab 2)", "url", urlTarget.URL)
				page, pErr := postCollector2.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
				if pErr != nil {
					e.logger.Error("post_collect_failed", "url", urlTarget.URL, "error", pErr)
					continue
				}
				page.ParentQuery = urlTarget.ParentQuery
				page.ExpansionType = urlTarget.ExpansionType
				page.PlannerCategory = urlTarget.PlannerCategory
				pagesMu.Lock()
				rawPages = append(rawPages, *page)
				metrics.PostsCollected++
				pagesMu.Unlock()
			}
		}()

		// Feed the channels and close them
		for _, item := range normalizedURLsMap {
			if item.Type == "company" {
				companyURLsChan <- item
			} else {
				postURLsChan <- item
			}
		}
		close(companyURLsChan)
		close(postURLsChan)

		// Wait for collection to finish
		collectCompWg.Wait()
		collectPostWg.Wait()

		pagesBytes, _ := json.MarshalIndent(rawPages, "", "  ")
		_ = os.WriteFile(collectorPath, pagesBytes, 0644)
	}

	// --- Stage 6: Parsers & Merge (Resumable) ---
	var mergedCandidates []merge.CandidateCompany
	mergePath := filepath.Join(checkpointDir, "merge.json")

	if e.resume {
		if data, err := ioutil.ReadFile(mergePath); err == nil {
			var loadedCandidates []merge.CandidateCompany
			if err := json.Unmarshal(data, &loadedCandidates); err == nil {
				mergedCandidates = loadedCandidates
				e.logger.Info("resuming_merged_candidates_from_checkpoint", "count", len(mergedCandidates))
			}
		}
	}

	if len(mergedCandidates) == 0 {
		var candidatesList []merge.CandidateCompany

		for _, page := range rawPages {
			if page.Type == "company" {
				entity := parser.ParseCompany(page)
				nameClean := strings.ToLower(strings.TrimSpace(entity.Name))
				if nameClean == "" || nameClean == "unknown" || nameClean == "n/a" || nameClean == "post | linkedin" || nameClean == "linkedin" || nameClean == "generic author" {
					continue
				}
				candidatesList = append(candidatesList, merge.CandidateCompany{
					Name:                entity.Name,
					LinkedInURL:         entity.LinkedInURL,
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
							PageURL:    entity.LinkedInURL,
							PageType:   "company",
							Snippet:    entity.About,
							Confidence: 80,
						},
					},
					DiscoverySources:      []string{"LinkedIn Company Search"},
					DiscoveredFromQueries: []string{page.SourceQuery},
					FirstSeen:             page.FetchedAt.Format(time.RFC3339),
					LastSeen:              page.FetchedAt.Format(time.RFC3339),
					LastUpdated:           page.FetchedAt.Format(time.RFC3339),
					ParentQuery:           page.ParentQuery,
					ExpansionType:         page.ExpansionType,
					PlannerCategory:       page.PlannerCategory,
				})
			} else {
				entity := parser.ParsePost(page)
				pubCompany := entity.Company
				if pubCompany == "" || strings.ToLower(pubCompany) == "unknown" {
					pubCompany = entity.Publisher
				}
				nameClean := strings.ToLower(strings.TrimSpace(pubCompany))
				if nameClean == "" || nameClean == "unknown" || nameClean == "n/a" || nameClean == "post | linkedin" || nameClean == "linkedin" || nameClean == "generic author" {
					continue
				}

				candidatesList = append(candidatesList, merge.CandidateCompany{
					Name:                pubCompany,
					LinkedInURL:         "",
					Website:             "",
					About:               "",
					Description:         "",
					Industry:            "Unknown",
					EmployeeCount:       "Unknown",
					Followers:           "Unknown",
					Headquarters:        "Unknown",
					Founded:             "Unknown",
					CompanyType:         "Unknown",
					Specialities:        nil,
					WebsiteDomain:       "",
					ProfileCompleteness: "Low",
					Posts:               []parser.PostEntity{*entity},
					Evidences: []graph.Evidence{
						{
							PageURL:    entity.URL,
							PageType:   "post",
							Snippet:    entity.PostText,
							Confidence: 60,
						},
					},
					DiscoverySources:      []string{"LinkedIn Post Search"},
					DiscoveredFromQueries: []string{page.SourceQuery},
					FirstSeen:             page.FetchedAt.Format(time.RFC3339),
					LastSeen:              page.FetchedAt.Format(time.RFC3339),
					LastUpdated:           page.FetchedAt.Format(time.RFC3339),
					ParentQuery:           page.ParentQuery,
					ExpansionType:         page.ExpansionType,
					PlannerCategory:       page.PlannerCategory,
				})
			}
		}

		e.logger.Info("merging_and_deduplicating_companies", "count", len(candidatesList))
		mergedCandidates = merge.Merge(candidatesList)

		mergeBytes, _ := json.MarshalIndent(mergedCandidates, "", "  ")
		_ = ioutil.WriteFile(mergePath, mergeBytes, 0644)
	}

	// --- Stage 7: Signal Extractor (Resumable) ---
	var enrichedCandidates []merge.CandidateCompany
	signalsPath := filepath.Join(checkpointDir, "signals.json")

	if e.resume {
		if data, err := ioutil.ReadFile(signalsPath); err == nil {
			var loadedEnriched []merge.CandidateCompany
			if err := json.Unmarshal(data, &loadedEnriched); err == nil {
				enrichedCandidates = loadedEnriched
				e.logger.Info("resuming_signals_extracted_from_checkpoint", "count", len(enrichedCandidates))
			}
		}
	}

	if len(enrichedCandidates) == 0 {
		e.logger.Info("extracting_signals_started", "count", len(mergedCandidates))

		type job struct {
			index   int
			company merge.CandidateCompany
		}
		type result struct {
			index   int
			company merge.CandidateCompany
		}

		jobs := make(chan job, len(mergedCandidates))
		results := make(chan result, len(mergedCandidates))

		var wg sync.WaitGroup
		concurrency := 5

		for w := 0; w < concurrency; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := range jobs {
					c := j.company

					e.logger.Info("extracting_signals_for_company",
						"progress", fmt.Sprintf("%d/%d", j.index+1, len(mergedCandidates)),
						"name", c.Name,
					)

					// Extract from company profile texts
					compSignals, cErr := e.signalExtractor.ExtractFromCompany(ctx, parser.CompanyEntity{
						Name:        c.Name,
						About:       c.About,
						Description: c.Description,
					})
					if cErr == nil {
						addSignals(&c, compSignals)
					}

					// Extract from all posts
					for _, post := range c.Posts {
						postSignals, pErr := e.signalExtractor.ExtractFromPost(ctx, post)
						if pErr == nil {
							addSignals(&c, postSignals)
						}
					}

			c.Rebuild()
			enrichedCandidates = append(enrichedCandidates, c)
					results <- result{index: j.index, company: c}
				}
			}()
		}

		for i, comp := range mergedCandidates {
			jobs <- job{index: i, company: comp}
		}
		close(jobs)

		wg.Wait()
		close(results)

		// Re-assemble in original order to preserve determinism
		enrichedMap := make(map[int]merge.CandidateCompany)
		for r := range results {
			enrichedMap[r.index] = r.company
		}

		for i := 0; i < len(mergedCandidates); i++ {
			enrichedCandidates = append(enrichedCandidates, enrichedMap[i])
		}

		signalsBytes, _ := json.MarshalIndent(enrichedCandidates, "", "  ")
		_ = ioutil.WriteFile(signalsPath, signalsBytes, 0644)
	}

	// --- Stage 8: Prioritization (Resumable) ---
	var finalCompanies []merge.CandidateCompany
	var journalEntries []types.JournalEntry
	prioritizationPath := filepath.Join(checkpointDir, "prioritization.json")

	if e.resume {
		if data, err := ioutil.ReadFile(prioritizationPath); err == nil {
			var loadedFinal []merge.CandidateCompany
			if err := json.Unmarshal(data, &loadedFinal); err == nil {
				finalCompanies = loadedFinal
				e.logger.Info("resuming_prioritizations_from_checkpoint", "count", len(finalCompanies))
			}
		}
	}

	if len(finalCompanies) == 0 {
		e.logger.Info("prioritization_scoring_started", "count", len(enrichedCandidates))

		type job struct {
			index   int
			company merge.CandidateCompany
		}
		type result struct {
			index   int
			company merge.CandidateCompany
			journal types.JournalEntry
		}

		jobs := make(chan job, len(enrichedCandidates))
		results := make(chan result, len(enrichedCandidates))

		var wg sync.WaitGroup
		concurrency := 5

		for w := 0; w < concurrency; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for j := range jobs {
					c := j.company

					e.logger.Info("prioritizing_company",
						"progress", fmt.Sprintf("%d/%d", j.index+1, len(enrichedCandidates)),
						"name", c.Name,
					)

					decision, pErr := e.prioritizer.Score(ctx, c, plan.VendorSummary)
					if pErr != nil {
						e.logger.Error("prioritization_scoring_failed", "company", c.Name, "error", pErr)
						decision = &prioritization.PriorityDecision{
							Priority:      50,
							Confidence:    50,
							Reasoning:     "Prioritization evaluation failed.",
							NeedsResearch: true,
						}
					}

					// Add prioritization fields directly to company signals/meta
					c.Signals = append(c.Signals, fmt.Sprintf("[Priority] %d/100", decision.Priority))
					c.Signals = append(c.Signals, fmt.Sprintf("[Confidence] %d/100", decision.Confidence))
					c.Signals = append(c.Signals, fmt.Sprintf("[Reasoning] %s", decision.Reasoning))
					c.Signals = append(c.Signals, fmt.Sprintf("[Needs Research] %v", decision.NeedsResearch))

					if c.ID == "" {
						c.ID = merge.ResolveStableID(c)
					}
					compNodeID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, c.ID)

					parsedMeta := map[string]string{
						"website":      c.Website,
						"employees":    c.EmployeeCount,
						"industry":     c.Industry,
						"location":     c.Location,
						"headquarters": c.Headquarters,
					}

					journal := types.JournalEntry{
						CompanyName:      c.Name,
						LinkedInURL:      c.LinkedInURL,
						FoundByQuery:     "",
						DiscoverySources: c.DiscoverySources,
						CollectorURL:     c.LinkedInURL,
						FetchedAt:        time.Now(),
						ParsedMetadata:   parsedMeta,
						ExtractedSignals: c.Signals,
						Priority:         decision.Priority,
						Confidence:       decision.Confidence,
						Reasoning:        decision.Reasoning,
						NeedsResearch:    decision.NeedsResearch,
						GraphNodeID:      compNodeID,
					}

					results <- result{index: j.index, company: c, journal: journal}
				}
			}()
		}

		for i, comp := range enrichedCandidates {
			jobs <- job{index: i, company: comp}
		}
		close(jobs)

		wg.Wait()
		close(results)

		// Re-assemble in original order to preserve determinism
		finalMap := make(map[int]merge.CandidateCompany)
		journalMap := make(map[int]types.JournalEntry)
		for r := range results {
			finalMap[r.index] = r.company
			journalMap[r.index] = r.journal
		}

		for i := 0; i < len(enrichedCandidates); i++ {
			finalCompanies = append(finalCompanies, finalMap[i])
			journalEntries = append(journalEntries, journalMap[i])
		}

		finalBytes, _ := json.MarshalIndent(finalCompanies, "", "  ")
		_ = ioutil.WriteFile(prioritizationPath, finalBytes, 0644)

		journalBytes, _ := json.MarshalIndent(journalEntries, "", "  ")
		_ = ioutil.WriteFile(filepath.Join(checkpointDir, "journal.json"), journalBytes, 0644)
	}

	// --- Stage 9: Graph Output Assembly ---
	outputGraph := graph.NewKnowledgeGraph(marketGraph.Metadata.RootURL)
	outputGraph.Metadata.GraphVersion = "1.3.0"
	outputGraph.Metadata.EngineVersion = "4.1.0"
	outputGraph.Metadata.ModelName = e.cfg.ModelName

	for _, company := range finalCompanies {
		if company.ID == "" {
			company.ID = merge.ResolveStableID(company)
		}
		compNodeID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, company.ID)

		compNode := &graph.Node{
			ID:            compNodeID,
			Type:          graph.NodeTypeCandidateCompany,
			Value:         company.Name,
			CanonicalName: company.Name,
			Confidence:    80,
			Evidence:      company.Evidences,
			Properties: map[string]string{
				"name":                  company.Name,
				"linkedin_url":          company.LinkedInURL,
				"website":               company.Website,
				"about":                 company.About,
				"description":           company.Description,
				"industry":              company.Industry,
				"employee_count":        company.EmployeeCount,
				"followers":             company.Followers,
				"headquarters":          company.Headquarters,
				"location":              company.Location,
				"founded":               company.Founded,
				"company_type":          company.CompanyType,
				"specialities":          strings.Join(company.Specialities, ", "),
				"website_domain":        company.WebsiteDomain,
				"discovered_from":       strings.Join(company.DiscoverySources, ", "),
				"first_seen":            company.FirstSeen,
				"last_seen":             company.LastSeen,
				"last_updated":          company.LastUpdated,
				"discovery_count":       fmt.Sprintf("%d", company.DiscoveryCount),
				"unique_evidence_count": fmt.Sprintf("%d", company.UniqueEvidenceCount),
				"confidence_score":      fmt.Sprintf("%d", company.Confidence),
				"found_by":              strings.Join(company.DiscoverySources, ", "),
				"planner_queries":       strings.Join(company.PlannerQueries, ", "),
				"expanded_queries":      strings.Join(company.ExpandedQueries, ", "),
				"confidence_reasons":    strings.Join(company.ConfidenceReasons, ", "),
			},
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}

		evidenceBytes, _ := json.Marshal(company.Evidence)
		historyBytes, _ := json.Marshal(company.DiscoveryHistory)
		compNode.Properties["evidence"] = string(evidenceBytes)
		compNode.Properties["discovery_history"] = string(historyBytes)

		outputGraph.AddNode(compNode)

		// Discovered From relations
		for _, source := range company.DiscoverySources {
			srcNodeID := graph.GenerateNodeID(graph.NodeTypeDiscoverySource, source)
			srcNode := &graph.Node{
				ID:            srcNodeID,
				Type:          graph.NodeTypeDiscoverySource,
				Value:         source,
				CanonicalName: source,
				Confidence:    100,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
			}
			outputGraph.AddNode(srcNode)

			_ = outputGraph.AddRelationship(&graph.Relationship{
				ID:        graph.GenerateRelationshipID(compNodeID, srcNodeID, graph.RelTypeDiscoveredFrom),
				SourceID:  compNodeID,
				TargetID:  srcNodeID,
				Type:      graph.RelTypeDiscoveredFrom,
				CreatedAt: time.Now().UTC(),
			})
		}

		// Post evidence nodes
		for _, post := range company.Posts {
			postNodeID := graph.GenerateNodeID(graph.NodeTypeEvidence, post.URL)
			postNode := &graph.Node{
				ID:            postNodeID,
				Type:          graph.NodeTypeEvidence,
				Value:         post.URL,
				CanonicalName: "LinkedIn Post by " + post.Publisher,
				Confidence:    90,
				Properties: map[string]string{
					"post_url":       post.URL,
					"author":         post.Publisher,
					"publisher":      post.Publisher,
					"company":        post.Company,
					"timestamp":      post.Timestamp.Format(time.RFC3339),
					"text":           post.PostText,
					"media_exists":   fmt.Sprintf("%v", post.Media),
					"likes":          fmt.Sprintf("%d", post.Likes),
					"comments":       fmt.Sprintf("%d", post.Comments),
					"reposts":        fmt.Sprintf("%d", post.Reposts),
					"mentions":       strings.Join(post.Mentions, ", "),
					"external_links": strings.Join(post.ExternalLinks, ", "),
				},
				CreatedAt: time.Now().UTC(),
				UpdatedAt: time.Now().UTC(),
			}
			outputGraph.AddNode(postNode)

			_ = outputGraph.AddRelationship(&graph.Relationship{
				ID:        graph.GenerateRelationshipID(compNodeID, postNodeID, graph.RelTypeHasEvidence),
				SourceID:  compNodeID,
				TargetID:  postNodeID,
				Type:      graph.RelTypeHasEvidence,
				CreatedAt: time.Now().UTC(),
			})
		}

		// Signals nodes
		for _, sig := range company.Signals {
			sigNodeID := graph.GenerateNodeID(graph.NodeTypeDiscoverySignal, sig)
			sigNode := &graph.Node{
				ID:            sigNodeID,
				Type:          graph.NodeTypeDiscoverySignal,
				Value:         sig,
				CanonicalName: sig,
				Confidence:    85,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
			}
			outputGraph.AddNode(sigNode)

			_ = outputGraph.AddRelationship(&graph.Relationship{
				ID:        graph.GenerateRelationshipID(compNodeID, sigNodeID, graph.RelTypeHasSignal),
				SourceID:  compNodeID,
				TargetID:  sigNodeID,
				Type:      graph.RelTypeHasSignal,
				CreatedAt: time.Now().UTC(),
			})
		}
	}

	// Calculate metrics
	var totalEvidence int
	for _, c := range finalCompanies {
		totalEvidence += len(c.Evidence)
	}

	var rawCandidatesCount int
	for _, page := range rawPages {
		if page.Type == "company" {
			entity := parser.ParseCompany(page)
			nameClean := strings.ToLower(strings.TrimSpace(entity.Name))
			if nameClean == "" || nameClean == "unknown" || nameClean == "n/a" || nameClean == "post | linkedin" || nameClean == "linkedin" || nameClean == "generic author" {
				continue
			}
			rawCandidatesCount++
		} else {
			entity := parser.ParsePost(page)
			pubCompany := entity.Company
			if pubCompany == "" || strings.ToLower(pubCompany) == "unknown" {
				pubCompany = entity.Publisher
			}
			nameClean := strings.ToLower(strings.TrimSpace(pubCompany))
			if nameClean == "" || nameClean == "unknown" || nameClean == "n/a" || nameClean == "post | linkedin" || nameClean == "linkedin" || nameClean == "generic author" {
				continue
			}
			rawCandidatesCount++
		}
	}
	metrics.MergedCompanies = len(finalCompanies)
	metrics.DuplicateCompanies = rawCandidatesCount - len(finalCompanies)
	if metrics.DuplicateCompanies < 0 {
		metrics.DuplicateCompanies = 0
	}
	metrics.EvidenceAdded = totalEvidence
	if len(finalCompanies) > 0 {
		metrics.AverageEvidencePerCompany = float64(totalEvidence) / float64(len(finalCompanies))
	}

	metrics.TotalDuration = time.Since(pipelineStart)

	return &Result{
		Graph:   outputGraph,
		Metrics: metrics,
		Plan:    plan,
	}, nil
}

func addSignals(comp *merge.CandidateCompany, signals *extractor.ExtractedSignals) {
	if signals == nil {
		return
	}
	for _, sig := range signals.BuyingSignals {
		comp.Signals = appendUnique(comp.Signals, "[Buying Signal] "+sig)
	}
	for _, pain := range signals.PainPoints {
		comp.Signals = appendUnique(comp.Signals, "[Pain Point] "+pain)
	}
	for _, tech := range signals.Technologies {
		comp.Signals = appendUnique(comp.Signals, "[Tech Mentions] "+tech)
		if !contains(comp.Specialities, tech) {
			comp.Specialities = append(comp.Specialities, tech)
		}
	}
	for _, hire := range signals.Hiring {
		comp.Signals = appendUnique(comp.Signals, "[Hiring Event] "+hire)
	}
	for _, growth := range signals.Growth {
		comp.Signals = appendUnique(comp.Signals, "[Growth Event] "+growth)
	}
	for _, compName := range signals.Competitors {
		comp.Signals = appendUnique(comp.Signals, "[Competitor Mention] "+compName)
	}
	for _, useCase := range signals.UseCases {
		comp.Signals = appendUnique(comp.Signals, "[Use Case] "+useCase)
	}
}

func appendUnique(arr []string, term string) []string {
	for _, item := range arr {
		if strings.ToLower(strings.TrimSpace(item)) == strings.ToLower(strings.TrimSpace(term)) {
			return arr
		}
	}
	return append(arr, term)
}

func cleanDomain(website string) string {
	if website == "" {
		return ""
	}
	d := strings.ToLower(website)
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	d = strings.TrimPrefix(d, "www.")
	if idx := strings.Index(d, "/"); idx >= 0 {
		d = d[:idx]
	}
	return d
}

func contains(arr []string, term string) bool {
	term = strings.ToLower(strings.TrimSpace(term))
	for _, item := range arr {
		if strings.ToLower(strings.TrimSpace(item)) == term {
			return true
		}
	}
	return false
}
