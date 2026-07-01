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

	metrics.LinkedInCompanyQueries = len(plan.CompanyQueries)
	metrics.LinkedInPostQueries = len(plan.PostQueries)

	// --- Stage 2 & 3: Company & Post Search (Resumable) ---
	var discoveredURLs []types.DiscoveredURL
	searchPath := filepath.Join(checkpointDir, "search.json")

	if e.resume {
		if data, err := ioutil.ReadFile(searchPath); err == nil {
			var loadedURLs []types.DiscoveredURL
			if err := json.Unmarshal(data, &loadedURLs); err == nil {
				discoveredURLs = loadedURLs
				e.logger.Info("resuming_discovered_urls_from_checkpoint", "count", len(discoveredURLs))
			}
		}
	}

	if len(discoveredURLs) == 0 {
		e.logger.Info("Searching LinkedIn Companies")
		searchStart := time.Now()

		var urlsMu sync.Mutex
		var wg sync.WaitGroup
		sem := make(chan struct{}, 1)

		// Search Company Queries
		for idx, cQuery := range plan.CompanyQueries {
			wg.Add(1)
			go func(i int, q types.QueryStrategy) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				e.logger.Info("Searching LinkedIn Companies", "query", q.Query, "progress", fmt.Sprintf("%d/%d", i+1, len(plan.CompanyQueries)))
				res, sErr := e.searchEngine.Search(ctx, q.Query, types.SearchTypeCompany)
				if sErr != nil {
					e.logger.Error("company_search_failed", "query", q.Query, "error", sErr)
					return
				}

				urlsMu.Lock()
				discoveredURLs = append(discoveredURLs, res...)
				metrics.PagesCrawled++
				urlsMu.Unlock()
			}(idx, cQuery)
		}
		wg.Wait()

		e.logger.Info("Searching LinkedIn Posts")
		// Search Post Queries
		for idx, pQuery := range plan.PostQueries {
			wg.Add(1)
			go func(i int, q types.QueryStrategy) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				e.logger.Info("Searching LinkedIn Posts", "query", q.Query, "progress", fmt.Sprintf("%d/%d", i+1, len(plan.PostQueries)))
				res, sErr := e.searchEngine.Search(ctx, q.Query, types.SearchTypePost)
				if sErr != nil {
					e.logger.Error("post_search_failed", "query", q.Query, "error", sErr)
					return
				}

				urlsMu.Lock()
				discoveredURLs = append(discoveredURLs, res...)
				metrics.PagesCrawled++
				urlsMu.Unlock()
			}(idx, pQuery)
		}
		wg.Wait()

		if metrics.PagesCrawled > 0 {
			metrics.AverageSearchTime = time.Since(searchStart) / time.Duration(metrics.PagesCrawled)
		}

		// Count discovered URL types
		for _, u := range discoveredURLs {
			if u.Type == "company" {
				metrics.CompaniesFound++
			} else {
				metrics.PostsFound++
			}
		}

		urlsBytes, _ := json.MarshalIndent(discoveredURLs, "", "  ")
		_ = ioutil.WriteFile(searchPath, urlsBytes, 0644)
	}

	// --- Stage 3.5: URL Normalizer ---
	normalizedURLsMap := make(map[string]types.DiscoveredURL)
	duplicateCount := 0
	for _, raw := range discoveredURLs {
		norm := normalizer.NormalizeURL(raw.URL)
		if norm == "" {
			continue
		}
		if _, ok := normalizedURLsMap[norm]; ok {
			duplicateCount++
			continue
		}
		curr := raw
		curr.URL = norm
		normalizedURLsMap[norm] = curr
	}
	metrics.DuplicateURLsRemoved = duplicateCount

	// --- Stage 4 & 5: Collectors (Resumable) ---
	var rawPages []types.RawPage
	collectorPath := filepath.Join(checkpointDir, "collector.json")

	if e.resume {
		if data, err := ioutil.ReadFile(collectorPath); err == nil {
			var loadedPages []types.RawPage
			if err := json.Unmarshal(data, &loadedPages); err == nil {
				rawPages = loadedPages
				e.logger.Info("resuming_collected_raw_pages_from_checkpoint", "count", len(rawPages))
			}
		}
	}

	if len(rawPages) == 0 {
		var pagesMu sync.Mutex
		var wg sync.WaitGroup
		sem := make(chan struct{}, 3)

		for _, item := range normalizedURLsMap {
			wg.Add(1)
			go func(urlTarget types.DiscoveredURL) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()

				if urlTarget.Type == "company" {
					e.logger.Info("Collecting Company", "url", urlTarget.URL)
					page, cErr := e.companyCollector.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
					if cErr != nil {
						e.logger.Error("company_collect_failed", "url", urlTarget.URL, "error", cErr)
						return
					}
					pagesMu.Lock()
					rawPages = append(rawPages, *page)
					metrics.CompaniesCollected++
					pagesMu.Unlock()
				} else {
					e.logger.Info("Collecting Posts", "url", urlTarget.URL)
					page, pErr := e.postCollector.Collect(ctx, urlTarget.URL, urlTarget.SourceQuery)
					if pErr != nil {
						e.logger.Error("post_collect_failed", "url", urlTarget.URL, "error", pErr)
						return
					}
					pagesMu.Lock()
					rawPages = append(rawPages, *page)
					metrics.PostsCollected++
					pagesMu.Unlock()
				}
			}(item)
		}
		wg.Wait()

		pagesBytes, _ := json.MarshalIndent(rawPages, "", "  ")
		_ = ioutil.WriteFile(collectorPath, pagesBytes, 0644)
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
					DiscoverySources: []string{"LinkedIn Company Search"},
				})
			} else {
				entity := parser.ParsePost(page)
				pubCompany := entity.Company
				if pubCompany == "" || strings.ToLower(pubCompany) == "unknown" {
					pubCompany = entity.Publisher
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
					DiscoverySources: []string{"LinkedIn Post Search"},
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
		for _, comp := range mergedCandidates {
			c := comp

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

			enrichedCandidates = append(enrichedCandidates, c)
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
		for _, comp := range enrichedCandidates {
			c := comp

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

			finalCompanies = append(finalCompanies, c)

			// Record Journal Entry
			compNodeID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, c.Name)
			if c.LinkedInURL != "" {
				compNodeID = graph.GenerateNodeID(graph.NodeTypeCandidateCompany, c.LinkedInURL)
			}

			parsedMeta := map[string]string{
				"website":      c.Website,
				"employees":    c.EmployeeCount,
				"industry":     c.Industry,
				"location":     c.Location,
				"headquarters": c.Headquarters,
			}

			journalEntries = append(journalEntries, types.JournalEntry{
				CompanyName:      c.Name,
				LinkedInURL:      c.LinkedInURL,
				FoundByQuery:     "", // populated if single source query matches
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
			})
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
		compNodeID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, company.Name)
		if company.LinkedInURL != "" {
			compNodeID = graph.GenerateNodeID(graph.NodeTypeCandidateCompany, company.LinkedInURL)
		}

		compNode := &graph.Node{
			ID:            compNodeID,
			Type:          graph.NodeTypeCandidateCompany,
			Value:         company.Name,
			CanonicalName: company.Name,
			Confidence:    80,
			Evidence:      company.Evidences,
			Properties: map[string]string{
				"name":            company.Name,
				"linkedin_url":    company.LinkedInURL,
				"website":         company.Website,
				"about":           company.About,
				"description":     company.Description,
				"industry":        company.Industry,
				"employee_count":  company.EmployeeCount,
				"followers":       company.Followers,
				"headquarters":    company.Headquarters,
				"location":        company.Location,
				"founded":         company.Founded,
				"company_type":    company.CompanyType,
				"specialities":    strings.Join(company.Specialities, ", "),
				"website_domain":  company.WebsiteDomain,
				"discovered_from": strings.Join(company.DiscoverySources, ", "),
			},
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}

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
