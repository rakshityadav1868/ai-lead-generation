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
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/collector"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/navigator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/post"
	lsearch "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/expansion"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/adaptive"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/coverage"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/incremental"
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

	// Adaptive metrics
	DiscoveryIterations      int     `json:"discovery_iterations"`
	NewCompaniesPerIteration []int   `json:"new_companies_per_iteration"`
	PlannerEfficiency        float64 `json:"planner_efficiency"`
	AdaptiveQueriesGenerated int     `json:"adaptive_queries_generated"`
	AdaptiveCompaniesFound   int     `json:"adaptive_companies_found"`
	AdaptivePostsFound       int     `json:"adaptive_posts_found"`

	// Better Search Coverage Engine metrics
	SearchQueriesExecuted   int     `json:"search_queries_executed"`
	PagesSkipped            int     `json:"pages_skipped"`
	PagesSaved              int     `json:"pages_saved"`
	AverageCompaniesPerPage float64 `json:"average_companies_per_page"`
	DuplicateRate           float64 `json:"duplicate_rate"`
	CoverageEfficiency      float64 `json:"coverage_efficiency"`
	SearchBudgetUsed        int     `json:"search_budget_used"`
	SearchBudgetRemaining   int     `json:"search_budget_remaining"`

	// Incremental Discovery metrics
	NewCompanies        int     `json:"new_companies"`
	UpdatedCompanies    int     `json:"updated_companies"`
	UnchangedCompanies  int     `json:"unchanged_companies"`
	StaleCompanies      int     `json:"stale_companies"`
	IncrementalSavings  float64 `json:"incremental_savings"`
	CompaniesSkipped    int     `json:"companies_skipped"`
	GraphUpdates        int     `json:"graph_updates"`
	DiscoveryStateSize  int     `json:"discovery_state_size"`
}

type Result struct {
	Graph   *graph.KnowledgeGraph
	Metrics *PipelineMetrics
	Plan    *types.PlannerStrategy
}

type Engine struct {
	cfg                 Config
	planner             *planner.Planner
	navigator           *navigator.Navigator
	searchEngine        *lsearch.LinkedInSearchEngine
	companyCollector    *collector.CompanyCollector
	postCollector       *collector.PostCollector
	signalExtractor     *extractor.SignalExtractor
	qualificationEngine *qualification.LeadQualificationEngine
	logger              *slog.Logger
	resume              bool
	tabPool             *TabPool
	cache               *DiscoveryCache
	metricsTracker      *MetricsTracker
	globalSeen          map[string]bool
	globalSeenMu        sync.Mutex
	discoveredURLs      []types.DiscoveredURL
	discoveredMu        sync.Mutex
	rawPages            []types.RawPage
	pagesMu             sync.Mutex
}

func NewEngine(cfg Config, b browser.Browser, logger *slog.Logger, resume bool) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	nav := navigator.New(b, cfg.Search)

	cache := NewDiscoveryCache(cfg.CacheFilePath, cfg.CacheTTL)

	var pool *TabPool
	if b != nil {
		pool = NewTabPool(b, cfg.MaxBrowserTabs)
	}

	return &Engine{
		cfg:                 cfg,
		planner:             planner.New(cfg.LLMProvider),
		navigator:           nav,
		searchEngine:        lsearch.New(nav, cfg.DebugBrowser),
		companyCollector:    collector.NewCompanyCollector(nav, cfg.DebugBrowser),
		postCollector:       collector.NewPostCollector(nav, cfg.DebugBrowser),
		signalExtractor:     extractor.New(cfg.LLMProvider),
		qualificationEngine: qualification.New(cfg.LLMProvider),
		logger:              logger,
		resume:              resume,
		tabPool:             pool,
		cache:               cache,
		metricsTracker:      GlobalTracker,
		globalSeen:          make(map[string]bool),
	}
}

func (e *Engine) Run(ctx context.Context, marketGraph *graph.KnowledgeGraph, businessGraph *graph.KnowledgeGraph) (*Result, error) {
	if marketGraph == nil {
		return nil, fmt.Errorf("discovery engine: input market graph is nil")
	}

	pipelineStart := time.Now()
	metrics := &PipelineMetrics{}

	// Incremental Run Metadata counters
	var runID string = time.Now().Format("run_20060102_150405")
	var newCount, updatedCount, unchangedCount, staleCount int

	// Ensure checkpoint directory exists
	checkpointDir := ".discovery"
	_ = os.MkdirAll(checkpointDir, 0755)

	// Incremental State Store
	incStatePath := filepath.Join(checkpointDir, "discovery_state.json")
	var incState *incremental.DiscoveryState
	if e.cfg.IncrementalDiscoveryEnabled {
		if s, sErr := incremental.LoadDiscoveryState(incStatePath); sErr == nil {
			incState = s
			e.logger.Info("loaded_previous_discovery_state", "companies", len(incState.Companies))
		}
	}
	if incState == nil {
		incState = incremental.NewDiscoveryState()
	}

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
		e.metricsTracker.PlannerStart = time.Now()
		plan, err = e.planner.Plan(ctx, marketGraph, businessGraph)
		e.metricsTracker.PlannerEnd = time.Now()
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

		e.metricsTracker.ExpansionStart = time.Now()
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
		e.metricsTracker.ExpansionEnd = time.Now()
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
	trackerPath := filepath.Join(checkpointDir, "query_performance.json")
	var tracker *coverage.QueryPerformanceTracker
	if e.resume {
		if t, tErr := coverage.LoadTrackerFromFile(trackerPath); tErr == nil {
			tracker = t
			e.logger.Info("resuming_query_performance_tracker_from_checkpoint")
		}
	}
	if tracker == nil {
		tracker = coverage.NewTracker()
	}

	maxPagesPerQuery := e.cfg.MaximumPagesPerQuery
	if plan.SearchBudget.MaxPagesPerQuery > 0 {
		maxPagesPerQuery = plan.SearchBudget.MaxPagesPerQuery
	}

	// Initialize SearchBudgetManager
	var maxPagesBudget int
	if e.cfg.MaximumPages > 0 {
		maxPagesBudget = e.cfg.MaximumPages
	} else {
		maxPagesBudget = 100 // default global pages budget
	}
	var maxQueriesBudget int
	if e.cfg.MaximumQueries > 0 {
		maxQueriesBudget = e.cfg.MaximumQueries
	} else {
		maxQueriesBudget = 100 // default global queries budget
	}
	var maxRuntimeBudget time.Duration
	if e.cfg.MaximumRuntime > 0 {
		maxRuntimeBudget = e.cfg.MaximumRuntime
	} else {
		maxRuntimeBudget = 10 * time.Minute
	}

	budgetManager := coverage.NewBudgetManager(
		maxQueriesBudget,
		maxPagesBudget,
		maxRuntimeBudget,
		e.cfg.SearchBudgetStrategy,
		e.cfg.MinimumPagesPerQuery,
		maxPagesPerQuery,
		e.cfg.MinimumCompaniesPerPage,
	)

	// Global seen URLs registry
	globalSeen := make(map[string]bool)
	var globalSeenMu sync.Mutex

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
				for _, u := range discoveredURLs {
					norm := normalizer.NormalizeURL(u.URL)
					if norm != "" {
						globalSeen[norm] = true
					}
				}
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
		var err error
		discoveredURLs, rawPages, err = e.executeSearchAndCollect(
			ctx,
			plan.CompanyQueries,
			plan.PostQueries,
			tracker,
			budgetManager,
			globalSeen,
			&globalSeenMu,
			metrics,
		)
		if err != nil {
			return nil, err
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

	// --- Stage 4 & 5: Detail Collection (Resumable path) ---
	if len(rawPages) == 0 && len(discoveredURLs) > 0 {
		e.logger.Info("Starting Detail Collection for Resumed Search")
		companyURLs := make([]types.DiscoveredURL, 0)
		postURLs := make([]types.DiscoveredURL, 0)
		for _, item := range normalizedURLsMap {
			if item.Type == "company" {
				companyURLs = append(companyURLs, item)
			} else {
				postURLs = append(postURLs, item)
			}
		}

		compTab, _ := e.navigator.Browser().NewTab()
		defer compTab.Close()
		postTab, _ := e.navigator.Browser().NewTab()
		defer postTab.Close()

		compCollector := collector.NewCompanyCollector(navigator.New(compTab, e.cfg.Search), e.cfg.DebugBrowser)
		postCollector := collector.NewPostCollector(navigator.New(postTab, e.cfg.Search), e.cfg.DebugBrowser)

		for _, item := range companyURLs {
			e.logger.Info("Collecting Company (Resume)", "url", item.URL)
			page, cErr := compCollector.Collect(ctx, item.URL, item.SourceQuery)
			if cErr == nil {
				page.ParentQuery = item.ParentQuery
				page.ExpansionType = item.ExpansionType
				page.PlannerCategory = item.PlannerCategory
				rawPages = append(rawPages, *page)
				metrics.CompaniesCollected++
			}
		}
		for _, item := range postURLs {
			e.logger.Info("Collecting Post (Resume)", "url", item.URL)
			page, pErr := postCollector.Collect(ctx, item.URL, item.SourceQuery)
			if pErr == nil {
				page.ParentQuery = item.ParentQuery
				page.ExpansionType = item.ExpansionType
				page.PlannerCategory = item.PlannerCategory
				rawPages = append(rawPages, *page)
				metrics.PostsCollected++
			}
		}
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
		mergedCandidates = e.parseAndMerge(ctx, rawPages)
		mergeBytes, _ := json.MarshalIndent(mergedCandidates, "", "  ")
		_ = os.WriteFile(mergePath, mergeBytes, 0644)
	}

	// --- Stage 6.5: Adaptive Discovery Loop ---
	var memory *adaptive.DiscoveryMemory
	if e.cfg.AdaptiveDiscoveryEnabled {
		e.logger.Info("Starting Adaptive Discovery Engine")

		if e.resume {
			if loadedMem, err := adaptive.LoadMemoryFromFile(filepath.Join(checkpointDir, "adaptive_memory.json")); err == nil {
				memory = loadedMem
				e.logger.Info("resumed_adaptive_memory_from_checkpoint", "iterations", memory.CompletedIterations)
			}
		}

		if memory == nil {
			memory = adaptive.NewDiscoveryMemory()
			memory.CompletedIterations = 0

			// Populate memory with initial run info
			for _, q := range plan.CompanyQueries {
				memory.PlannerQueries = append(memory.PlannerQueries, q.Query)
				memory.ExpandedQueries = append(memory.ExpandedQueries, q.Query)
				memory.SearchedQueries = append(memory.SearchedQueries, q.Query)
				if q.Category != "" && !contains(memory.SearchedCategories, q.Category) {
					memory.SearchedCategories = append(memory.SearchedCategories, q.Category)
				}
			}
			for _, q := range plan.PostQueries {
				memory.PlannerQueries = append(memory.PlannerQueries, q.Query)
				memory.ExpandedQueries = append(memory.ExpandedQueries, q.Query)
				memory.SearchedQueries = append(memory.SearchedQueries, q.Query)
				if q.Category != "" && !contains(memory.SearchedCategories, q.Category) {
					memory.SearchedCategories = append(memory.SearchedCategories, q.Category)
				}
			}
		}

		// Update discovered companies list
		memory.DiscoveredCompanies = nil
		memory.DiscoveredURLs = nil
		for _, c := range mergedCandidates {
			memory.DiscoveredCompanies = append(memory.DiscoveredCompanies, c.Name)
			if c.LinkedInURL != "" {
				memory.DiscoveredURLs = append(memory.DiscoveredURLs, c.LinkedInURL)
			}
		}

		// Initial coverage analysis
		analyzer := adaptive.NewCoverageAnalyzer()
		coverage := analyzer.Analyze(mergedCandidates, plan)

		// Set initial metrics
		metrics.DiscoveryIterations = memory.CompletedIterations
		metrics.NewCompaniesPerIteration = []int{len(mergedCandidates)}

		// Build page URL to source query map
		pageQueryMap := make(map[string]string)
		for _, page := range rawPages {
			pageQueryMap[strings.ToLower(strings.TrimSpace(page.URL))] = page.SourceQuery
		}

		// Set initial queries metrics
		for _, q := range memory.SearchedQueries {
			compsFound := 0
			postsFound := 0
			for _, c := range mergedCandidates {
				if contains(c.DiscoveredFromQueries, q) {
					compsFound++
				}
				for _, post := range c.Posts {
					if pageQueryMap[strings.ToLower(strings.TrimSpace(post.URL))] == q {
						postsFound++
					}
				}
			}
			memory.QueryMetrics[q] = adaptive.QueryEffectiveness{
				Query:          q,
				CompaniesFound: compsFound,
				PostsFound:     postsFound,
			}
			if compsFound == 0 && postsFound == 0 && !contains(memory.FailedQueries, q) {
				memory.FailedQueries = append(memory.FailedQueries, q)
			}
		}

		adaptivePlanner := adaptive.NewAdaptivePlanner(e.cfg.LLMProvider)
		expansionEngine := expansion.NewEngine(
			e.cfg.LLMProvider,
			e.cfg.MaxTotalCompanyQueries,
			e.cfg.MaxTotalPostQueries,
			e.cfg.MinConfidenceThreshold,
			e.cfg.MaxDiversityConcentration,
		)

		previousCompanyCount := len(mergedCandidates)

		for memory.CompletedIterations < e.cfg.MaxAdaptiveIterations {
			iterationNum := memory.CompletedIterations + 1

			// 1. Check Stop Conditions
			if len(memory.SearchedQueries) >= e.cfg.MaximumQueries {
				e.logger.Info("Stop condition met: Maximum queries limit reached", "searched", len(memory.SearchedQueries), "limit", e.cfg.MaximumQueries)
				break
			}
			if time.Since(pipelineStart) >= e.cfg.MaximumRuntime {
				e.logger.Info("Stop condition met: Maximum runtime limit reached", "duration", time.Since(pipelineStart), "limit", e.cfg.MaximumRuntime)
				break
			}

			e.logger.Info(fmt.Sprintf("Iteration %d starting...", iterationNum))

			// 2. Generate Adaptive Strategy
			adaptivePlan, err := adaptivePlanner.Plan(ctx, marketGraph, businessGraph, plan, coverage, memory)
			if err != nil {
				e.logger.Error("adaptive_planning_failed_stopping_loop", "error", err)
				break
			}

			if len(adaptivePlan.CompanyQueries) == 0 && len(adaptivePlan.PostQueries) == 0 {
				e.logger.Info("Stop condition met: Adaptive planner generated 0 new queries")
				break
			}

			metrics.AdaptiveQueriesGenerated += len(adaptivePlan.CompanyQueries) + len(adaptivePlan.PostQueries)

			// 3. Expand Queries
			expAdaptivePlan, _, err := expansionEngine.Expand(ctx, adaptivePlan)
			if err != nil {
				e.logger.Error("adaptive_expansion_failed_stopping_loop", "error", err)
				break
			}

			// 4. Filter searched/duplicate queries
			var nextCompanyQueries []types.QueryStrategy
			for _, cq := range expAdaptivePlan.CompanyQueries {
				if !contains(memory.SearchedQueries, cq.Query) {
					nextCompanyQueries = append(nextCompanyQueries, cq)
					memory.ExpandedQueries = append(memory.ExpandedQueries, cq.Query)
				}
			}
			var nextPostQueries []types.QueryStrategy
			for _, pq := range expAdaptivePlan.PostQueries {
				if !contains(memory.SearchedQueries, pq.Query) {
					nextPostQueries = append(nextPostQueries, pq)
					memory.ExpandedQueries = append(memory.ExpandedQueries, pq.Query)
				}
			}

			if len(nextCompanyQueries) == 0 && len(nextPostQueries) == 0 {
				e.logger.Info("Stop condition met: All generated queries were already searched")
				break
			}

			// 5. Run Search & Collect
			newURLs, newPages, err := e.executeSearchAndCollect(
				ctx,
				nextCompanyQueries,
				nextPostQueries,
				tracker,
				budgetManager,
				globalSeen,
				&globalSeenMu,
				metrics,
			)
			if err != nil {
				e.logger.Error("adaptive_search_collect_failed_stopping_loop", "error", err)
				break
			}

			for _, u := range newURLs {
				if u.Type == "company" {
					metrics.CompaniesFound++
					metrics.AdaptiveCompaniesFound++
				} else {
					metrics.PostsFound++
					metrics.AdaptivePostsFound++
				}
			}

			rawPages = append(rawPages, newPages...)
			discoveredURLs = append(discoveredURLs, newURLs...)

			// Register searched queries in memory
			for _, cq := range nextCompanyQueries {
				memory.SearchedQueries = append(memory.SearchedQueries, cq.Query)
				if cq.Category != "" && !contains(memory.SearchedCategories, cq.Category) {
					memory.SearchedCategories = append(memory.SearchedCategories, cq.Category)
				}
			}
			for _, pq := range nextPostQueries {
				memory.SearchedQueries = append(memory.SearchedQueries, pq.Query)
				if pq.Category != "" && !contains(memory.SearchedCategories, pq.Category) {
					memory.SearchedCategories = append(memory.SearchedCategories, pq.Category)
				}
			}

			// 6. Merge Results
			mergedCandidates = e.parseAndMerge(ctx, rawPages)

			// Rebuild page query map
			for _, page := range rawPages {
				pageQueryMap[strings.ToLower(strings.TrimSpace(page.URL))] = page.SourceQuery
			}

			newCompanyCount := len(mergedCandidates) - previousCompanyCount

			e.logger.Info(fmt.Sprintf("Iteration %d complete: Companies Found: %d | New Companies: %d", iterationNum, len(mergedCandidates), newCompanyCount))

			memory.CompletedIterations = iterationNum
			metrics.DiscoveryIterations = iterationNum
			metrics.NewCompaniesPerIteration = append(metrics.NewCompaniesPerIteration, newCompanyCount)

			// Update query metrics and failed queries
			for _, cq := range nextCompanyQueries {
				compsFound := 0
				postsFound := 0
				for _, c := range mergedCandidates {
					if contains(c.DiscoveredFromQueries, cq.Query) {
						compsFound++
					}
					for _, post := range c.Posts {
						if pageQueryMap[strings.ToLower(strings.TrimSpace(post.URL))] == cq.Query {
							postsFound++
						}
					}
				}
				memory.QueryMetrics[cq.Query] = adaptive.QueryEffectiveness{
					Query:          cq.Query,
					CompaniesFound: compsFound,
					PostsFound:     postsFound,
				}
				if compsFound == 0 && postsFound == 0 && !contains(memory.FailedQueries, cq.Query) {
					memory.FailedQueries = append(memory.FailedQueries, cq.Query)
				}
			}
			for _, pq := range nextPostQueries {
				compsFound := 0
				postsFound := 0
				for _, c := range mergedCandidates {
					if contains(c.DiscoveredFromQueries, pq.Query) {
						compsFound++
					}
					for _, post := range c.Posts {
						if pageQueryMap[strings.ToLower(strings.TrimSpace(post.URL))] == pq.Query {
							postsFound++
						}
					}
				}
				memory.QueryMetrics[pq.Query] = adaptive.QueryEffectiveness{
					Query:          pq.Query,
					CompaniesFound: compsFound,
					PostsFound:     postsFound,
				}
				if compsFound == 0 && postsFound == 0 && !contains(memory.FailedQueries, pq.Query) {
					memory.FailedQueries = append(memory.FailedQueries, pq.Query)
				}
			}

			memory.DiscoveredCompanies = nil
			memory.DiscoveredURLs = nil
			for _, c := range mergedCandidates {
				memory.DiscoveredCompanies = append(memory.DiscoveredCompanies, c.Name)
				if c.LinkedInURL != "" {
					memory.DiscoveredURLs = append(memory.DiscoveredURLs, c.LinkedInURL)
				}
			}

			// Value-based stop condition
			if newCompanyCount < e.cfg.MinimumNewCompanies {
				e.logger.Info("Stop condition met: Marginal yield (new companies discovered) below threshold", "new", newCompanyCount, "threshold", e.cfg.MinimumNewCompanies)
				break
			}

			coverage = analyzer.Analyze(mergedCandidates, plan)
			previousCompanyCount = len(mergedCandidates)

			// Overwrite checkpoints
			checkpointMergePath := filepath.Join(checkpointDir, "merge.json")
			mergeBytes, _ := json.MarshalIndent(mergedCandidates, "", "  ")
			_ = os.WriteFile(checkpointMergePath, mergeBytes, 0644)

			checkpointCollectorPath := filepath.Join(checkpointDir, "collector.json")
			pagesBytes, _ := json.MarshalIndent(rawPages, "", "  ")
			_ = os.WriteFile(checkpointCollectorPath, pagesBytes, 0644)

			checkpointSearchPath := filepath.Join(checkpointDir, "search.json")
			urlsBytes, _ := json.MarshalIndent(discoveredURLs, "", "  ")
			_ = os.WriteFile(checkpointSearchPath, urlsBytes, 0644)

			_ = memory.SaveToFile(filepath.Join(checkpointDir, "adaptive_memory.json"))
		}

		totalQueries := len(memory.SearchedQueries)
		if totalQueries > 0 {
			metrics.PlannerEfficiency = float64(len(mergedCandidates)) / float64(totalQueries)
		}
	}

	// --- Incremental Discovery Change Detection ---
	var newCandidates []merge.CandidateCompany
	var updatedCandidates []merge.CandidateCompany

	// Mapping from stable ID to classified CompanyState
	unchangedMap := make(map[string]incremental.CompanyState)

	if e.cfg.IncrementalDiscoveryEnabled && incState != nil {
		e.logger.Info("performing_incremental_change_detection", "total_candidates", len(mergedCandidates))
		for _, c := range mergedCandidates {
			if c.ID == "" {
				c.ID = merge.ResolveStableID(c)
			}
			fp := incremental.GenerateFingerprint(c)

			existingState, found := incState.FindCompany(c)
			if !found {
				// NEW Company
				cState := incremental.CompanyState{
					ID:             c.ID,
					Name:           c.Name,
					LinkedInURL:    c.LinkedInURL,
					Website:        c.Website,
					DiscoveryDate:  time.Now(),
					LastSeen:       time.Now(),
					LastUpdated:    time.Now(),
					DiscoveryCount: 1,
					Fingerprint:    fp,
					CompanyRecord:  c,
					Status:         "NEW",
					History: []incremental.DiscoveryEvent{
						{
							Timestamp: time.Now(),
							Query:     strings.Join(c.DiscoveredFromQueries, ", "),
							Source:    strings.Join(c.DiscoverySources, ", "),
							RunID:     runID,
						},
					},
				}
				incState.UpsertCompany(cState)
				newCandidates = append(newCandidates, c)
				newCount++
			} else {
				// Company existed previously
				if existingState.Fingerprint != fp {
					// UPDATED Company
					existingState.LastSeen = time.Now()
					existingState.LastUpdated = time.Now()
					existingState.DiscoveryCount++
					existingState.Fingerprint = fp
					existingState.Status = "UPDATED"
					existingState.CompanyRecord = c
					existingState.History = append(existingState.History, incremental.DiscoveryEvent{
						Timestamp: time.Now(),
						Query:     strings.Join(c.DiscoveredFromQueries, ", "),
						Source:    strings.Join(c.DiscoverySources, ", "),
						RunID:     runID,
					})
					incState.UpsertCompany(existingState)
					updatedCandidates = append(updatedCandidates, c)
					updatedCount++
				} else {
					// UNCHANGED Company
					existingState.LastSeen = time.Now()
					existingState.DiscoveryCount++
					existingState.Status = "UNCHANGED"
					existingState.History = append(existingState.History, incremental.DiscoveryEvent{
						Timestamp: time.Now(),
						Query:     strings.Join(c.DiscoveredFromQueries, ", "),
						Source:    strings.Join(c.DiscoverySources, ", "),
						RunID:     runID,
					})
					incState.UpsertCompany(existingState)
					unchangedMap[c.ID] = existingState
					unchangedCount++
				}
			}
		}

		// Run Stale Company Detection on all other companies in state that weren't seen in this run
		staleCount = incState.DetectStaleCompanies(time.Now(), e.cfg.CompanyStaleAfter)

		// Record metrics
		metrics.NewCompanies = newCount
		metrics.UpdatedCompanies = updatedCount
		metrics.UnchangedCompanies = unchangedCount
		metrics.StaleCompanies = staleCount
		metrics.CompaniesSkipped = unchangedCount
		if len(mergedCandidates) > 0 {
			metrics.IncrementalSavings = float64(unchangedCount) / float64(len(mergedCandidates))
		}
		metrics.DiscoveryStateSize = len(incState.Companies)

		e.logger.Info("incremental_classification_results",
			"new", newCount,
			"updated", updatedCount,
			"unchanged", unchangedCount,
			"stale", staleCount,
			"savings", fmt.Sprintf("%.1f%%", metrics.IncrementalSavings*100.0),
		)
	} else {
		// If incremental discovery is disabled, process everything as NEW
		newCandidates = mergedCandidates
		newCount = len(mergedCandidates)
	}

	// Prepare candidates list that need downstream LLM processing
	var toProcessCandidates []merge.CandidateCompany
	toProcessCandidates = append(toProcessCandidates, newCandidates...)
	toProcessCandidates = append(toProcessCandidates, updatedCandidates...)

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
		if len(toProcessCandidates) > 0 {
			e.logger.Info("extracting_signals_started", "count", len(toProcessCandidates))

			type job struct {
				index   int
				company merge.CandidateCompany
			}
			type result struct {
				index   int
				company merge.CandidateCompany
			}

			jobs := make(chan job, len(toProcessCandidates))
			results := make(chan result, len(toProcessCandidates))

			var wg sync.WaitGroup
			concurrency := 5

			for w := 0; w < concurrency; w++ {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for j := range jobs {
						c := j.company

						e.logger.Info("extracting_signals_for_company",
							"progress", fmt.Sprintf("%d/%d", j.index+1, len(toProcessCandidates)),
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
						results <- result{index: j.index, company: c}
					}
				}()
			}

			for i, comp := range toProcessCandidates {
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

			for i := 0; i < len(toProcessCandidates); i++ {
				enrichedCandidates = append(enrichedCandidates, enrichedMap[i])
			}
		}

		signalsBytes, _ := json.MarshalIndent(enrichedCandidates, "", "  ")
		_ = ioutil.WriteFile(signalsPath, signalsBytes, 0644)
	}

	// --- Stage 8: Prioritization (Resumable) ---
	var finalProcessedCompanies []merge.CandidateCompany
	var processedJournalEntries []types.JournalEntry
	prioritizationPath := filepath.Join(checkpointDir, "prioritization.json")

	if e.resume {
		if data, err := ioutil.ReadFile(prioritizationPath); err == nil {
			var loadedFinal []merge.CandidateCompany
			if err := json.Unmarshal(data, &loadedFinal); err == nil {
				finalProcessedCompanies = loadedFinal
				e.logger.Info("resuming_prioritizations_from_checkpoint", "count", len(finalProcessedCompanies))
			}
		}
	}

	if len(finalProcessedCompanies) == 0 {
		if len(enrichedCandidates) > 0 {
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

						var evs []qualification.Evidence
						for _, ev := range c.Evidences {
							evs = append(evs, qualification.Evidence{
								PageURL:    ev.PageURL,
								PageType:   ev.PageType,
								Snippet:    ev.Snippet,
								Confidence: ev.Confidence,
							})
						}
						for _, post := range c.Posts {
							evs = append(evs, qualification.Evidence{
								PageURL:    post.URL,
								PageType:   "post",
								Snippet:    post.PostText,
								Confidence: 70,
							})
						}

						qInput := qualification.QualificationInput{
							BusinessDescription: plan.VendorSummary,
							ICP:                 plan.CustomerUnderstanding,
							Company: qualification.CompanySummary{
								Name:        c.Name,
								LinkedInURL: c.LinkedInURL,
								Website:     c.Website,
								About:       c.About,
								Description: c.Description,
								Industry:    c.Industry,
								Employees:   c.EmployeeCount,
								Location:    c.Location,
								Specialties: c.Specialities,
							},
							Evidence: evs,
						}

						decision, pErr := e.qualificationEngine.EvaluateCompany(ctx, qInput)
						if pErr != nil {
							e.logger.Error("qualification_evaluation_failed", "company", c.Name, "error", pErr)
							decision = &qualification.QualificationResult{
								Decision:           qualification.LowPriority,
								Confidence:          50,
								QualificationScore: 40,
								Reasoning:           "Qualification evaluation failed.",
								NeedsHumanReview:   true,
							}
						}

						// Add prioritization/qualification fields directly to company signals/meta
						c.Signals = append(c.Signals, fmt.Sprintf("[Qualification Score] %d/100", decision.QualificationScore))
						c.Signals = append(c.Signals, fmt.Sprintf("[Confidence] %d/100", decision.Confidence))
						c.Signals = append(c.Signals, fmt.Sprintf("[Decision] %s", decision.Decision))
						if len(decision.BuyingSignals) > 0 {
							c.Signals = append(c.Signals, fmt.Sprintf("[Buying Signals] %s", strings.Join(decision.BuyingSignals, ", ")))
						}
						if len(decision.NegativeSignals) > 0 {
							c.Signals = append(c.Signals, fmt.Sprintf("[Negative Signals] %s", strings.Join(decision.NegativeSignals, ", ")))
						}
						c.Signals = append(c.Signals, fmt.Sprintf("[Reasoning] %s", decision.Reasoning))
						c.Signals = append(c.Signals, fmt.Sprintf("[Needs Human Review] %v", decision.NeedsHumanReview))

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

						legacyPriority := decision.QualificationScore
						legacyNeedsResearch := decision.ShouldResearch()

						journal := types.JournalEntry{
							CompanyName:      c.Name,
							LinkedInURL:      c.LinkedInURL,
							FoundByQuery:     "",
							DiscoverySources: c.DiscoverySources,
							CollectorURL:     c.LinkedInURL,
							FetchedAt:        time.Now(),
							ParsedMetadata:   parsedMeta,
							ExtractedSignals: c.Signals,
							Priority:         legacyPriority,
							Confidence:       decision.Confidence,
							Reasoning:        decision.Reasoning,
							NeedsResearch:    legacyNeedsResearch,
							GraphNodeID:      compNodeID,

							// Qualification Engine fields
							QualificationScore: decision.QualificationScore,
							Decision:           string(decision.Decision),
							BuyingSignals:      decision.BuyingSignals,
							NegativeSignals:    decision.NegativeSignals,
							NeedsHumanReview:   decision.NeedsHumanReview,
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
				finalProcessedCompanies = append(finalProcessedCompanies, finalMap[i])
				processedJournalEntries = append(processedJournalEntries, journalMap[i])
			}
		}

		finalBytes, _ := json.MarshalIndent(finalProcessedCompanies, "", "  ")
		_ = ioutil.WriteFile(prioritizationPath, finalBytes, 0644)

		journalBytes, _ := json.MarshalIndent(processedJournalEntries, "", "  ")
		_ = ioutil.WriteFile(filepath.Join(checkpointDir, "journal.json"), journalBytes, 0644)
	}

	// Reconstruct final companies list and journal entries by blending processed and unchanged ones
	var finalCompanies []merge.CandidateCompany
	var journalEntries []types.JournalEntry

	finalCompanies = append(finalCompanies, finalProcessedCompanies...)
	journalEntries = append(journalEntries, processedJournalEntries...)

	if e.cfg.IncrementalDiscoveryEnabled && incState != nil {
		for _, unchangedState := range unchangedMap {
			finalCompanies = append(finalCompanies, unchangedState.CompanyRecord)

			compNodeID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, unchangedState.CompanyRecord.ID)
			parsedMeta := map[string]string{
				"website":      unchangedState.CompanyRecord.Website,
				"employees":    unchangedState.CompanyRecord.EmployeeCount,
				"industry":     unchangedState.CompanyRecord.Industry,
				"location":     unchangedState.CompanyRecord.Location,
				"headquarters": unchangedState.CompanyRecord.Headquarters,
			}

			// Parse qualification decision from signals
			legacyPriority := 50
			decisionStr := "LOW_PRIORITY"
			for _, s := range unchangedState.CompanyRecord.Signals {
				if strings.HasPrefix(s, "[Qualification Score] ") {
					var val int
					if _, scanErr := fmt.Sscanf(s, "[Qualification Score] %d/100", &val); scanErr == nil {
						legacyPriority = val
					}
				}
				if strings.HasPrefix(s, "[Decision] ") {
					decisionStr = strings.TrimPrefix(s, "[Decision] ")
				}
			}

			journalEntries = append(journalEntries, types.JournalEntry{
				CompanyName:        unchangedState.CompanyRecord.Name,
				LinkedInURL:        unchangedState.CompanyRecord.LinkedInURL,
				FoundByQuery:       "",
				DiscoverySources:   unchangedState.CompanyRecord.DiscoverySources,
				CollectorURL:       unchangedState.CompanyRecord.LinkedInURL,
				FetchedAt:          time.Now(),
				ParsedMetadata:     parsedMeta,
				ExtractedSignals:   unchangedState.CompanyRecord.Signals,
				Priority:           legacyPriority,
				Reasoning:          "Retrieved from persistent discovery state (UNCHANGED).",
				GraphNodeID:        compNodeID,
				QualificationScore: legacyPriority,
				Decision:           decisionStr,
			})
		}

		// Update incState with fully enriched company records
		for _, fc := range finalProcessedCompanies {
			if existingState, found := incState.Companies[fc.ID]; found {
				existingState.CompanyRecord = fc
				incState.UpsertCompany(existingState)
			}
		}

		// Persist state to state path
		if e.cfg.PersistDiscoveryState {
			_ = incState.SaveToFile(incStatePath)
		}
	}

	// Update query metrics with qualified company counts
	if e.cfg.AdaptiveDiscoveryEnabled && memory != nil {
		for q, qm := range memory.QueryMetrics {
			qualifiedCount := 0
			for _, c := range finalCompanies {
				if contains(c.DiscoveredFromQueries, q) {
					if isQualified(c) {
						qualifiedCount++
					}
				}
			}
			qm.QualifiedCompanies = qualifiedCount
			memory.QueryMetrics[q] = qm
		}
		_ = memory.SaveToFile(filepath.Join(checkpointDir, "adaptive_memory.json"))
	}

	// --- Stage 9: Graph Output Assembly ---
	outputGraph := graph.NewKnowledgeGraph(marketGraph.Metadata.RootURL)
	if e.cfg.IncrementalDiscoveryEnabled && fileExists(e.cfg.OutputGraphPath) {
		if fileData, fileErr := os.ReadFile(e.cfg.OutputGraphPath); fileErr == nil {
			var loadedGraph graph.KnowledgeGraph
			if jsonErr := json.Unmarshal(fileData, &loadedGraph); jsonErr == nil {
				if loadedGraph.Nodes == nil {
					loadedGraph.Nodes = make(map[string]*graph.Node)
				}
				outputGraph = &loadedGraph
				metrics.GraphUpdates = len(finalCompanies)
				e.logger.Info("loaded_previous_discovery_graph_for_delta_updates", "nodes", len(outputGraph.Nodes), "edges", len(outputGraph.Relationships))
			}
		}
	}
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
			entity, err := parser.ParseCompany(page)
			if err != nil || entity == nil {
				continue
			}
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

	// Set Search Coverage Engine Metrics
	if budgetManager != nil {
		qExec, pSkip, pSaved := budgetManager.GetMetrics()
		metrics.SearchQueriesExecuted = qExec
		metrics.PagesSkipped = pSkip
		metrics.PagesSaved = pSaved
		metrics.SearchBudgetUsed = budgetManager.PagesCrawled()
		metrics.SearchBudgetRemaining = budgetManager.RemainingPages()

		if metrics.SearchBudgetUsed > 0 {
			metrics.AverageCompaniesPerPage = float64(metrics.CompaniesFound) / float64(metrics.SearchBudgetUsed)
			metrics.CoverageEfficiency = float64(metrics.CompaniesFound) / float64(metrics.SearchBudgetUsed)
		}

		if tracker != nil {
			var totalComp, totalDup int
			for _, p := range tracker.Performance {
				totalComp += p.Companies
				totalDup += p.Duplicates
			}
			if (totalComp + totalDup) > 0 {
				metrics.DuplicateRate = float64(totalDup) / float64(totalComp+totalDup)
			}
			_ = tracker.SaveToFile(trackerPath)
		}
	}

	metrics.TotalDuration = time.Since(pipelineStart)

	if e.cfg.IncrementalDiscoveryEnabled && incState != nil {
		queryCount := 0
		if memory != nil {
			queryCount = len(memory.SearchedQueries)
		} else if plan != nil {
			queryCount = len(plan.CompanyQueries) + len(plan.PostQueries)
		}

		meta := incremental.RunMetadata{
			RunID:          runID,
			Started:        pipelineStart,
			Finished:       time.Now(),
			Duration:       time.Since(pipelineStart).String(),
			CompaniesFound: len(mergedCandidates),
			New:            newCount,
			Updated:        updatedCount,
			Unchanged:      unchangedCount,
			Stale:          staleCount,
			Queries:        queryCount,
			Runtime:        time.Since(pipelineStart),
			LLMCost:        0,
		}
		_ = incremental.AppendRunMetadata(filepath.Join(checkpointDir, "runs.json"), meta)
	}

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
	d := strings.ToLower(strings.TrimSpace(website))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	d = strings.TrimPrefix(d, "www.")
	if idx := strings.IndexAny(d, "/?#"); idx >= 0 {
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

func (e *Engine) executeSearchAndCollect(
	ctx context.Context,
	companyQueries []types.QueryStrategy,
	postQueries []types.QueryStrategy,
	tracker *coverage.QueryPerformanceTracker,
	budgetManager *coverage.SearchBudgetManager,
	globalSeen map[string]bool,
	globalSeenMu *sync.Mutex,
	metrics *PipelineMetrics,
) ([]types.DiscoveredURL, []types.RawPage, error) {
	numWorkers := e.cfg.WorkerCount
	if numWorkers < 10 {
		numWorkers = 10
	}

	compSearchCount := numWorkers / 4
	if compSearchCount < 1 { compSearchCount = 1 }
	postSearchCount := numWorkers / 4
	if postSearchCount < 1 { postSearchCount = 1 }
	compCollectCount := numWorkers / 4
	if compCollectCount < 1 { compCollectCount = 1 }
	postCollectCount := numWorkers - compSearchCount - postSearchCount - compCollectCount
	if postCollectCount < 1 { postCollectCount = 1 }

	totalTabs := compSearchCount + postSearchCount + compCollectCount + postCollectCount
	e.logger.Info(fmt.Sprintf("Starting Concurrent %d-Tab Search & Collect", totalTabs), "company_queries", len(companyQueries), "post_queries", len(postQueries))
	searchStart := time.Now()

	var discoveredURLs []types.DiscoveredURL
	var rawPages []types.RawPage

	var discoveredMu sync.Mutex
	var pagesMu sync.Mutex

	companyURLsChan := make(chan types.DiscoveredURL, 1000)
	postURLsChan := make(chan types.DiscoveredURL, 1000)

	// 1. Company Search
	compSearchEngines := make([]*lsearch.LinkedInSearchEngine, compSearchCount)
	for i := 0; i < compSearchCount; i++ {
		tab, err := e.navigator.Browser().NewTab()
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create company search tab %d: %w", i+1, err)
		}
		defer tab.Close()
		compSearchEngines[i] = lsearch.New(navigator.New(tab, e.cfg.Search), e.cfg.DebugBrowser)
	}

	// 2. Post Search
	postSearchEngines := make([]*lsearch.LinkedInSearchEngine, postSearchCount)
	for i := 0; i < postSearchCount; i++ {
		tab, err := e.navigator.Browser().NewTab()
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create post search tab %d: %w", i+1, err)
		}
		defer tab.Close()
		postSearchEngines[i] = lsearch.New(navigator.New(tab, e.cfg.Search), e.cfg.DebugBrowser)
	}

	// 3. Company Collect
	compCollectors := make([]*collector.CompanyCollector, compCollectCount)
	for i := 0; i < compCollectCount; i++ {
		tab, err := e.navigator.Browser().NewTab()
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create company collect tab %d: %w", i+1, err)
		}
		defer tab.Close()
		compCollectors[i] = collector.NewCompanyCollector(navigator.New(tab, e.cfg.Search), e.cfg.DebugBrowser)
	}

	// 4. Post Collect
	postCollectors := make([]*collector.PostCollector, postCollectCount)
	for i := 0; i < postCollectCount; i++ {
		tab, err := e.navigator.Browser().NewTab()
		if err != nil {
			return nil, nil, fmt.Errorf("failed to create post collect tab %d: %w", i+1, err)
		}
		defer tab.Close()
		postCollectors[i] = collector.NewPostCollector(navigator.New(tab, e.cfg.Search), e.cfg.DebugBrowser)
	}

	var searchCompWg sync.WaitGroup
	var searchPostWg sync.WaitGroup
	var collectCompWg sync.WaitGroup
	var collectPostWg sync.WaitGroup

	isGlobalDuplicate := func(rawURL string) bool {
		norm := normalizer.NormalizeURL(rawURL)
		if norm == "" {
			return true
		}
		globalSeenMu.Lock()
		defer globalSeenMu.Unlock()
		if globalSeen[norm] {
			return true
		}
		globalSeen[norm] = true
		return false
	}

	processDiscoveredCompany := func(raw types.DiscoveredURL, isDuplicate bool) {
		discoveredMu.Lock()
		discoveredURLs = append(discoveredURLs, raw)
		discoveredMu.Unlock()

		if !isDuplicate {
			companyURLsChan <- raw
		}
	}

	processDiscoveredPost := func(raw types.DiscoveredURL, isDuplicate bool) {
		discoveredMu.Lock()
		discoveredURLs = append(discoveredURLs, raw)
		discoveredMu.Unlock()

		if !isDuplicate {
			postURLsChan <- raw
		}
	}

	// Queue up search queries in channels
	companyQueriesChan := make(chan types.QueryStrategy, len(companyQueries))
	for _, q := range companyQueries {
		companyQueriesChan <- q
	}
	close(companyQueriesChan)

	postQueriesChan := make(chan types.QueryStrategy, len(postQueries))
	for _, q := range postQueries {
		postQueriesChan <- q
	}
	close(postQueriesChan)

	// Start Search workers
	searchCompWg.Add(compSearchCount)
	for i := 0; i < compSearchCount; i++ {
		go func(workerID int, searchEngine *lsearch.LinkedInSearchEngine) {
			defer searchCompWg.Done()
			for cQuery := range companyQueriesChan {
				allocatedPages := budgetManager.AllocateBudget(cQuery.Query, cQuery.PlannerCategory, tracker)
				if allocatedPages <= 0 {
					e.logger.Info("Query skipped: budget limit or duration reached", "query", cQuery.Query)
					continue
				}

				e.logger.Info(fmt.Sprintf("Searching LinkedIn Companies (Tab %d)", workerID+1), "query", cQuery.Query, "allocated_pages", allocatedPages)

				var pagesCrawledForQuery int
				var consecutiveEmptyPages int

				onPageComplete := func(pageNum int, pageResults []types.DiscoveredURL) bool {
					pagesCrawledForQuery++
					budgetManager.RecordCrawl(cQuery.PlannerCategory, 1)
					discoveredMu.Lock()
					metrics.PagesCrawled++
					discoveredMu.Unlock()

					newCount := 0
					duplicateCount := 0
					for _, r := range pageResults {
						if isGlobalDuplicate(r.URL) {
							duplicateCount++
						} else {
							newCount++
						}
					}

					tracker.RecordPage(cQuery.Query, cQuery.PlannerCategory, newCount, duplicateCount, 0)

					totalPageFound := newCount + duplicateCount
					var dupRate float64
					if totalPageFound > 0 {
						dupRate = float64(duplicateCount) / float64(totalPageFound)
					}
					e.logger.Info("Page Crawled",
						"query", cQuery.Query,
						"page", pageNum,
						"new_companies", newCount,
						"duplicate_rate", fmt.Sprintf("%.0f%%", dupRate*100),
						"efficiency", fmt.Sprintf("%.1f companies/page", float64(totalPageFound)))

					if newCount == 0 {
						consecutiveEmptyPages++
					} else {
						consecutiveEmptyPages = 0
					}

					if consecutiveEmptyPages >= e.cfg.MaximumEmptyPages {
						e.logger.Info("Stopping query early: consecutive empty pages reached threshold", "query", cQuery.Query, "empty_pages", consecutiveEmptyPages)
						budgetManager.RecordPagesSaved(allocatedPages - pageNum)
						return false
					}

					if pageNum >= 2 && dupRate >= e.cfg.MaximumDuplicateRate {
						e.logger.Info("Stopping query early: duplicate rate exceeded threshold", "query", cQuery.Query, "dup_rate", dupRate, "max", e.cfg.MaximumDuplicateRate)
						budgetManager.RecordPagesSaved(allocatedPages - pageNum)
						return false
					}

					if budgetManager.RemainingPages() <= 0 {
						e.logger.Info("Stopping query early: global page budget exhausted", "query", cQuery.Query)
						budgetManager.RecordPagesSaved(allocatedPages - pageNum)
						return false
					}

					return true
				}

				startQ := time.Now()
				res, sErr := searchEngine.Search(ctx, cQuery.Query, types.SearchTypeCompany, allocatedPages, onPageComplete)
				tracker.RecordDuration(cQuery.Query, time.Since(startQ))
				if sErr != nil {
					e.logger.Error("company_search_failed", "query", cQuery.Query, "error", sErr)
					continue
				}

				for _, r := range res {
					r.ParentQuery = cQuery.ParentQuery
					r.ExpansionType = cQuery.ExpansionType
					r.PlannerCategory = cQuery.PlannerCategory
					isDup := isGlobalDuplicate(r.URL)
					processDiscoveredCompany(r, isDup)
				}
			}
		}(i, compSearchEngines[i])
	}

	searchPostWg.Add(postSearchCount)
	for i := 0; i < postSearchCount; i++ {
		go func(workerID int, searchEngine *lsearch.LinkedInSearchEngine) {
			defer searchPostWg.Done()
			for pQuery := range postQueriesChan {
				allocatedPages := budgetManager.AllocateBudget(pQuery.Query, pQuery.PlannerCategory, tracker)
				if allocatedPages <= 0 {
					e.logger.Info("Query skipped: budget limit reached", "query", pQuery.Query)
					continue
				}

				e.logger.Info(fmt.Sprintf("Searching LinkedIn Posts (Tab %d)", workerID+1), "query", pQuery.Query, "allocated_pages", allocatedPages)

				var pagesCrawledForQuery int
				var consecutiveEmptyPages int

				onPageComplete := func(pageNum int, pageResults []types.DiscoveredURL) bool {
					pagesCrawledForQuery++
					budgetManager.RecordCrawl(pQuery.PlannerCategory, 1)
					discoveredMu.Lock()
					metrics.PagesCrawled++
					discoveredMu.Unlock()

					newCount := 0
					duplicateCount := 0
					for _, r := range pageResults {
						if isGlobalDuplicate(r.URL) {
							duplicateCount++
						} else {
							newCount++
						}
					}

					tracker.RecordPage(pQuery.Query, pQuery.PlannerCategory, 0, 0, newCount)

					totalPageFound := newCount + duplicateCount
					var dupRate float64
					if totalPageFound > 0 {
						dupRate = float64(duplicateCount) / float64(totalPageFound)
					}
					e.logger.Info("Page Crawled",
						"query", pQuery.Query,
						"page", pageNum,
						"new_posts", newCount,
						"duplicate_rate", fmt.Sprintf("%.0f%%", dupRate*100),
						"efficiency", fmt.Sprintf("%.1f posts/page", float64(totalPageFound)))

					if newCount == 0 {
						consecutiveEmptyPages++
					} else {
						consecutiveEmptyPages = 0
					}

					if consecutiveEmptyPages >= e.cfg.MaximumEmptyPages {
						e.logger.Info("Stopping query early: consecutive empty pages reached threshold", "query", pQuery.Query, "empty_pages", consecutiveEmptyPages)
						budgetManager.RecordPagesSaved(allocatedPages - pageNum)
						return false
					}

					if pageNum >= 2 && dupRate >= e.cfg.MaximumDuplicateRate {
						e.logger.Info("Stopping query early: duplicate rate exceeded threshold", "query", pQuery.Query, "dup_rate", dupRate, "max", e.cfg.MaximumDuplicateRate)
						budgetManager.RecordPagesSaved(allocatedPages - pageNum)
						return false
					}

					if budgetManager.RemainingPages() <= 0 {
						e.logger.Info("Stopping query early: global page budget exhausted", "query", pQuery.Query)
						budgetManager.RecordPagesSaved(allocatedPages - pageNum)
						return false
					}

					return true
				}

				startQ := time.Now()
				res, sErr := searchEngine.Search(ctx, pQuery.Query, types.SearchTypePost, allocatedPages, onPageComplete)
				tracker.RecordDuration(pQuery.Query, time.Since(startQ))
				if sErr != nil {
					e.logger.Error("post_search_failed", "query", pQuery.Query, "error", sErr)
					continue
				}

				for _, r := range res {
					r.ParentQuery = pQuery.ParentQuery
					r.ExpansionType = pQuery.ExpansionType
					r.PlannerCategory = pQuery.PlannerCategory
					isDup := isGlobalDuplicate(r.URL)
					processDiscoveredPost(r, isDup)
				}
			}
		}(i, postSearchEngines[i])
	}

	// Start Collection workers
	collectCompWg.Add(compCollectCount)
	for i := 0; i < compCollectCount; i++ {
		go func(workerID int, compCollector *collector.CompanyCollector) {
			defer collectCompWg.Done()
			for urlTarget := range companyURLsChan {
				e.logger.Info(fmt.Sprintf("Collecting Company (Tab %d)", workerID+1), "url", urlTarget.URL)
				page, cErr := compCollector.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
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
		}(i, compCollectors[i])
	}

	collectPostWg.Add(postCollectCount)
	for i := 0; i < postCollectCount; i++ {
		go func(workerID int, postCollector *collector.PostCollector) {
			defer collectPostWg.Done()
			for urlTarget := range postURLsChan {
				e.logger.Info(fmt.Sprintf("Collecting Post (Tab %d)", workerID+1), "url", urlTarget.URL)
				page, pErr := postCollector.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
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
		}(i, postCollectors[i])
	}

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

	return discoveredURLs, rawPages, nil
}

func (e *Engine) parseAndMerge(ctx context.Context, rawPages []types.RawPage) []merge.CandidateCompany {
	var candidatesList []merge.CandidateCompany

	// companyCache maps normalized company URL -> *merge.CandidateCompany
	companyCache := make(map[string]*merge.CandidateCompany)
	// also cache by company name (lowercase, clean) for fallback name matching
	nameCache := make(map[string]*merge.CandidateCompany)

	// Helper to register/merge a company candidate in the local cache
	registerCompany := func(c merge.CandidateCompany) *merge.CandidateCompany {
		normURL := normalizer.NormalizeURL(c.LinkedInURL)
		var existing *merge.CandidateCompany
		var key string

		if normURL != "" {
			key = normURL
			existing = companyCache[key]
		}
		if existing == nil {
			nameKey := strings.ToLower(strings.TrimSpace(c.Name))
			if nameKey != "" {
				existing = nameCache[nameKey]
			}
		}

		if existing != nil {
			// Merge the new company info into existing
			merged := merge.Merge([]merge.CandidateCompany{*existing, c})
			if len(merged) > 0 {
				*existing = merged[0]
			}
			return existing
		}

		// Insert new
		heapCopy := c
		if normURL != "" {
			companyCache[normURL] = &heapCopy
		}
		nameKey := strings.ToLower(strings.TrimSpace(c.Name))
		if nameKey != "" {
			nameCache[nameKey] = &heapCopy
		}
		return &heapCopy
	}

	// PASS 1: Parse and cache all company-like pages.
	for _, page := range rawPages {
		kind := classifier.ClassifyURL(page.URL)
		if classifier.IsCompanyLike(kind) {
			entity, err := parser.ParseCompany(page)
			if err != nil || entity == nil {
				continue
			}
			nameClean := strings.ToLower(strings.TrimSpace(entity.Name))
			if nameClean == "" || nameClean == "unknown" || nameClean == "n/a" || nameClean == "post | linkedin" || nameClean == "linkedin" || nameClean == "generic author" {
				continue
			}

			c := merge.CandidateCompany{
				Name:                entity.Name,
				LinkedInURL:         page.URL,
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
						PageURL:    page.URL,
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
			}

			if err := validateCandidate(&c); err != nil {
				e.logger.Warn("invalid_candidate_skipped", "url", page.URL, "error", err)
				continue
			}

			registerCompany(c)
		}
	}

	// Queue for Level 5/6 mention search resolution
	type mentionSearchJob struct {
		companyName string
		confidence  int
		pe          types.PostEvidence
		pageInfo    types.RawPage
	}
	var mentionJobs []mentionSearchJob

	// PASS 2: Process post pages, resolve them to companies.
	for _, page := range rawPages {
		kind := classifier.ClassifyURL(page.URL)
		if classifier.IsPostLike(kind) {
			res := post.Resolve(page.URL, page.HTML)
			if res.RejectedReason != "" {
				e.logger.Debug("post_rejected", "url", page.URL, "reason", res.RejectedReason)
				continue
			}

			// Process Direct resolved candidates (Level 1–4)
			for _, candidate := range res.Candidates {
				if candidate.LinkedInURL == "" {
					continue
				}

				normURL := normalizer.NormalizeURL(candidate.LinkedInURL)
				pe := res.BuildPostEvidence(candidate)

				// Check cache
				existing := companyCache[normURL]
				if existing == nil {
					nameKey := strings.ToLower(strings.TrimSpace(candidate.CompanyName))
					if nameKey != "" {
						existing = nameCache[nameKey]
					}
				}

				if existing != nil {
					existing.PostEvidences = append(existing.PostEvidences, pe)
					existing.Rebuild()
				} else {
					// COLLECT & PARSE the company page
					e.logger.Info("resolving_post_company_page", "post", page.URL, "company_url", normURL)
					
					var compPage *types.RawPage
					if cached, found := e.cache.GetPage(normURL); found {
						compPage = cached
					} else if e.tabPool != nil {
						tab, leaseErr := e.tabPool.NewTab(ctx)
						if leaseErr == nil {
							cc := collector.NewCompanyCollector(navigator.New(tab, e.cfg.Search), e.cfg.DebugBrowser)
							compPage, _ = cc.Collect(ctx, normURL, page.SourceQuery)
							tab.Close()
							if compPage != nil {
								e.cache.SetPage(normURL, compPage)
							}
						}
					}
					
					if compPage != nil {
						compPage.ParentQuery = page.ParentQuery
						compPage.ExpansionType = page.ExpansionType
						compPage.PlannerCategory = page.PlannerCategory

						entity, parseErr := parser.ParseCompany(*compPage)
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
								DiscoveredFromQueries: []string{page.SourceQuery},
								FirstSeen:             page.FetchedAt.Format(time.RFC3339),
								LastSeen:              page.FetchedAt.Format(time.RFC3339),
								LastUpdated:           page.FetchedAt.Format(time.RFC3339),
								ParentQuery:           page.ParentQuery,
								ExpansionType:         page.ExpansionType,
								PlannerCategory:       page.PlannerCategory,
							}
							if validateCandidate(&c) == nil {
								registerCompany(c)
							}
						}
					}
				}
			}

			// Queue mention resolution candidates (Level 5–6)
			for _, candidate := range res.Candidates {
				if candidate.LinkedInURL == "" && candidate.CompanyName != "" {
					pe := res.BuildPostEvidence(candidate)
					mentionJobs = append(mentionJobs, mentionSearchJob{
						companyName: candidate.CompanyName,
						confidence:  candidate.Confidence,
						pe:          pe,
						pageInfo:    page,
					})
				}
			}
		}
	}

	// PASS 3: Mention Search Fallback resolution (Level 5–6)
	maxSearches := e.cfg.MaxMentionSearches
	if maxSearches <= 0 {
		maxSearches = 20
	}
	searchCount := 0

	for _, job := range mentionJobs {
		if searchCount >= maxSearches {
			e.logger.Warn("mention_resolution_skipped_cap_reached", "name", job.companyName)
			continue
		}

		nameKey := strings.ToLower(strings.TrimSpace(job.companyName))
		existing := nameCache[nameKey]

		if existing != nil {
			existing.PostEvidences = append(existing.PostEvidences, job.pe)
			existing.Rebuild()
			continue
		}

		e.logger.Info("resolving_company_mention_via_search", "name", job.companyName)
		searchCount++

		var resURL string
		if cachedURL, found := e.cache.GetMention(nameKey); found {
			resURL = cachedURL
		} else if e.tabPool != nil {
			tab, leaseErr := e.tabPool.NewTab(ctx)
			if leaseErr == nil {
				searchEngine := lsearch.New(navigator.New(tab, e.cfg.Search), e.cfg.DebugBrowser)
				results, sErr := searchEngine.Search(ctx, job.companyName, types.SearchTypeCompany, 1, nil)
				tab.Close()
				if sErr == nil && len(results) > 0 {
					resURL = normalizer.NormalizeURL(results[0].URL)
					e.cache.SetMention(nameKey, resURL)
				}
			}
		}

		if resURL == "" {
			continue
		}

		kind := classifier.ClassifyURL(resURL)
		if !classifier.IsCompanyLike(kind) {
			continue
		}

		existing = companyCache[resURL]
		if existing != nil {
			existing.PostEvidences = append(existing.PostEvidences, job.pe)
			existing.Rebuild()
			continue
		}

		// Collect and parse company details
		var compPage *types.RawPage
		if cached, found := e.cache.GetPage(resURL); found {
			compPage = cached
		} else if e.tabPool != nil {
			tab, leaseErr := e.tabPool.NewTab(ctx)
			if leaseErr == nil {
				cc := collector.NewCompanyCollector(navigator.New(tab, e.cfg.Search), e.cfg.DebugBrowser)
				compPage, _ = cc.Collect(ctx, resURL, job.pageInfo.SourceQuery)
				tab.Close()
				if compPage != nil {
					e.cache.SetPage(resURL, compPage)
				}
			}
		}

		if compPage != nil {
			compPage.ParentQuery = job.pageInfo.ParentQuery
			compPage.ExpansionType = job.pageInfo.ExpansionType
			compPage.PlannerCategory = job.pageInfo.PlannerCategory

			entity, parseErr := parser.ParseCompany(*compPage)
			if parseErr == nil && entity != nil {
				c := merge.CandidateCompany{
					Name:                entity.Name,
					LinkedInURL:         resURL,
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
					PostEvidences:       []types.PostEvidence{job.pe},
					DiscoverySources:      []string{"LinkedIn Post Search"},
					DiscoveredFromQueries: []string{job.pageInfo.SourceQuery},
					FirstSeen:             job.pageInfo.FetchedAt.Format(time.RFC3339),
					LastSeen:              job.pageInfo.FetchedAt.Format(time.RFC3339),
					LastUpdated:           job.pageInfo.FetchedAt.Format(time.RFC3339),
					ParentQuery:           job.pageInfo.ParentQuery,
					ExpansionType:         job.pageInfo.ExpansionType,
					PlannerCategory:       job.pageInfo.PlannerCategory,
				}
				if validateCandidate(&c) == nil {
					registerCompany(c)
				}
			}
		}
	}

	// Gather all unique companies from cache
	for _, c := range companyCache {
		candidatesList = append(candidatesList, *c)
	}
	for _, c := range nameCache {
		found := false
		for _, added := range candidatesList {
			if added.LinkedInURL == c.LinkedInURL {
				found = true
				break
			}
		}
		if !found {
			candidatesList = append(candidatesList, *c)
		}
	}

	return merge.Merge(candidatesList)
}

func isQualified(c merge.CandidateCompany) bool {
	for _, s := range c.Signals {
		if strings.Contains(s, "[Decision] HOT_LEAD") || strings.Contains(s, "[Decision] QUALIFIED") {
			return true
		}
	}
	return false
}

func validateCandidate(c *merge.CandidateCompany) error {
	if c.LinkedInURL == "" {
		return fmt.Errorf("missing canonical LinkedIn company URL")
	}
	kind := classifier.ClassifyURL(c.LinkedInURL)
	if !classifier.IsCompanyLike(kind) {
		return fmt.Errorf("URL %q classifies as %q; expected company, showcase, or school", c.LinkedInURL, kind)
	}
	if strings.TrimSpace(c.Name) == "" {
		return fmt.Errorf("missing company name")
	}
	return nil
}

func fileExists(filename string) bool {
	info, err := os.Stat(filename)
	if os.IsNotExist(err) {
		return false
	}
	return !info.IsDir()
}
