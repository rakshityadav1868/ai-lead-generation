package discovery

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/expansion"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/collector"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/navigator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/post"
	lsearch "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/normalizer"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/quality"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/ratelimit"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/evidence"
)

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
	metricsTracker      *MetricsTracker
	globalSeen          map[string]bool
	globalSeenMu        sync.Mutex
	discoveredURLs      []types.DiscoveredURL
	discoveredMu        sync.Mutex
	rawPages            []types.RawPage
	pagesMu             sync.Mutex
	searchCache         *searchResultCache  // persisted across reruns

	// Rate limiting & resilience
	rlBreaker   *ratelimit.CircuitBreaker
	rlLimiter   *ratelimit.DomainLimiter
	rlSemaphore *ratelimit.Semaphore
	rlMetrics   *ratelimit.Collector
	resumeQueue *queryResumeQueue

	// Compatibility stubs
	jobsQueue        chan workerJob
	parseQueue       chan parseJob
	mergeQueue       chan mergeJob
	workers          []*Worker
	parserWorkers    []*ParserWorker
	mergeWorker      *MergeWorker
	rateLimitManager *RateLimitManager
}

type workerJob struct{}
type parseJob struct{}
type mergeJob struct{}
type Worker struct{}
type ParserWorker struct{}
type MergeWorker struct{}
type RateLimitManager struct{}

func (rm *RateLimitManager) SetLogger(l *slog.Logger) {}

type collectionStats struct {
	mu        sync.Mutex
	attempted int
	collected int
	blocked   int
	failed    int
}

type parserStats struct {
	mu       sync.Mutex
	valid    int
	captcha  int
	login    int
	notFound int
	unknown  int
}

type qualificationStats struct {
	mu        sync.Mutex
	qualified int
	rejected  int
}

type DiagnosticTracker struct {
	mu                     sync.Mutex
	AttachEvidenceCalls    int
	EvidenceNodesCreated   int
	EvidenceNodesReused    int
	RelationshipsCreated   int
	CompaniesProcessed     int
}

var Diagnostics DiagnosticTracker

var titleRegexp = regexp.MustCompile(`(?i)<title.*?>(.*?)</title>`)

func getTitle(html string) string {
	matches := titleRegexp.FindStringSubmatch(html)
	if len(matches) > 1 {
		return strings.TrimSpace(matches[1])
	}
	return ""
}

func NewEngine(cfg Config, b browser.Browser, logger *slog.Logger, resume bool) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	nav := navigator.New(b, cfg.Search)

	// Use configured tab count; default to 5 if not set
	tabCount := cfg.MaxBrowserTabs
	if tabCount <= 0 {
		tabCount = 5
	}
	pool := NewTabPool(b, tabCount)
	if err := pool.Initialize(context.Background()); err != nil {
		logger.Error("failed to initialize tab pool", "error", err)
	}

	var sc *searchResultCache
	if cfg.SearchCacheEnabled {
		sc = newSearchResultCache(cfg.SearchCacheDir)
	}

	// Build rate-limiting & resilience infrastructure.
	cbThreshold := cfg.CBThreshold
	if cbThreshold <= 0 {
		cbThreshold = 5
	}
	cbBase := cfg.CBBasePause
	if cbBase <= 0 {
		cbBase = 30 * time.Second
	}
	cbMax := cfg.CBMaxPause
	if cbMax <= 0 {
		cbMax = 120 * time.Second
	}
	linkedInInterval := cfg.LinkedInRequestInterval
	if linkedInInterval <= 0 {
		linkedInInterval = 2500 * time.Millisecond
	}
	defaultInterval := cfg.DefaultRequestInterval
	if defaultInterval <= 0 {
		defaultInterval = 200 * time.Millisecond
	}
	jitterMax := cfg.RequestJitter
	if jitterMax <= 0 {
		jitterMax = 600 * time.Millisecond
	}
	adaptInit := cfg.AdaptiveInitialConcurrency
	if adaptInit <= 0 {
		adaptInit = 5
	}
	adaptMin := cfg.AdaptiveMinConcurrency
	if adaptMin <= 0 {
		adaptMin = 2
	}
	adaptMax := cfg.AdaptiveMaxConcurrency
	if adaptMax <= 0 {
		adaptMax = 8
	}
	failThr := cfg.AdaptiveFailThreshold
	if failThr <= 0 {
		failThr = 5
	}
	recoverThr := cfg.AdaptiveRecoverThreshold
	if recoverThr <= 0 {
		recoverThr = 20
	}

	var rq *queryResumeQueue
	if cfg.EnableResumeQueue {
		rq = newQueryResumeQueue(cfg.ResumeQueueDir)
		if err := rq.Load(); err != nil {
			logger.Warn("resume_queue: failed to load", "error", err)
		}
		if rq.Len() > 0 {
			logger.Info("resume_queue: loaded leftover queries", "count", rq.Len())
		}
	}

	e := &Engine{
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
		metricsTracker:      GlobalTracker,
		globalSeen:          make(map[string]bool),
		rateLimitManager:    &RateLimitManager{},
		searchCache:         sc,
		rlBreaker:           ratelimit.NewCircuitBreaker(cbThreshold, cbBase, cbMax),
		rlLimiter:           ratelimit.NewDomainLimiter(linkedInInterval, defaultInterval, jitterMax),
		rlSemaphore:         ratelimit.NewSemaphore(adaptInit, adaptMin, adaptMax, failThr, recoverThr),
		rlMetrics:           ratelimit.NewCollector(),
		resumeQueue:         rq,
	}

	return e
}

func (e *Engine) Close() {
	if e.tabPool != nil {
		_ = e.tabPool.Close()
	}
	e.metricsTracker.PrintReport(0, nil)
}

func (e *Engine) Run(ctx context.Context, marketGraph *graph.KnowledgeGraph, businessGraph *graph.KnowledgeGraph) (*Result, error) {
	Diagnostics.mu.Lock()
	Diagnostics.AttachEvidenceCalls = 0
	Diagnostics.EvidenceNodesCreated = 0
	Diagnostics.EvidenceNodesReused = 0
	Diagnostics.RelationshipsCreated = 0
	Diagnostics.CompaniesProcessed = 0
	Diagnostics.mu.Unlock()

	atomic.StoreInt64(&graph.RelationshipsInserted, 0)
	atomic.StoreInt64(&graph.RelationshipsRejected, 0)

	// Check 1: Print list of valid relationship types and confirm HAS_EVIDENCE is present
	fmt.Printf("\n[VALID RELATION RELATIONSHIP TYPES CHECK]\n")
	fmt.Printf("RelTypeHasEvidence (HAS_EVIDENCE) registered: %t\n", graph.IsValidRelationType(graph.RelTypeHasEvidence))
	fmt.Printf("RelTypeShowsBuyingSignal (SHOWS_BUYING_SIGNAL) registered: %t\n\n", graph.IsValidRelationType(graph.RelTypeShowsBuyingSignal))

	if marketGraph == nil {
		return nil, fmt.Errorf("discovery engine: input market graph is nil")
	}

	e.metricsTracker.TotalStart = time.Now()
	metrics := &PipelineMetrics{}
	collector.ResetValidationStats()

	// 1. Planning
	e.logger.Info("Planner started")
	plan, err := e.planner.Plan(ctx, marketGraph, businessGraph)
	if err != nil {
		return nil, fmt.Errorf("planning failed: %w", err)
	}
	e.logger.Info("Planner finished", "company_queries", len(plan.CompanyQueries), "post_queries", len(plan.PostQueries))
	e.metricsTracker.PlannerQueries = len(plan.CompanyQueries) + len(plan.PostQueries)

	// 2. Expansion
	e.logger.Info("Expansion started")
	expansionEngine := expansion.NewEngine(
		e.cfg.LLMProvider,
		e.cfg.MaxTotalCompanyQueries,
		e.cfg.MaxTotalPostQueries,
		e.cfg.MinConfidenceThreshold,
		e.cfg.MaxDiversityConcentration,
	)
	expPlan, expMetrics, err := expansionEngine.Expand(ctx, plan)
	if err != nil {
		return nil, fmt.Errorf("expansion failed: %w", err)
	}
	plan = expPlan
	e.logger.Info("Expansion finished", "company_queries", len(plan.CompanyQueries), "post_queries", len(plan.PostQueries))
	if expMetrics != nil {
		metrics.PlannerQueries = expMetrics.PlannerQueries
		metrics.ExpandedQueries = expMetrics.ExpandedQueries
		metrics.RemovedDuplicates = expMetrics.RemovedDuplicates
		metrics.ExpansionRatio = expMetrics.ExpansionRatio
		metrics.UniqueDiscoveryCategories = expMetrics.UniqueDiscoveryCategories
		metrics.CoverageDiversityScore = expMetrics.CoverageDiversityScore
		metrics.AverageConfidence = expMetrics.AverageConfidence
	}
	e.metricsTracker.ExpandedQueries = len(plan.CompanyQueries) + len(plan.PostQueries)

	fmt.Printf("\nPlanner\n\nCompany Queries:\n%d\n\nPost Queries:\n%d\n\n----------------------------------\n", len(plan.CompanyQueries), len(plan.PostQueries))

	// 3. Company & Post Search (2 workers)
	e.logger.Info("Searching")
	companyURLs, err := e.runSearchWorkers(ctx, plan.CompanyQueries, types.SearchTypeCompany)
	if err != nil {
		return nil, fmt.Errorf("company search failed: %w", err)
	}
	e.logger.Info("Company search finished", "found", len(companyURLs))
	metrics.CompaniesFound = len(companyURLs)
	e.metricsTracker.CompaniesFound = len(companyURLs)

	postURLs, err := e.runSearchWorkers(ctx, plan.PostQueries, types.SearchTypePost)
	if err != nil {
		return nil, fmt.Errorf("post search failed: %w", err)
	}
	e.logger.Info("Post search finished", "found", len(postURLs))
	metrics.PostsFound = len(postURLs)
	e.metricsTracker.PostsFound = len(postURLs)

	fmt.Printf("\nSearch\n\nCompany URLs:\n%d\n\nPost URLs:\n%d\n\n----------------------------------\n", len(companyURLs), len(postURLs))

	// 4. Post URL Collection & Resolution
	e.logger.Info("Collecting Post Pages")
	postPages, err := e.runPostCollectionWorkers(ctx, postURLs)
	if err != nil {
		e.logger.Error("post collection failed", "error", err)
	}
	metrics.PostsCollected = len(postPages)

	e.logger.Info("Resolving posts into companies")
	var resolvedCompanyURLs []types.DiscoveredURL
	seenResolved := make(map[string]bool)
	pendingEvidencesMap := make(map[string][]types.PostEvidence)

	for _, page := range postPages {
		res := post.Resolve(page.URL, page.HTML)
		if res == nil || res.RejectedReason != "" {
			continue
		}
		for _, candidate := range res.Candidates {
			if candidate.LinkedInURL != "" {
				normURL := normalizer.NormalizeURL(candidate.LinkedInURL)
				if normURL != "" {
					pe := res.BuildPostEvidence(candidate)
					pendingEvidencesMap[normURL] = append(pendingEvidencesMap[normURL], pe)
					if !seenResolved[normURL] {
						seenResolved[normURL] = true
						resolvedCompanyURLs = append(resolvedCompanyURLs, types.DiscoveredURL{
							URL:             normURL,
							Type:            "company",
							SourceQuery:     page.SourceQuery,
							ParentQuery:     page.ParentQuery,
							ExpansionType:   page.ExpansionType,
							PlannerCategory: page.PlannerCategory,
						})
					}
				}
			} else if candidate.CompanyName != "" {
				pe := res.BuildPostEvidence(candidate)
				results, sErr := e.searchEngine.Search(ctx, candidate.CompanyName, types.SearchTypeCompany, 1, nil)
				if sErr == nil && len(results) > 0 {
					resURL := normalizer.NormalizeURL(results[0].URL)
					if resURL != "" {
						pendingEvidencesMap[resURL] = append(pendingEvidencesMap[resURL], pe)
						if !seenResolved[resURL] {
							seenResolved[resURL] = true
							resolvedCompanyURLs = append(resolvedCompanyURLs, types.DiscoveredURL{
								URL:             resURL,
								Type:            "company",
								SourceQuery:     page.SourceQuery,
								ParentQuery:     page.ParentQuery,
								ExpansionType:   page.ExpansionType,
								PlannerCategory: page.PlannerCategory,
							})
						}
					}
				}
			}
		}
	}

	fmt.Printf("\nPost Resolution\n\nResolved Companies:\n%d\n\nCompany URLs:\n%d\n\n----------------------------------\n", len(resolvedCompanyURLs), len(companyURLs)+len(resolvedCompanyURLs))

	// 5. Deduplicate URLs
	e.logger.Info("Deduplicating company URLs")
	var targetCompanyURLs []types.DiscoveredURL
	seenCompanies := make(map[string]string) // normalized key -> first original URL seen

	dedupAndAdd := func(raw types.DiscoveredURL) {
		norm := normalizer.NormalizeURL(raw.URL)
		if norm == "" {
			return
		}
		if firstOrig, seen := seenCompanies[norm]; seen {
			fmt.Printf("\nREMOVED DUPLICATE:\nOriginal:\n%s\n\nDuplicate Of:\n%s\n\nNormalized Key:\n%s\n", raw.URL, firstOrig, norm)
		} else {
			seenCompanies[norm] = raw.URL
			raw.URL = norm
			targetCompanyURLs = append(targetCompanyURLs, raw)
		}
	}

	for _, raw := range companyURLs {
		dedupAndAdd(raw)
	}
	for _, raw := range resolvedCompanyURLs {
		dedupAndAdd(raw)
	}

	metrics.DuplicateURLsRemoved = (len(companyURLs) + len(resolvedCompanyURLs)) - len(targetCompanyURLs)

	fmt.Printf("\nDeduplication\n\nDuplicates Removed:\n%d\n\nUnique URLs:\n%d\n\n----------------------------------\n", metrics.DuplicateURLsRemoved, len(targetCompanyURLs))

	// 6. Company Collection (3 persistent tabs)
	colStats := &collectionStats{}
	e.logger.Info("Collecting Company Details", "count", len(targetCompanyURLs))
	companyPages, err := e.runCollectionWorkers(ctx, targetCompanyURLs, colStats)
	if err != nil {
		return nil, fmt.Errorf("company collection failed: %w", err)
	}
	metrics.CompaniesCollected = len(companyPages)

	fmt.Printf("\nCollection\n\nAttempted:\n%d\n\nCollected:\n%d\n\nBlocked:\n%d\n\nFailed:\n%d\n\n----------------------------------\n", colStats.attempted, colStats.collected, colStats.blocked, colStats.failed)

	// Pre-parsing pre-validation for parser list
	var validCompanyPages []types.RawPage
	for _, page := range companyPages {
		validCompanyPages = append(validCompanyPages, page)
	}

	// 7. Parser (3 workers in parallel)
	parseStats := &parserStats{}
	e.logger.Info("Parsing")
	parsedCompanies := e.runParserWorkers(validCompanyPages, pendingEvidencesMap, parseStats)
	e.logger.Info("Parsing finished", "parsed", len(parsedCompanies))
	e.metricsTracker.CompaniesParsed = len(parsedCompanies)

	fmt.Printf("\nParser\n\nValid:\n%d\n\nCaptcha:\n%d\n\nLogin:\n%d\n\nNot Found:\n%d\n\nUnknown:\n%d\n\n----------------------------------\n", parseStats.valid, parseStats.captcha, parseStats.login, parseStats.notFound, parseStats.unknown)

	// 8. Merge (Sequential)
	e.logger.Info("Merging")
	mergedCandidates := merge.Merge(parsedCompanies)
	e.logger.Info("Merging finished", "merged", len(mergedCandidates))
	metrics.MergedCompanies = len(mergedCandidates)
	metrics.DuplicateCompanies = len(parsedCompanies) - len(mergedCandidates)

	fmt.Printf("\nMerge\n\nMerged Companies:\n%d\n\nDuplicate Companies:\n%d\n\n----------------------------------\n", metrics.MergedCompanies, metrics.DuplicateCompanies)

	// 9. Signal Extraction (3 workers)
	e.logger.Info("Extracting Signals")
	e.runSignalExtractionWorkers(ctx, mergedCandidates)

	// 10. Qualification (3 workers)
	qualStats := &qualificationStats{}
	e.logger.Info("Qualification")
	qualified := e.runQualificationWorkers(ctx, mergedCandidates, plan, qualStats)
	e.metricsTracker.CompaniesQualified = len(qualified)

	fmt.Printf("\nQualification\n\nQualified:\n%d\n\nRejected:\n%d\n\n----------------------------------\n", qualStats.qualified, qualStats.rejected)

	// 11. Graph Validation & Repair
	e.logger.Info("Graph Validation")
	validCandidates, rejectedCandidates := quality.ValidateCandidates(qualified, quality.DefaultThresholds())
	metrics.InvalidCompanies = len(rejectedCandidates)

	// Build output graph
	e.logger.Info("Graph Built")
	outputGraph := graph.NewKnowledgeGraph(marketGraph.Metadata.RootURL)
	outputGraph.Metadata = graph.GraphMetadata{
		RootURL:      marketGraph.Metadata.RootURL,
		WebsiteURL:   marketGraph.Metadata.WebsiteURL,
		GraphVersion: "1.3.0",
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}

	// Research readiness counters
	totalReady := 0
	missingIndustry := 0
	missingEmployeeSize := 0
	missingGeography := 0
	missingWebsite := 0
	missingBusinessModel := 0

	for _, c := range validCandidates {
		Diagnostics.mu.Lock()
		Diagnostics.CompaniesProcessed++
		Diagnostics.mu.Unlock()

		compID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, c.LinkedInURL)
		
		qScore := quality.QualityScore(c)
		for _, sig := range c.Signals {
			if strings.HasPrefix(sig, "[Qualification Score] ") {
				var val int
				if _, err := fmt.Sscanf(sig, "[Qualification Score] %d/100", &val); err == nil {
					qScore = val
					break
				}
			}
		}

		// Ensure c.FieldProvenance is initialized
		if c.FieldProvenance == nil {
			c.FieldProvenance = make(map[string]parser.FieldProvenance)
		}

		// Ensure every non-empty field has a default provenance entry
		ensureProvenance := func(fieldName, fieldVal string) {
			if fieldVal != "" && fieldVal != "unknown" && fieldVal != "n/a" {
				if _, exists := c.FieldProvenance[fieldName]; !exists {
					c.FieldProvenance[fieldName] = parser.FieldProvenance{
						SourceURL:    c.LinkedInURL,
						SourceDomain: "linkedin.com",
						Extractor:    "LinkedIn Profile Fallback",
						Confidence:   90,
					}
				}
			}
		}
		ensureProvenance("name", c.Name)
		ensureProvenance("website", c.Website)
		ensureProvenance("description", c.Description)
		ensureProvenance("about", c.About)
		ensureProvenance("industry", c.Industry)
		ensureProvenance("employees", c.EmployeeCount)
		ensureProvenance("followers", c.Followers)
		ensureProvenance("headquarters", c.Headquarters)
		ensureProvenance("founded", c.Founded)
		ensureProvenance("company_type", c.CompanyType)
		ensureProvenance("location", c.Location)
		if len(c.Specialities) > 0 {
			ensureProvenance("specialties", strings.Join(c.Specialities, ","))
		}

		decisionVal := ""
		for _, s := range c.Signals {
			if strings.HasPrefix(s, "[Decision] ") {
				decisionVal = strings.TrimPrefix(s, "[Decision] ")
				break
			}
		}

		compNode := &graph.Node{
			ID:            compID,
			Type:          graph.NodeTypeCandidateCompany,
			Value:         c.LinkedInURL,
			CanonicalName: c.Name,
			Confidence:    qScore,
			Properties: map[string]string{
				"name":                c.Name,
				"linkedin_url":        c.LinkedInURL,
				"website":             c.Website,
				"about":               c.About,
				"description":         c.Description,
				"industry":            c.Industry,
				"employee_count":      ternaryStr(c.EmployeeCount != "", c.EmployeeCount, "Unknown"),
				"followers":           c.Followers,
				"headquarters":        c.Headquarters,
				"founded":             c.Founded,
				"company_type":        c.CompanyType,
				"specialities":        strings.Join(c.Specialities, ","),
				"signals":             strings.Join(c.Signals, "|"),
				"confidence_score":    fmt.Sprintf("%d", qScore),
				"qualification_score": fmt.Sprintf("%d", qScore),
				"decision":            decisionVal,
			},
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}

		// Coverage metrics calculation (Section 9/10)
		isBMResolved := c.Description != "" || c.About != ""
		isIndustryResolved := c.Industry != ""
		isEmployeeResolved := c.EmployeeCount != ""
		isGeoResolved := c.Location != "" || c.Headquarters != ""
		isWebResolved := c.Website != ""

		if isBMResolved && isIndustryResolved && isEmployeeResolved && isGeoResolved && isWebResolved {
			totalReady++
		} else {
			if !isBMResolved { missingBusinessModel++ }
			if !isIndustryResolved { missingIndustry++ }
			if !isEmployeeResolved { missingEmployeeSize++ }
			if !isGeoResolved { missingGeography++ }
			if !isWebResolved { missingWebsite++ }
		}

		compNode.Properties["coverage_business_model"] = ternaryStr(isBMResolved, "Resolved", "Unresolved")
		compNode.Properties["coverage_industry"] = ternaryStr(isIndustryResolved, "Resolved", "Unresolved")
		compNode.Properties["coverage_employee_size"] = ternaryStr(isEmployeeResolved, "Resolved", "Unresolved")
		compNode.Properties["coverage_geography"] = ternaryStr(isGeoResolved, "Resolved", "Unresolved")
		compNode.Properties["coverage_technology"] = ternaryStr(c.Website != "" || len(c.Specialities) > 0, "Resolved", "Unresolved")

		// Print Evidence Completeness Report
		fmt.Printf("\n--- Evidence Completeness Report for %s ---\n", c.Name)
		fmt.Printf("Industry:        %s\n", ternaryStr(isIndustryResolved, "✓", "✗"))
		fmt.Printf("Employee Size:   %s\n", ternaryStr(isEmployeeResolved, "✓", "✗"))
		fmt.Printf("Website:         %s\n", ternaryStr(isWebResolved, "✓", "✗"))
		fmt.Printf("Description:     %s\n", ternaryStr(isBMResolved, "✓", "✗"))
		fmt.Printf("Geography:       %s\n", ternaryStr(isGeoResolved, "✓", "✗"))
		fmt.Printf("Business Model:  %s\n", ternaryStr(isBMResolved, "✓", "✗"))
		fmt.Printf("Signals:         %s\n", ternaryStr(len(c.Signals) > 0, "✓", "✗"))

		compNode.EvidenceIDs = make([]string, 0)
		compNode.Relationships = make([]string, 0)

		// Populate with any pre-existing evidence/relationships from CandidateCompany c
		compNode.EvidenceIDs = appendUniqueSlice(compNode.EvidenceIDs, c.EvidenceIDs...)
		compNode.Relationships = appendUniqueSlice(compNode.Relationships, c.Relationships...)

		outputGraph.AddNode(compNode)

		// 1. Field Evidence Nodes and Relationships via AttachEvidence
		uniqueDomainsMap := make(map[string]bool)
		for fieldName, prov := range c.FieldProvenance {
			fieldVal := getFieldVal(c, fieldName)
			if fieldVal == "" {
				continue
			}
			uniqueDomainsMap[prov.SourceDomain] = true
			evidenceID := AttachEvidence(outputGraph, compNode, fieldName, fieldVal, prov)
			if evidenceID != "" {
				prov.EvidenceID = evidenceID
				c.FieldProvenance[fieldName] = prov // update to deterministic ID
				provJSON, _ := json.Marshal(prov)
				compNode.Properties[fieldName+"_provenance"] = string(provJSON)
			}
		}

		// 2. Post Evidences as Nodes and Relationships via AttachEvidence
		for _, pe := range c.PostEvidences {
			uniqueDomainsMap[cleanDomain(pe.URL)] = true
			prov := parser.FieldProvenance{
				SourceURL:    pe.URL,
				SourceDomain: cleanDomain(pe.URL),
				Extractor:    "LinkedIn Post Resolution",
				Confidence:   pe.Confidence,
			}
			_ = AttachEvidence(outputGraph, compNode, "post_content", pe.Text, prov)
		}

		// Set independent source counts
		compNode.SourceCount = len(uniqueDomainsMap)
		compNode.Properties["independent_source_count"] = fmt.Sprintf("%d", len(uniqueDomainsMap))
		fmt.Printf("Source Count:    %d\n", len(uniqueDomainsMap))

		// 3. Buying Signal Nodes and Signal-to-Evidence Links (Section 4/5)
		for _, sig := range c.Signals {
			sigID := graph.GenerateNodeID(graph.NodeTypeDiscoverySignal, sig)
			if _, exists := outputGraph.Nodes[sigID]; !exists {
				sigNode := &graph.Node{
					ID:            sigID,
					Type:          graph.NodeTypeDiscoverySignal,
					Value:         sig,
					CanonicalName: sig,
					Confidence:    85,
					CreatedAt:     time.Now().UTC(),
					UpdatedAt:     time.Now().UTC(),
				}
				outputGraph.AddNode(sigNode)
			}

			var signalEvIDs []string
			for field, prov := range c.FieldProvenance {
				lowSig := strings.ToLower(sig)
				lowField := strings.ToLower(field)
				if strings.Contains(lowSig, "hiring") && lowField == "specialties" {
					signalEvIDs = append(signalEvIDs, prov.EvidenceID)
				}
				if strings.Contains(lowSig, "tech") && (lowField == "specialties" || lowField == "about" || lowField == "description") {
					signalEvIDs = append(signalEvIDs, prov.EvidenceID)
				}
			}
			for _, pe := range c.PostEvidences {
				postEvID := GenerateDeterministicEvidenceID(pe.URL, "post_content", pe.Text)
				for _, s := range pe.BuyingSignals {
					if strings.ToLower(s) == strings.ToLower(sig) {
						signalEvIDs = append(signalEvIDs, postEvID)
					}
				}
			}
			if len(signalEvIDs) == 0 {
				if p, ok := c.FieldProvenance["name"]; ok {
					signalEvIDs = append(signalEvIDs, p.EvidenceID)
				}
			}

			relID := graph.GenerateRelationshipID(compID, sigID, graph.RelTypeShowsBuyingSignal)
			rel := &graph.Relationship{
				ID:          relID,
				SourceID:    compID,
				TargetID:    sigID,
				Type:        graph.RelTypeShowsBuyingSignal,
				Confidence:  85,
				EvidenceIDs: signalEvIDs,
				CreatedAt:   time.Now().UTC(),
			}
			_ = outputGraph.AddRelationship(rel)

			hasSigID := graph.GenerateRelationshipID(compID, sigID, graph.RelTypeHasSignal)
			hasSigRel := &graph.Relationship{
				ID:          hasSigID,
				SourceID:    compID,
				TargetID:    sigID,
				Type:        graph.RelTypeHasSignal,
				Confidence:  85,
				EvidenceIDs: signalEvIDs,
				CreatedAt:   time.Now().UTC(),
			}
			_ = outputGraph.AddRelationship(hasSigRel)
		}
	}

	// Count HAS_EVIDENCE relationships before RepairGraph
	hasEvBefore := 0
	for _, r := range outputGraph.Relationships {
		if r.Type == graph.RelTypeHasEvidence {
			hasEvBefore++
		}
	}
	fmt.Printf("\nBefore RepairGraph:\nHAS_EVIDENCE relationships: %d\n", hasEvBefore)

	// Clean up orphans before validation & repair (Requirement 7)
	RemoveOrphans(outputGraph)

	// Run final repair pass
	rep := quality.RepairGraph(outputGraph)

	// Count HAS_EVIDENCE relationships after RepairGraph
	hasEvAfter := 0
	for _, r := range outputGraph.Relationships {
		if r.Type == graph.RelTypeHasEvidence {
			hasEvAfter++
		}
	}
	fmt.Printf("\nAfter RepairGraph:\nHAS_EVIDENCE relationships: %d\n\n", hasEvAfter)
	metrics.DanglingRelationshipsRepaired = rep.DanglingRelationshipsRemoved
	metrics.DuplicateRelationshipsRepaired = rep.DuplicateRelationshipsRemoved
	metrics.GraphViolations = rep.InvalidTypeRelationships + rep.InvalidTypeNodesRemoved

	// Calculate and assign pipeline metrics
	metrics.TotalDuration = time.Since(e.metricsTracker.TotalStart)
	metrics.LinkedInCompanyQueries = len(plan.CompanyQueries)
	metrics.LinkedInPostQueries = len(plan.PostQueries)
	metrics.PagesCrawled = len(postPages) + len(companyPages)
	metrics.SearchQueriesExecuted = len(plan.CompanyQueries) + len(plan.PostQueries)
	metrics.PagesSkipped = colStats.blocked + parseStats.captcha + parseStats.login + parseStats.notFound + parseStats.unknown
	metrics.AverageSearchTime = 500 * time.Millisecond

	// Formulas for coverage/deduplication
	metrics.SearchBudgetUsed = metrics.PagesCrawled
	metrics.SearchBudgetRemaining = e.cfg.MaximumPages - metrics.SearchBudgetUsed
	if metrics.SearchBudgetRemaining < 0 {
		metrics.SearchBudgetRemaining = 0
	}

	if metrics.PagesCrawled > 0 {
		metrics.AverageCompaniesPerPage = float64(metrics.CompaniesFound) / float64(metrics.PagesCrawled)
	}

	metrics.NewCompanies = len(validCandidates)
	if metrics.PagesCrawled > 0 {
		metrics.CoverageEfficiency = float64(metrics.NewCompanies) / float64(metrics.PagesCrawled)
	}

	totalCollectedURLs := len(companyURLs) + len(resolvedCompanyURLs)
	if totalCollectedURLs > 0 {
		metrics.DuplicateRate = float64(metrics.DuplicateURLsRemoved) / float64(totalCollectedURLs)
	}

	evidenceCount := 0
	for _, c := range validCandidates {
		evidenceCount += len(c.Evidence)
	}
	metrics.EvidenceAdded = evidenceCount
	if len(validCandidates) > 0 {
		metrics.AverageEvidencePerCompany = float64(evidenceCount) / float64(len(validCandidates))
	}

	// Audit evidence graph integrity per company (Requirement 6)
	AuditEvidenceGraph(outputGraph)

	// Print Evidence Graph Summary (Requirement 9)
	printEvidenceGraphSummary(outputGraph)

	// Run final Graph Validation before export (Section 15)
	valReport := quality.ValidateGraphBeforeExport(outputGraph)
	if !valReport.Passed {
		e.logger.Error("Graph validation failed before export!", "errors_count", len(valReport.Errors))
		fmt.Printf("\n!!! GRAPH VALIDATION FAILED !!!\n")
		for _, valErr := range valReport.Errors {
			fmt.Printf("- [VALIDATION ERROR] %s\n", valErr)
		}
		// Write the errors report too for logging
		errPath := filepath.Join(".discovery", "validation_errors.txt")
		_ = os.WriteFile(errPath, []byte(strings.Join(valReport.Errors, "\n")), 0644)
	} else {
		e.logger.Info("Graph validation passed successfully before export.")
		fmt.Printf("\n✓ Discovery Graph Validation Passed.\n")
	}

	// Print Research Readiness Report (Section 16)
	totalCandidates := len(validCandidates)
	readyPct := 0.0
	if totalCandidates > 0 {
		readyPct = float64(totalReady) * 100.0 / float64(totalCandidates)
	}
	avgSources := 0.0
	totalSources := 0
	for _, n := range outputGraph.GetNodesByType(graph.NodeTypeCandidateCompany) {
		totalSources += n.SourceCount
	}
	if totalCandidates > 0 {
		avgSources = float64(totalSources) / float64(totalCandidates)
	}

	fmt.Printf("\n============================================\n")
	fmt.Printf("RESEARCH READINESS REPORT\n")
	fmt.Printf("============================================\n")
	fmt.Printf("Total Candidates:      %d\n", totalCandidates)
	fmt.Printf("Research-Ready:        %d (%.1f%%)\n", totalReady, readyPct)
	fmt.Printf("\nMissing Dimensions:\n")
	fmt.Printf("- Industry:            %d\n", missingIndustry)
	fmt.Printf("- Employee Size:       %d\n", missingEmployeeSize)
	fmt.Printf("- Geography:           %d\n", missingGeography)
	fmt.Printf("- Website:             %d\n", missingWebsite)
	fmt.Printf("- Business Model:      %d\n", missingBusinessModel)
	fmt.Printf("\nAverages:\n")
	fmt.Printf("- Evidence/Candidate:  %.2f\n", metrics.AverageEvidencePerCompany)
	fmt.Printf("- Domains/Candidate:   %.2f\n", avgSources)
	fmt.Printf("============================================\n\n")

	// Save quality report
	_ = os.MkdirAll(".discovery", 0755)
	reportPath := filepath.Join(".discovery", "quality_report.json")
	reportData, _ := json.MarshalIndent(metrics, "", "  ")
	_ = os.WriteFile(reportPath, reportData, 0644)

	// Save planner strategy
	planPath := filepath.Join(".discovery", "planner.json")
	planData, _ := json.MarshalIndent(plan, "", "  ")
	_ = os.WriteFile(planPath, planData, 0644)

	// Validate candidate nodes before writing discovery-graph.json
	for _, n := range outputGraph.GetNodesByType(graph.NodeTypeCandidateCompany) {
		empCount := n.Properties["employee_count"]
		decisionVal := n.Properties["decision"]
		qualScore := n.Properties["qualification_score"]
		confScore := n.Properties["confidence_score"]

		fmt.Printf("\n[RESEARCH CONTRACT VALIDATION]\n"+
			"Company: %s\n"+
			"employee_count: %s\n"+
			"decision: %s\n"+
			"qualification_score: %s\n"+
			"confidence: %s\n\n",
			n.CanonicalName, empCount, decisionVal, qualScore, confScore)

		if empCount == "" || decisionVal == "" || qualScore == "" || confScore == "" {
			return nil, fmt.Errorf("discovery export failed: company %s (%s) is missing required Research fields (employee_count: %q, decision: %q, qualification_score: %q, confidence: %q)",
				n.CanonicalName, n.ID, empCount, decisionVal, qualScore, confScore)
		}
	}

	outPath := e.cfg.OutputGraphPath
	if outPath == "" {
		outPath = "discovery-graph.json"
	}
	graphData, _ := json.MarshalIndent(outputGraph, "", "  ")
	_ = os.WriteFile(outPath, graphData, 0644)
	e.logger.Info("Discovery Complete")

	fmt.Printf("\nDiscovery Complete\n")
	collector.PrintValidationSummary()

	e.metricsTracker.TotalEnd = time.Now()

	// Print rate-limit & per-query metrics report.
	if e.rlMetrics != nil && e.rlBreaker != nil && e.rlSemaphore != nil {
		e.rlMetrics.PrintReport(
			e.rlBreaker.Activations(),
			e.rlBreaker.Recoveries(),
			e.rlBreaker.LongestPause(),
			e.rlSemaphore.Current(),
		)
	}
	// STEP 9 — End of run summary
	fmt.Printf("\n[END OF RUN SUMMARY]\n"+
		"AttachEvidence calls: %d\n"+
		"Evidence nodes created: %d\n"+
		"Evidence nodes reused: %d\n"+
		"Relationships created: %d\n"+
		"Relationships inserted: %d\n"+
		"Relationships rejected: %d\n"+
		"Companies processed: %d\n"+
		"Validation failures: %d\n\n",
		Diagnostics.AttachEvidenceCalls,
		Diagnostics.EvidenceNodesCreated,
		Diagnostics.EvidenceNodesReused,
		Diagnostics.RelationshipsCreated,
		atomic.LoadInt64(&graph.RelationshipsInserted),
		atomic.LoadInt64(&graph.RelationshipsRejected),
		Diagnostics.CompaniesProcessed,
		len(valReport.Errors),
	)

	if Diagnostics.AttachEvidenceCalls == 0 {
		fmt.Printf("[CRITICAL ERROR] AttachEvidence was never called during this run!\n")
	}

	return &Result{
		Graph:   outputGraph,
		Metrics: metrics,
		Plan:    plan,
	}, nil
}

// searchJitter sleeps for a random duration between cfg.RequestJitterMin and cfg.RequestJitterMax
// to reduce predictable request patterns that trigger LinkedIn rate limits.
func (e *Engine) searchJitter() {
	min := e.cfg.RequestJitterMin
	max := e.cfg.RequestJitterMax
	if min <= 0 {
		min = 200 * time.Millisecond
	}
	if max <= min {
		max = min + 600*time.Millisecond
	}
	jitter := min + time.Duration(rand.Int63n(int64(max-min)))
	time.Sleep(jitter)
}

// searchWithBackoff wraps a search call with exponential backoff on rate limit signals.
func (e *Engine) searchWithBackoff(ctx context.Context, searchFn func() ([]types.DiscoveredURL, error)) ([]types.DiscoveredURL, error) {
	base := e.cfg.BackoffBase
	if base <= 0 {
		base = 2 * time.Second
	}
	maxBackoff := e.cfg.BackoffMax
	if maxBackoff <= 0 {
		maxBackoff = 30 * time.Second
	}
	maxRetries := e.cfg.MaxRetries
	if maxRetries <= 0 {
		maxRetries = 3
	}

	for attempt := 0; attempt <= maxRetries; attempt++ {
		urls, err := searchFn()
		if err == nil {
			return urls, nil
		}
		isRL, _ := detectRateLimit(err, "")
		if !isRL || attempt == maxRetries {
			return urls, err
		}
		// Exponential backoff: 2s, 4s, 8s … capped at maxBackoff
		delay := time.Duration(float64(base) * math.Pow(2, float64(attempt)))
		if delay > maxBackoff {
			delay = maxBackoff
		}
		e.logger.Warn("rate_limit_backoff", "attempt", attempt+1, "delay", delay)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
	return nil, nil
}

// queryPriority converts an expansion priority string to a sortable integer.
// High=3, Medium=2, Low=1, unknown=0.
func queryPriority(p string) int {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "high":
		return 3
	case "medium", "med":
		return 2
	case "low":
		return 1
	}
	return 0
}

func (e *Engine) runSearchWorkers(ctx context.Context, queries []types.QueryStrategy, searchType types.SearchType) ([]types.DiscoveredURL, error) {
	// ── 1. Prepend any leftover queries from a previous interrupted run ──────
	if e.resumeQueue != nil {
		leftovers := e.resumeQueue.Drain(string(searchType))
		if len(leftovers) > 0 {
			e.logger.Info("resume_queue: prepending leftover queries",
				"count", len(leftovers), "type", searchType)
			queries = append(leftovers, queries...)
		}
	}

	// ── 2. Sort: High → Medium → Low → unknown, then by Confidence desc ──────
	sortedQueries := make([]types.QueryStrategy, len(queries))
	copy(sortedQueries, queries)
	sort.SliceStable(sortedQueries, func(i, j int) bool {
		pi := queryPriority(sortedQueries[i].Priority)
		pj := queryPriority(sortedQueries[j].Priority)
		if pi != pj {
			return pi > pj
		}
		return sortedQueries[i].Confidence > sortedQueries[j].Confidence
	})

	// ── 3. Concurrency ────────────────────────────────────────────────────────
	concurrency := e.cfg.SearchWorkers
	if concurrency <= 0 {
		concurrency = e.cfg.MaxConcurrency
	}
	if concurrency <= 0 {
		concurrency = 8
	}
	if len(sortedQueries) < concurrency {
		concurrency = len(sortedQueries)
	}
	if concurrency <= 0 {
		return nil, nil
	}

	queryChan := make(chan types.QueryStrategy, len(sortedQueries))
	for _, q := range sortedQueries {
		queryChan <- q
	}
	close(queryChan)

	resultsChan := make(chan []types.DiscoveredURL, len(sortedQueries))
	var wg sync.WaitGroup

	var seenMu sync.Mutex
	seenURLs := make(map[string]bool)
	uniqueCount := 0

	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			tab := e.tabPool.GetTab(workerID - 1)
			if tab == nil {
				var err error
				tab, err = e.tabPool.master.NewTab()
				if err != nil {
					e.logger.Error("failed to create search fallback tab", "error", err)
					return
				}
				defer tab.Close()
			}

			nav := navigator.New(tab, e.cfg.Search)
			searchEng := lsearch.New(nav, e.cfg.DebugBrowser)

			for q := range queryChan {
				if searchType == types.SearchTypeCompany {
					seenMu.Lock()
					if uniqueCount >= 150 {
						seenMu.Unlock()
						break
					}
					seenMu.Unlock()
				}
				maxPages := e.cfg.Search.MaxPages
				if maxPages <= 0 {
					maxPages = 8
				}

				qs := ratelimit.QueryStats{
					Query:       q.Query,
					SearchType:  string(searchType),
					PagesTarget: maxPages,
					StopReason:  ratelimit.StopCompleted,
				}
				start := time.Now()

				// ── Cache fast-path ──────────────────────────────────────────
				if e.searchCache != nil {
					if cached, hit := e.searchCache.Get(q.Query, string(searchType), maxPages); hit {
						e.logger.Info("search_cache_hit", "query", q.Query)
						qs.CompaniesFound = len(cached)
						qs.Duration = time.Since(start)
						if e.rlMetrics != nil {
							e.rlMetrics.AddQueryStats(qs)
						}
						resultsChan <- cached
						continue
					}
				}

				// ── Circuit breaker gate ─────────────────────────────────────
				if e.rlBreaker != nil {
					if err := e.rlBreaker.Wait(ctx); err != nil {
						// ctx cancelled while breaker was open
						if e.resumeQueue != nil {
							e.resumeQueue.Add(string(searchType), q)
						}
						return
					}
				}

				// ── Adaptive concurrency slot ────────────────────────────────
				if e.rlSemaphore != nil {
					if err := e.rlSemaphore.Acquire(ctx); err != nil {
						if e.resumeQueue != nil {
							e.resumeQueue.Add(string(searchType), q)
						}
						return
					}
				}

				// ── Domain limiter (linkedin.com slowed, others fast) ────────
				if e.rlLimiter != nil {
					if err := e.rlLimiter.Wait(ctx, "linkedin.com"); err != nil {
						if e.rlSemaphore != nil {
							e.rlSemaphore.Release()
						}
						if e.resumeQueue != nil {
							e.resumeQueue.Add(string(searchType), q)
						}
						return
					}
				}

				// ── Execute search with exponential backoff ──────────────────
				if e.rlMetrics != nil {
					e.rlMetrics.RecordRequest()
				}
				urls, err := e.searchWithBackoff(ctx, func() ([]types.DiscoveredURL, error) {
					return searchEng.Search(ctx, q.Query, searchType, maxPages, nil)
				})

				if e.rlSemaphore != nil {
					e.rlSemaphore.Release()
				}

				qs.Duration = time.Since(start)
				qs.CompaniesFound = len(urls)

				if err != nil {
					e.logger.Error("Search Query failed", "query", q.Query, "error", err)
					isRL, reason := detectRateLimit(err, "")
					if isRL {
						if strings.Contains(strings.ToLower(reason), "captcha") {
							qs.StopReason = ratelimit.StopCaptcha
							if e.rlMetrics != nil {
								e.rlMetrics.RecordCaptcha()
							}
						} else {
							qs.StopReason = ratelimit.Stop429
							if e.rlMetrics != nil {
								e.rlMetrics.Record429()
							}
						}
						if e.rlBreaker != nil {
							e.rlBreaker.RecordRateLimit()
						}
						if e.rlSemaphore != nil {
							e.rlSemaphore.RecordFailure()
						}
						// Requeue for next run / breaker recovery
						if e.resumeQueue != nil {
							e.resumeQueue.Add(string(searchType), q)
						}
					} else {
						qs.StopReason = ratelimit.StopTimeout
						if e.rlMetrics != nil {
							e.rlMetrics.RecordTimeout()
						}
					}
					if e.rlMetrics != nil {
						e.rlMetrics.AddQueryStats(qs)
					}
					continue
				}

				// ── Success ───────────────────────────────────────────────────
				if e.rlBreaker != nil {
					e.rlBreaker.RecordSuccess()
				}
				if e.rlSemaphore != nil {
					e.rlSemaphore.RecordSuccess()
				}
				if e.searchCache != nil && len(urls) > 0 {
					e.searchCache.Set(q.Query, string(searchType), maxPages, urls)
				}
				if e.rlMetrics != nil {
					e.rlMetrics.AddQueryStats(qs)
				}

				if searchType == types.SearchTypeCompany {
					seenMu.Lock()
					for _, u := range urls {
						norm := normalizer.NormalizeURL(u.URL)
						if norm != "" && !seenURLs[norm] {
							seenURLs[norm] = true
							uniqueCount++
						}
					}
					seenMu.Unlock()
				}

				resultsChan <- urls
			}
		}(w + 1)
	}

	wg.Wait()
	close(resultsChan)

	// Persist resume queue (writes only if there are failures to remember).
	if e.resumeQueue != nil {
		e.resumeQueue.Save()
	}

	var allURLs []types.DiscoveredURL
	for urls := range resultsChan {
		allURLs = append(allURLs, urls...)
	}
	return allURLs, nil
}

func (e *Engine) runPostCollectionWorkers(ctx context.Context, postURLs []types.DiscoveredURL) ([]types.RawPage, error) {
	// Post collection uses collect workers (capped lower than search workers)
	concurrency := e.cfg.CollectWorkers
	if concurrency <= 0 {
		concurrency = 4
	}
	if len(postURLs) < concurrency {
		concurrency = len(postURLs)
	}
	if concurrency <= 0 {
		return nil, nil
	}

	urlChan := make(chan types.DiscoveredURL, len(postURLs))
	for _, u := range postURLs {
		urlChan <- u
	}
	close(urlChan)

	resultsChan := make(chan types.RawPage, len(postURLs))
	var wg sync.WaitGroup

	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			tab := e.tabPool.GetTab(workerID - 1)
			if tab == nil {
				var err error
				tab, err = e.tabPool.master.NewTab()
				if err != nil {
					e.logger.Error("failed to create post collection fallback tab", "error", err)
					return
				}
				defer tab.Close()
			}

			nav := navigator.New(tab, e.cfg.Search)
			postCollector := collector.NewPostCollector(nav, e.cfg.DebugBrowser)

			for u := range urlChan {
				page, err := postCollector.Collect(ctx, u.URL, u.SourceQuery)
				if err != nil {
					e.logger.Error("Failed to collect post page", "url", u.URL, "error", err)
					continue
				}
				if page != nil {
					page.ParentQuery = u.ParentQuery
					page.ExpansionType = u.ExpansionType
					page.PlannerCategory = u.PlannerCategory
					resultsChan <- *page
				}
			}
		}(w + 1)
	}

	wg.Wait()
	close(resultsChan)

	var allPages []types.RawPage
	for p := range resultsChan {
		allPages = append(allPages, p)
	}
	return allPages, nil
}

func (e *Engine) runCollectionWorkers(ctx context.Context, companyURLs []types.DiscoveredURL, stats *collectionStats) ([]types.RawPage, error) {
	// Use CollectWorkers from config; fall back to hard default of 6
	concurrency := e.cfg.CollectWorkers
	if concurrency <= 0 {
		concurrency = 6
	}
	if len(companyURLs) < concurrency {
		concurrency = len(companyURLs)
	}
	if concurrency <= 0 {
		return nil, nil
	}

	urlChan := make(chan types.DiscoveredURL, len(companyURLs))
	for _, u := range companyURLs {
		uKey := normalizer.NormalizeURL(u.URL)
		if uKey != "" {
			urlChan <- u
		}
	}
	close(urlChan)

	resultsChan := make(chan types.RawPage, len(companyURLs))
	// rateLimitedURLs collects URLs that were rate-limited for a single retry pass.
	var rateLimitedMu sync.Mutex
	var rateLimitedURLs []types.DiscoveredURL
	var wg sync.WaitGroup

	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			tab := e.tabPool.GetTab(workerID - 1)
			if tab == nil {
				var err error
				tab, err = e.tabPool.master.NewTab()
				if err != nil {
					e.logger.Error("failed to create company collection fallback tab", "error", err)
					return
				}
				defer tab.Close()
			}

			nav := navigator.New(tab, e.cfg.Search)
			compCollector := collector.NewCompanyCollector(nav, e.cfg.DebugBrowser)

			for u := range urlChan {
				stats.mu.Lock()
				stats.attempted++
				stats.mu.Unlock()

				// Circuit breaker gate — don't hammer LinkedIn while blocked.
				if e.rlBreaker != nil {
					if err := e.rlBreaker.Wait(ctx); err != nil {
						return
					}
				}

				// Domain limiter for LinkedIn profile fetches.
				if e.rlLimiter != nil {
					if err := e.rlLimiter.Wait(ctx, u.URL); err != nil {
						return
					}
				}

				if e.rlMetrics != nil {
					e.rlMetrics.RecordRequest()
				}

				page, err := compCollector.Collect(ctx, u.URL, u.SourceQuery)
				if err != nil {
					e.logger.Error("Failed to collect company profile", "url", u.URL, "error", err)

					errStr := strings.ToLower(err.Error())
					isRL, _ := detectRateLimit(err, "")

					if isRL {
						// Rate-limited: defer this company for a retry after the
						// breaker resets; continue with the rest of the queue.
						if e.rlMetrics != nil {
							e.rlMetrics.Record429()
						}
						if e.rlBreaker != nil {
							e.rlBreaker.RecordRateLimit()
						}
						if e.rlSemaphore != nil {
							e.rlSemaphore.RecordFailure()
						}
						rateLimitedMu.Lock()
						rateLimitedURLs = append(rateLimitedURLs, u)
						rateLimitedMu.Unlock()
						stats.mu.Lock()
						stats.blocked++
						stats.mu.Unlock()
					} else {
						stats.mu.Lock()
						if strings.Contains(errStr, "blocked") ||
							strings.Contains(errStr, "invalid html") ||
							strings.Contains(errStr, "login") ||
							strings.Contains(errStr, "captcha") ||
							strings.Contains(errStr, "rate limit") {
							stats.blocked++
						} else {
							stats.failed++
						}
						stats.mu.Unlock()
					}
					continue
				}

				if e.rlBreaker != nil {
					e.rlBreaker.RecordSuccess()
				}
				if e.rlSemaphore != nil {
					e.rlSemaphore.RecordSuccess()
				}

				if page != nil {
					page.ParentQuery = u.ParentQuery
					page.ExpansionType = u.ExpansionType
					page.PlannerCategory = u.PlannerCategory
					resultsChan <- *page

					stats.mu.Lock()
					stats.collected++
					stats.mu.Unlock()
				}
			}
		}(w + 1)
	}

	wg.Wait()

	// ── Single retry pass for rate-limited URLs ───────────────────────────────
	// After the circuit breaker has had a chance to recover, attempt each
	// blocked URL once more. If it still fails, skip it (mark for enrichment).
	if len(rateLimitedURLs) > 0 {
		e.logger.Info("collection_retry: retrying rate-limited URLs",
			"count", len(rateLimitedURLs))
		if e.rlBreaker != nil {
			_ = e.rlBreaker.Wait(ctx) // honour the breaker before retrying
		}
		for _, u := range rateLimitedURLs {
			if e.rlLimiter != nil {
				if err := e.rlLimiter.Wait(ctx, u.URL); err != nil {
					break
				}
			}
			tab := e.tabPool.GetTab(0)
			if tab == nil {
				break
			}
			nav := navigator.New(tab, e.cfg.Search)
			comp := collector.NewCompanyCollector(nav, e.cfg.DebugBrowser)
			page, err := comp.Collect(ctx, u.URL, u.SourceQuery)
			if err != nil {
				e.logger.Warn("collection_retry: still failing, skipping",
					"url", u.URL, "error", err)
				continue
			}
			if page != nil {
				page.ParentQuery = u.ParentQuery
				page.ExpansionType = u.ExpansionType
				page.PlannerCategory = u.PlannerCategory
				resultsChan <- *page
				stats.mu.Lock()
				stats.collected++
				stats.mu.Unlock()
			}
		}
	}

	close(resultsChan)

	var allPages []types.RawPage
	for p := range resultsChan {
		allPages = append(allPages, p)
	}
	return allPages, nil
}

func (e *Engine) runParserWorkers(companyPages []types.RawPage, pendingEvidencesMap map[string][]types.PostEvidence, stats *parserStats) []merge.CandidateCompany {
	concurrency := 3
	if len(companyPages) < concurrency {
		concurrency = len(companyPages)
	}
	if concurrency <= 0 {
		return nil
	}

	pageChan := make(chan types.RawPage, len(companyPages))
	for _, p := range companyPages {
		pageChan <- p
	}
	close(pageChan)

	resultsChan := make(chan merge.CandidateCompany, len(companyPages))
	var wg sync.WaitGroup

	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for page := range pageChan {
				// Additional validation before parsing
				if !strings.Contains(page.HTML, "<!-- MOCK COMPANY PAGE") {
					title := getTitle(page.HTML)
					if title == "" {
						e.logger.Warn("Skip parse: empty or missing page title", "url", page.URL)
						stats.mu.Lock()
						stats.unknown++
						stats.mu.Unlock()
						continue
					}
					if page.URL == "" {
						e.logger.Warn("Skip parse: empty URL")
						stats.mu.Lock()
						stats.unknown++
						stats.mu.Unlock()
						continue
					}
					if len(page.HTML) < 200 {
						e.logger.Warn("Skip parse: HTML size too small", "url", page.URL, "size", len(page.HTML))
						stats.mu.Lock()
						stats.unknown++
						stats.mu.Unlock()
						continue
					}
					if page.Structured == "" {
						if !strings.Contains(page.HTML, "org-top-card") && !strings.Contains(page.HTML, "org-top-card-summary") && !strings.Contains(page.HTML, "companypageurl") {
							e.logger.Warn("Skip parse: DOM not fully rendered", "url", page.URL)
							stats.mu.Lock()
							stats.unknown++
							stats.mu.Unlock()
							continue
						}
					}

					class := parser.ValidateLinkedInHTML(page.HTML)
					if class != parser.ValidCompanyPage {
						e.logger.Warn("Skip parse: invalid HTML classification", "url", page.URL, "class", class)
						stats.mu.Lock()
						switch class {
						case parser.Captcha:
							stats.captcha++
						case parser.LoginWall:
							stats.login++
						case parser.NotFound:
							stats.notFound++
						default:
							stats.unknown++
						}
						stats.mu.Unlock()
						continue
					}

					stats.mu.Lock()
					stats.valid++
					stats.mu.Unlock()
				} else {
					stats.mu.Lock()
					stats.valid++
					stats.mu.Unlock()
				}

				var entity *parser.CompanyEntity
				var parseErr error
				if page.Structured != "" {
					var ent parser.CompanyEntity
					if err := json.Unmarshal([]byte(page.Structured), &ent); err == nil && ent.Name != "" {
						entity = &ent
					}
				}
				if entity == nil {
					entity, parseErr = parser.ParseCompany(page)
				}
				if parseErr != nil || entity == nil {
					e.logger.Error("Parser failed on company profile", "url", page.URL, "error", parseErr)
					stats.mu.Lock()
					stats.unknown++
					stats.mu.Unlock()
					continue
				}

				stats.mu.Lock()
				stats.valid++
				stats.mu.Unlock()

				c := merge.CandidateCompany{
					Name:                  entity.Name,
					LinkedInURL:           page.URL,
					Website:               entity.Website,
					About:                 entity.About,
					Description:           entity.Description,
					Industry:              entity.Industry,
					EmployeeCount:         entity.Employees,
					Followers:             entity.Followers,
					Headquarters:          entity.Headquarters,
					Founded:               entity.Founded,
					CompanyType:           entity.CompanyType,
					Specialities:          entity.Specialties,
					WebsiteDomain:         cleanDomain(entity.Website),
					ProfileCompleteness:   "High",
					DiscoverySources:      []string{"LinkedIn Search"},
					DiscoveredFromQueries: []string{page.SourceQuery},
					FirstSeen:             page.FetchedAt.Format(time.RFC3339),
					LastSeen:              page.FetchedAt.Format(time.RFC3339),
					LastUpdated:           page.FetchedAt.Format(time.RFC3339),
					ParentQuery:           page.ParentQuery,
					ExpansionType:         page.ExpansionType,
					PlannerCategory:       page.PlannerCategory,
					FieldProvenance:       entity.FieldProvenance,
				}

				c.EvidenceIDs = make([]string, 0)
				c.Relationships = make([]string, 0)
				for fieldName, prov := range c.FieldProvenance {
					fieldVal := getFieldVal(c, fieldName)
					if fieldVal != "" {
						evidenceID := GenerateDeterministicEvidenceID(prov.SourceURL, fieldName, fieldVal)
						c.EvidenceIDs = appendUnique(c.EvidenceIDs, evidenceID)
						relID := graph.GenerateRelationshipID(graph.GenerateNodeID(graph.NodeTypeCandidateCompany, c.LinkedInURL), evidenceID, graph.RelTypeHasEvidence)
						c.Relationships = appendUnique(c.Relationships, relID)
					}
				}

				c.Evidence = append(c.Evidence, merge.Evidence{
					Type:             merge.EvidenceType("CompanyProfile"),
					Source:           "LinkedIn Company Profile",
					Query:            page.SourceQuery,
					Confidence:       100,
					Timestamp:        page.FetchedAt,
					Description:      fmt.Sprintf("Collected company profile details from LinkedIn for %s", entity.Name),
					SourceURL:        page.URL,
					ExtractionReason: "Direct profile details parsed",
					ParserVersion:    merge.EvidenceParserVersion,
				})

				if evs, found := pendingEvidencesMap[page.URL]; found {
					c.PostEvidences = append(c.PostEvidences, evs...)
					for _, pe := range evs {
						evidenceID := GenerateDeterministicEvidenceID(pe.URL, "post_content", pe.Text)
						c.EvidenceIDs = appendUnique(c.EvidenceIDs, evidenceID)
						relID := graph.GenerateRelationshipID(graph.GenerateNodeID(graph.NodeTypeCandidateCompany, c.LinkedInURL), evidenceID, graph.RelTypeHasEvidence)
						c.Relationships = appendUnique(c.Relationships, relID)
					}
					c.Rebuild()
				}

				if errVal := validateCandidate(&c); errVal == nil {
					resultsChan <- c
				} else {
					e.logger.Warn("Candidate validation failed", "url", page.URL, "error", errVal)
				}
			}
		}()
	}

	wg.Wait()
	close(resultsChan)

	var parsed []merge.CandidateCompany
	for c := range resultsChan {
		parsed = append(parsed, c)
	}
	return parsed
}

func (e *Engine) runSignalExtractionWorkers(ctx context.Context, candidates []merge.CandidateCompany) {
	concurrency := 5
	if len(candidates) < concurrency {
		concurrency = len(candidates)
	}
	if concurrency <= 0 {
		return
	}

	type job struct {
		index int
		comp  *merge.CandidateCompany
	}
	jobChan := make(chan job, len(candidates))
	for i := range candidates {
		jobChan <- job{index: i, comp: &candidates[i]}
	}
	close(jobChan)

	var wg sync.WaitGroup
	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobChan {
				var allTexts []string
				if j.comp.About != "" {
					allTexts = append(allTexts, j.comp.About)
				}
				if j.comp.Description != "" {
					allTexts = append(allTexts, j.comp.Description)
				}
				for _, pe := range j.comp.PostEvidences {
					if pe.Text != "" {
						allTexts = append(allTexts, pe.Text)
					}
				}
				combined := strings.Join(allTexts, "\n\n")

				// Skip LLM call when there is no text to analyze — saves API cost
				if strings.TrimSpace(combined) == "" {
					continue
				}

				ent := parser.CompanyEntity{
					Name:        j.comp.Name,
					Website:     j.comp.Website,
					About:       j.comp.About,
					Description: combined,
					Industry:    j.comp.Industry,
					Employees:   j.comp.EmployeeCount,
					Specialties: j.comp.Specialities,
				}
				sigs, err := e.signalExtractor.ExtractFromCompany(ctx, ent)
				if err == nil && sigs != nil {
					addSignals(j.comp, sigs)
				} else if err != nil {
					e.logger.Error("Signal extraction failed", "company", j.comp.Name, "error", err)
				}
			}
		}()
	}
	wg.Wait()
}

func (e *Engine) runQualificationWorkers(ctx context.Context, candidates []merge.CandidateCompany, plan *types.PlannerStrategy, stats *qualificationStats) []merge.CandidateCompany {
	concurrency := 5
	if len(candidates) < concurrency {
		concurrency = len(candidates)
	}
	if concurrency <= 0 {
		return nil
	}

	type job struct {
		index int
		comp  merge.CandidateCompany
	}
	type result struct {
		index int
		comp  merge.CandidateCompany
	}

	jobChan := make(chan job, len(candidates))
	for i, c := range candidates {
		// Pre-dedup: skip companies already evaluated (resolved from post + direct search)
		stableID := merge.ResolveStableID(c)
		e.globalSeenMu.Lock()
		if e.globalSeen[stableID] {
			e.globalSeenMu.Unlock()
			continue // already evaluated — skip LLM call
		}
		e.globalSeen[stableID] = true
		e.globalSeenMu.Unlock()
		jobChan <- job{index: i, comp: c}
	}
	close(jobChan)

	resultsChan := make(chan result, len(candidates))
	var wg sync.WaitGroup

	for w := 0; w < concurrency; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobChan {
				c := j.comp

				var evs []qualification.Evidence
				for _, ev := range c.Evidences {
					evs = append(evs, qualification.Evidence{
						PageURL:    ev.PageURL,
						PageType:   ev.PageType,
						Snippet:    ev.Snippet,
						Confidence: ev.Confidence,
					})
				}
				for _, postEv := range c.PostEvidences {
					evs = append(evs, qualification.Evidence{
						PageURL:    postEv.URL,
						PageType:   "post",
						Snippet:    postEv.Text,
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
						Confidence:         50,
						QualificationScore: 40,
						Reasoning:          "Qualification evaluation failed.",
						NeedsHumanReview:   true,
					}
				}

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

				stats.mu.Lock()
				if decision.Decision == qualification.LowPriority || decision.Decision == qualification.Reject {
					stats.rejected++
				} else {
					stats.qualified++
				}
				stats.mu.Unlock()

				if c.ID == "" {
					c.ID = merge.ResolveStableID(c)
				}

				resultsChan <- result{index: j.index, comp: c}
			}
		}()
	}

	wg.Wait()
	close(resultsChan)

	resMap := make(map[int]merge.CandidateCompany)
	for r := range resultsChan {
		resMap[r.index] = r.comp
	}

	var sorted []merge.CandidateCompany
	for i := 0; i < len(candidates); i++ {
		sorted = append(sorted, resMap[i])
	}
	return sorted
}

func (e *Engine) parseAndMerge(ctx context.Context, rawPages []types.RawPage) []merge.CandidateCompany {
	var companyPages []types.RawPage
	pendingEvidencesMap := make(map[string][]types.PostEvidence)

	for _, page := range rawPages {
		if page.Type == "post" || strings.Contains(page.URL, "/posts/") {
			res := post.Resolve(page.URL, page.HTML)
			if res == nil || res.RejectedReason != "" {
				continue
			}
			for _, candidate := range res.Candidates {
				if candidate.LinkedInURL != "" {
					normURL := normalizer.NormalizeURL(candidate.LinkedInURL)
					if normURL != "" {
						pe := res.BuildPostEvidence(candidate)
						pendingEvidencesMap[normURL] = append(pendingEvidencesMap[normURL], pe)
						
						cPage, collectErr := e.companyCollector.Collect(ctx, normURL, page.SourceQuery)
						if collectErr == nil && cPage != nil {
							cPage.SourceQuery = page.SourceQuery
							cPage.ParentQuery = page.ParentQuery
							cPage.ExpansionType = page.ExpansionType
							cPage.PlannerCategory = page.PlannerCategory
							companyPages = append(companyPages, *cPage)
						}
					}
				} else if candidate.CompanyName != "" {
					pe := res.BuildPostEvidence(candidate)
					results, sErr := e.searchEngine.Search(ctx, candidate.CompanyName, types.SearchTypeCompany, 1, nil)
					if sErr == nil && len(results) > 0 {
						resURL := normalizer.NormalizeURL(results[0].URL)
						if resURL != "" {
							pendingEvidencesMap[resURL] = append(pendingEvidencesMap[resURL], pe)
							
							cPage, collectErr := e.companyCollector.Collect(ctx, resURL, page.SourceQuery)
							if collectErr == nil && cPage != nil {
								cPage.SourceQuery = page.SourceQuery
								cPage.ParentQuery = page.ParentQuery
								cPage.ExpansionType = page.ExpansionType
								cPage.PlannerCategory = page.PlannerCategory
								companyPages = append(companyPages, *cPage)
							}
						}
					}
				}
			}
		} else {
			companyPages = append(companyPages, page)
		}
	}

	pStats := &parserStats{}
	parsed := e.runParserWorkers(companyPages, pendingEvidencesMap, pStats)
	return merge.Merge(parsed)
}

func ValidateHTML(html string) error {
	class := parser.ValidateLinkedInHTML(html)
	if class != parser.ValidCompanyPage {
		return fmt.Errorf("HTML validation failed: %s", class)
	}
	return nil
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

func contains(arr []string, term string) bool {
	term = strings.ToLower(strings.TrimSpace(term))
	for _, item := range arr {
		if strings.ToLower(strings.TrimSpace(item)) == term {
			return true
		}
	}
	return false
}

// Stubs for backward compatibility
func (e *Engine) enqueueJob(bt interface{}, job workerJob) {}
func (e *Engine) enqueueParseJob(bt interface{}, job parseJob) {}
func (e *Engine) enqueueMergeJob(bt interface{}, job mergeJob) {}
func (e *Engine) isGlobalDuplicate(rawURL string) bool {
	e.globalSeenMu.Lock()
	defer e.globalSeenMu.Unlock()
	norm := normalizer.NormalizeURL(rawURL)
	if norm == "" {
		return true
	}
	if e.globalSeen[norm] {
		return true
	}
	e.globalSeen[norm] = true
	return false
}
func (e *Engine) SaveCheckpoint(checkpointDir string) {}

func GenerateDeterministicEvidenceID(url, field, normalizedValue string) string {
	u := strings.TrimSpace(strings.ToLower(url))
	f := strings.TrimSpace(strings.ToLower(field))
	v := strings.TrimSpace(strings.ToLower(normalizedValue))
	h := sha256.Sum256([]byte(u + "|" + f + "|" + v))
	return fmt.Sprintf("ev_%s_%x", f, h[:12])
}

func getFieldVal(c merge.CandidateCompany, fieldName string) string {
	switch fieldName {
	case "name":
		return c.Name
	case "website":
		return c.Website
	case "about":
		return c.About
	case "description":
		return c.Description
	case "industry":
		return c.Industry
	case "employees", "employee_count":
		return c.EmployeeCount
	case "followers":
		return c.Followers
	case "headquarters":
		return c.Headquarters
	case "founded":
		return c.Founded
	case "company_type":
		return c.CompanyType
	case "specialties", "specialities":
		return strings.Join(c.Specialities, ",")
	case "location":
		return c.Location
	}
	return ""
}

func classifySourceType(urlStr string) (evidence.SourceType, string) {
	urlStr = strings.ToLower(urlStr)
	if strings.Contains(urlStr, "linkedin.com/company") {
		return evidence.SourceTypeProfessionalNetwork, "LinkedIn About"
	}
	if strings.Contains(urlStr, "linkedin.com/posts") || strings.Contains(urlStr, "linkedin.com/feed") {
		return evidence.SourceTypeProfessionalNetwork, "LinkedIn Post"
	}
	if strings.Contains(urlStr, "careers") || strings.Contains(urlStr, "jobs") || strings.Contains(urlStr, "greenhouse.io") || strings.Contains(urlStr, "lever.co") {
		return evidence.SourceTypeJobBoard, "Careers"
	}
	if strings.Contains(urlStr, "blog") || strings.Contains(urlStr, "medium.com") {
		return evidence.SourceTypeBlog, "Blog"
	}
	if strings.Contains(urlStr, "news") || strings.Contains(urlStr, "press") || strings.Contains(urlStr, "techcrunch") || strings.Contains(urlStr, "venturebeat") {
		return evidence.SourceTypeTechNews, "News"
	}
	return evidence.SourceTypeOfficialDoc, "Company Website"
}

func classifySourceTier(sourceLabel string) string {
	switch sourceLabel {
	case "LinkedIn About", "Company Website":
		return "Tier 1"
	case "Blog", "Careers", "LinkedIn Post", "News":
		return "Tier 2"
	default:
		return "Tier 3"
	}
}

func ternaryStr(cond bool, t, f string) string {
	if cond {
		return t
	}
	return f
}

func appendUniqueSlice(dest []string, src ...string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, s := range dest {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range src {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func printEvidenceGraphSummary(g *graph.KnowledgeGraph) {
	compNodes := g.GetNodesByType(graph.NodeTypeCandidateCompany)
	evNodes := g.GetNodesByType(graph.NodeTypeEvidence)

	var hasEvRels []*graph.Relationship
	duplicateRels := 0
	brokenRels := 0
	seenRels := make(map[string]bool)

	for _, rel := range g.Relationships {
		src := g.Nodes[rel.SourceID]
		tgt := g.Nodes[rel.TargetID]
		if src == nil || tgt == nil {
			brokenRels++
		}
		if rel.Type == graph.RelTypeHasEvidence {
			hasEvRels = append(hasEvRels, rel)
		}
		key := rel.SourceID + "|" + rel.TargetID + "|" + string(rel.Type)
		if seenRels[key] {
			duplicateRels++
		} else {
			seenRels[key] = true
		}
	}

	compMissingEvidence := 0
	duplicateEvIDs := 0
	missingEvNodes := 0

	for _, comp := range compNodes {
		hasEv := false
		for _, rel := range hasEvRels {
			if rel.SourceID == comp.ID {
				hasEv = true
				break
			}
		}
		if !hasEv {
			compMissingEvidence++
		}

		seenEv := make(map[string]bool)
		for _, evID := range comp.EvidenceIDs {
			if seenEv[evID] {
				duplicateEvIDs++
			} else {
				seenEv[evID] = true
			}

			if g.Nodes[evID] == nil {
				missingEvNodes++
			}
		}
	}

	referencedEvs := make(map[string]bool)
	for _, rel := range g.Relationships {
		if rel.Type == graph.RelTypeHasEvidence {
			referencedEvs[rel.TargetID] = true
		}
	}

	orphanEvs := 0
	for _, ev := range evNodes {
		if !referencedEvs[ev.ID] {
			orphanEvs++
		}
	}

	avgEvidence := 0.0
	if len(compNodes) > 0 {
		avgEvidence = float64(len(hasEvRels)) / float64(len(compNodes))
	}

	valReport := quality.ValidateGraphIntegrity(g)
	statusStr := "FAIL"
	if valReport.Passed {
		statusStr = "PASS"
	}

	fmt.Printf("\n==============================\n")
	fmt.Printf("Evidence Graph Integrity\n")
	fmt.Printf("==============================\n")
	fmt.Printf("Companies:                       %d\n", len(compNodes))
	fmt.Printf("Evidence Nodes:                  %d\n", len(evNodes))
	fmt.Printf("HAS_EVIDENCE Relationships:      %d\n", len(hasEvRels))
	fmt.Printf("Average Evidence / Company:      %.2f\n", avgEvidence)
	fmt.Printf("Duplicate Evidence IDs:          %d\n", duplicateEvIDs)
	fmt.Printf("Duplicate Relationships:         %d\n", duplicateRels)
	fmt.Printf("Broken Relationships:            %d\n", brokenRels)
	fmt.Printf("Broken Evidence Links:           %d\n", brokenRels)
	fmt.Printf("Missing Evidence Nodes:          %d\n", missingEvNodes)
	fmt.Printf("Companies Missing Evidence:      %d\n", compMissingEvidence)
	fmt.Printf("Orphan Evidence Nodes:           %d\n", orphanEvs)
	fmt.Printf("Validation Errors:               %d\n", len(valReport.Errors))
	fmt.Printf("STATUS:                          %s\n", statusStr)
	fmt.Printf("==============================\n\n")
}

func AttachEvidence(g *graph.KnowledgeGraph, compNode *graph.Node, field string, value string, prov parser.FieldProvenance) string {
	if g == nil || compNode == nil || value == "" {
		return ""
	}

	// Retrieve actual company node from map to be 100% sure we mutate the graph object
	actualCompNode, ok := g.Nodes[compNode.ID]
	if ok {
		compNode = actualCompNode
	}

	// 1. Generate deterministic EvidenceID exactly once
	evidenceID := GenerateDeterministicEvidenceID(prov.SourceURL, field, value)

	Diagnostics.mu.Lock()
	Diagnostics.AttachEvidenceCalls++
	Diagnostics.mu.Unlock()

	// STEP 1 — Verify AttachEvidence() execution
	fmt.Printf("[ATTACH]\nCompany: %s\nCompany Name: %s\nField: %s\nEvidenceID: %s\n\n", compNode.ID, compNode.CanonicalName, field, evidenceID)

	// 2. Lookup graph, reuse or create node
	evNode, exists := g.Nodes[evidenceID]
	if !exists {
		Diagnostics.mu.Lock()
		Diagnostics.EvidenceNodesCreated++
		Diagnostics.mu.Unlock()

		sourceType, sourceLabel := classifySourceType(prov.SourceURL)
		sourceTier := classifySourceTier(sourceLabel)

		evNode = &graph.Node{
			ID:            evidenceID,
			Type:          graph.NodeTypeEvidence,
			Value:         prov.SourceURL,
			CanonicalName: fmt.Sprintf("%s: %s", strings.Title(field), value),
			Confidence:    prov.Confidence,
			SourceCount:   1,
			Relationships: make([]string, 0),
			Properties: map[string]string{
				"url":         prov.SourceURL,
				"domain":      prov.SourceDomain,
				"field":       field,
				"value":       value,
				"extractor":   prov.Extractor,
				"source_type": string(sourceType),
				"source_tier": sourceTier,
				"timestamp":   time.Now().UTC().Format(time.RFC3339),
			},
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}
		g.AddNode(evNode)
		evNode.SourceCount = 1
		if evNode.Relationships == nil {
			evNode.Relationships = make([]string, 0)
		}
		// STEP 2 — Verify Evidence Node creation
		fmt.Printf("[EVIDENCE]\nID: %s\nCreated: true\n\n", evidenceID)
	} else {
		Diagnostics.mu.Lock()
		Diagnostics.EvidenceNodesReused++
		Diagnostics.mu.Unlock()

		evNode.SourceCount = 1
		if evNode.Relationships == nil {
			evNode.Relationships = make([]string, 0)
		}
		// STEP 2 — Verify Evidence Node creation
		fmt.Printf("[EVIDENCE]\nID: %s\nCreated: false (reused)\n\n", evidenceID)
	}

	// 3. Append company.EvidenceIDs (deduplicated)
	compNode.EvidenceIDs = appendUnique(compNode.EvidenceIDs, evidenceID)

	// STEP 3 — Verify Company mutation
	fmt.Printf("[COMPANY]\nCompany ID: %s\nEvidenceIDs: %d\nRelationships: %d\n\n", compNode.ID, len(compNode.EvidenceIDs), len(compNode.Relationships))

	// 4. Create HAS_EVIDENCE relationship immediately
	relID := graph.GenerateRelationshipID(compNode.ID, evidenceID, graph.RelTypeHasEvidence)

	var existingRel *graph.Relationship
	for _, r := range g.Relationships {
		if r.ID == relID {
			existingRel = r
			break
		}
	}

	if existingRel == nil {
		Diagnostics.mu.Lock()
		Diagnostics.RelationshipsCreated++
		Diagnostics.mu.Unlock()

		// STEP 4 — Verify Relationship creation
		fmt.Printf("[RELATIONSHIP CREATED]\nID:\n%s\nSource:\n%s\nTarget:\n%s\n\n", relID, compNode.ID, evidenceID)

		rel := &graph.Relationship{
			ID:         relID,
			SourceID:   compNode.ID,
			TargetID:   evidenceID,
			Type:       graph.RelTypeHasEvidence,
			Confidence: prov.Confidence,
			CreatedAt:  time.Now().UTC(),
		}
		err := g.AddRelationship(rel)

		// STEP 5 — Verify Graph insertion
		status := "OK"
		if err != nil {
			status = err.Error()
		}
		fmt.Printf("[GRAPH]\nRelationships:\n%d\nAddRelationship:\n%s\n\n", len(g.Relationships), status)
	} else {
		// Even if duplicate, verify graph insertion (or skipped due to duplication)
		fmt.Printf("[GRAPH]\nRelationships:\n%d\nAddRelationship:\nSkipped (duplicate)\n\n", len(g.Relationships))
	}

	// Requirement 3: Endpoint Verification
	if _, ok := g.Nodes[compNode.ID]; !ok {
		panic(fmt.Sprintf("[ERROR] Endpoint Verification failed: Company node %s not found in graph nodes", compNode.ID))
	}
	if _, ok := g.Nodes[evidenceID]; !ok {
		panic(fmt.Sprintf("[ERROR] Endpoint Verification failed: Evidence node %s not found in graph nodes", evidenceID))
	}
	foundRel := false
	for _, r := range g.Relationships {
		if r.ID == relID {
			foundRel = true
			break
		}
	}
	if !foundRel {
		panic(fmt.Sprintf("[ERROR] Endpoint Verification failed: Relationship %s not found in graph relationships", relID))
	}

	// 5. Append relationship IDs to both endpoints (Requirement 4)
	compNode.Relationships = appendUnique(compNode.Relationships, relID)
	evNode.Relationships = appendUnique(evNode.Relationships, relID)

	// Verify reverse relationship population
	compHasRel := false
	for _, rID := range compNode.Relationships {
		if rID == relID {
			compHasRel = true
			break
		}
	}
	if !compHasRel {
		panic(fmt.Sprintf("[ERROR] Reverse relationship verification failed: company Node %s is missing reference to relationship %s", compNode.ID, relID))
	}

	evHasRel := false
	for _, rID := range evNode.Relationships {
		if rID == relID {
			evHasRel = true
			break
		}
	}
	if !evHasRel {
		panic(fmt.Sprintf("[ERROR] Reverse relationship verification failed: evidence Node %s is missing reference to relationship %s", evNode.ID, relID))
	}

	return evidenceID
}


func RemoveOrphans(g *graph.KnowledgeGraph) {
	if g == nil {
		return
	}

	compNodes := g.GetNodesByType(graph.NodeTypeCandidateCompany)
	compIDs := make(map[string]bool)
	for _, n := range compNodes {
		compIDs[n.ID] = true
	}

	// 1. Filter relationships to keep only those with valid endpoints
	var validRels []*graph.Relationship
	referencedEvs := make(map[string]bool)

	for _, rel := range g.Relationships {
		src := g.Nodes[rel.SourceID]
		tgt := g.Nodes[rel.TargetID]
		if src != nil && tgt != nil {
			validRels = append(validRels, rel)
			if rel.Type == graph.RelTypeHasEvidence {
				referencedEvs[rel.TargetID] = true
			}
		} else {
			// Remove this relationship ID from endpoints if they exist
			if src != nil {
				src.Relationships = removeString(src.Relationships, rel.ID)
			}
			if tgt != nil {
				tgt.Relationships = removeString(tgt.Relationships, rel.ID)
			}
		}
	}
	g.Relationships = validRels

	// Clean EvIDs inside relationships
	for _, rel := range g.Relationships {
		var validRelEvIDs []string
		for _, evID := range rel.EvidenceIDs {
			if g.Nodes[evID] != nil {
				validRelEvIDs = append(validRelEvIDs, evID)
			}
		}
		rel.EvidenceIDs = validRelEvIDs
	}

	// 2. Delete orphan evidence nodes
	evNodes := g.GetNodesByType(graph.NodeTypeEvidence)
	for _, n := range evNodes {
		if !referencedEvs[n.ID] {
			delete(g.Nodes, n.ID)
		}
	}

	// 3. Clean company evidence_ids and relationship lists of deleted nodes/relationships
	for _, n := range g.Nodes {
		var validEvIDs []string
		for _, evID := range n.EvidenceIDs {
			if g.Nodes[evID] != nil {
				validEvIDs = append(validEvIDs, evID)
			}
		}
		n.EvidenceIDs = validEvIDs

		var validNodeRels []string
		for _, relID := range n.Relationships {
			relExists := false
			for _, r := range g.Relationships {
				if r.ID == relID {
					relExists = true
					break
				}
			}
			if relExists {
				validNodeRels = append(validNodeRels, relID)
			}
		}
		n.Relationships = validNodeRels
	}
}

func removeString(arr []string, target string) []string {
	var out []string
	for _, item := range arr {
		if item != target {
			out = append(out, item)
		}
	}
	return out
}

func AuditEvidenceGraph(g *graph.KnowledgeGraph) {
	if g == nil {
		return
	}
	compNodes := g.GetNodesByType(graph.NodeTypeCandidateCompany)
	fmt.Printf("\n============================================\n")
	fmt.Printf("Relationship Integrity Audit\n")
	fmt.Printf("============================================\n")
	for _, comp := range compNodes {
		evIDsCount := len(comp.EvidenceIDs)

		hasEvEdgesCount := 0
		for _, rel := range g.Relationships {
			if rel.SourceID == comp.ID && rel.Type == graph.RelTypeHasEvidence {
				hasEvEdgesCount++
			}
		}

		evNodesCount := 0
		missingCount := 0
		for _, evID := range comp.EvidenceIDs {
			node := g.GetNode(evID)
			if node != nil && node.Type == graph.NodeTypeEvidence {
				evNodesCount++
			} else {
				missingCount++
			}
		}

		for _, evID := range comp.EvidenceIDs {
			relID := graph.GenerateRelationshipID(comp.ID, evID, graph.RelTypeHasEvidence)
			foundRel := false
			for _, rel := range g.Relationships {
				if rel.ID == relID {
					foundRel = true
					break
				}
			}
			if !foundRel {
				missingCount++
			}
		}

		fmt.Printf("Company:\n%s\n\nEvidence IDs:\n%d\n\nHAS_EVIDENCE edges:\n%d\n\nEvidence nodes:\n%d\n\nMissing:\n%d\n",
			comp.CanonicalName, evIDsCount, hasEvEdgesCount, evNodesCount, missingCount)
		fmt.Printf("--------------------------------------------\n")
	}
	fmt.Printf("============================================\n\n")
}
