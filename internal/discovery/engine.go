package discovery

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/cache"
	dctx "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/context"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/deduplicator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providers"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/validator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type Checkpoint struct {
	Profile      planner.ResearchProfile      `json:"profile"`
	Queries      []planner.ProviderQuery      `json:"queries"`
	CurrentIndex int                          `json:"current_index"`
	RawCompanies []providers.CandidateCompany `json:"raw_companies"`
}

type Result struct {
	Graph   *graph.KnowledgeGraph
	Metrics *dctx.PipelineMetrics
}

type Engine struct {
	cfg      Config
	planner  *planner.Planner
	search   search.Searcher
	router   *providers.Router
	cache    *cache.FileCache
	logger   *slog.Logger
}

func NewEngine(cfg Config, searcher search.Searcher, logger *slog.Logger) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	return &Engine{
		cfg:     cfg,
		planner: planner.New(cfg.LLMProvider),
		search:  searcher,
		router:  providers.NewRouter(),
		cache:   cache.New(cfg.CacheFilePath, cfg.CacheTTL),
		logger:  logger,
	}
}

// Run executes the discovery pipeline from scratch on the input Market Graph.
func (e *Engine) Run(ctx context.Context, inputGraph *graph.KnowledgeGraph) (*Result, error) {
	return e.runInternal(ctx, inputGraph, nil)
}

// Resume resumes a previously saved discovery run using checkpoint data.
func (e *Engine) Resume(ctx context.Context, inputGraph *graph.KnowledgeGraph, cp *Checkpoint) (*Result, error) {
	return e.runInternal(ctx, inputGraph, cp)
}

func (e *Engine) runInternal(ctx context.Context, inputGraph *graph.KnowledgeGraph, cp *Checkpoint) (*Result, error) {
	if inputGraph == nil {
		return nil, fmt.Errorf("discovery engine: input graph is nil")
	}

	pipelineStart := time.Now()
	dc := dctx.NewDiscoveryContext()

	var profile planner.ResearchProfile
	var strategyQueries []planner.ProviderQuery
	var rawCompanies []providers.CandidateCompany
	startIndex := 0

	// 1. Planning Stage
	if cp != nil {
		e.logger.Info("resuming_discovery_from_checkpoint",
			"raw_companies_collected", len(cp.RawCompanies),
			"query_index", cp.CurrentIndex,
		)
		profile = cp.Profile
		strategyQueries = cp.Queries
		rawCompanies = cp.RawCompanies
		startIndex = cp.CurrentIndex
	} else {
		e.logger.Info("discovery_planning_started", "root_url", inputGraph.Metadata.RootURL)
		planStart := time.Now()
		plan, err := e.planner.Plan(ctx, inputGraph)
		dc.Metrics.PlannerDuration = time.Since(planStart)
		if err != nil {
			return nil, fmt.Errorf("discovery engine planner failed: %w", err)
		}
		profile = plan.Profile
		strategyQueries = plan.Strategy
		e.logger.Info("discovery_planning_complete", "duration", dc.Metrics.PlannerDuration.Round(time.Millisecond))
	}

	// 2. Collection Stage
	searchStart := time.Now()
	totalQueryCount := 0
	for _, sq := range strategyQueries {
		totalQueryCount += len(sq.Queries)
	}

	currentQueryNum := 0
	for _, sq := range strategyQueries {
		providerName := sq.Provider
		for _, q := range sq.Queries {
			if currentQueryNum < startIndex {
				currentQueryNum++
				continue
			}

			e.logger.Info("searching_provider_query",
				"provider", providerName,
				"query", q,
				"progress", fmt.Sprintf("%d/%d", currentQueryNum+1, totalQueryCount),
			)

			// Try cache first
			var results []search.Result
			var found bool
			if e.cache != nil {
				results, found = e.cache.Get(q)
			}

			if found {
				e.logger.Debug("cache_hit_for_query", "query", q)
			} else {
				var err error
				results, err = e.search.Search(ctx, q)
				if err != nil {
					e.logger.Error("search_failed_for_query", "query", q, "error", err)
				} else if e.cache != nil {
					_ = e.cache.Set(q, results)
				}
			}

			// Route & parse
			parsed, err := e.router.Route(ctx, results)
			if err != nil {
				e.logger.Error("routing_or_parsing_failed", "query", q, "error", err)
			}

			dc.TrackCollected(providerName, len(parsed))
			rawCompanies = append(rawCompanies, parsed...)

			// Save checkpoint
			currentQueryNum++
			_ = e.saveCheckpoint(profile, strategyQueries, currentQueryNum, rawCompanies)
		}
	}
	dc.Metrics.SearchDuration = time.Since(searchStart)

	// 3. Deduplication Stage
	dedupStart := time.Now()
	deduped := deduplicator.Deduplicate(rawCompanies)
	dc.Metrics.DeduplicateDuration = time.Since(dedupStart)
	dc.Metrics.AfterDeduplication = len(deduped)

	// 4. Qualification Stage
	filterStart := time.Now()
	var qualified []qualifier.QualifiedCompany
	totalOpportunityScore := 0
	totalConfidenceScore := 0
	totalMetadataScore := 0
	totalAuthorityScore := 0
	totalConsistencyScore := 0
	totalCoverageScore := 0

	profileBytes, _ := json.Marshal(profile)
	e.logger.Debug("gtm_research_profile_details",
		"raw_json", string(profileBytes),
	)

	for _, c := range deduped {
		qRes := qualifier.Qualify(c, profile, inputGraph, e.cfg.TargetDomain)

		e.logger.Debug("qualified_candidate_status",
			"name", c.Name,
			"score", qRes.OpportunityScore,
			"priority", qRes.Priority,
			"industry_match", qRes.IndustryMatch,
			"icp_match", qRes.ICPMatch,
			"capability_match", qRes.CapabilityMatch,
			"buying_trigger_match", qRes.BuyingTriggerMatch,
			"tech_match", qRes.TechnologyMatch,
			"metadata_quality", qRes.MetadataQuality,
			"reasons", qRes.RejectionReasons,
		)

		// Record candidate type distribution
		dc.Metrics.TopCandidateTypes[qRes.Classification.CandidateType]++

		// Update priority counts
		switch qRes.Priority {
		case qualifier.PriorityHigh:
			dc.Metrics.HighCount++
		case qualifier.PriorityMedium:
			dc.Metrics.MediumCount++
		case qualifier.PriorityLow:
			dc.Metrics.LowCount++
		case qualifier.PriorityReject:
			dc.Metrics.RejectCount++
		}

		if qRes.Priority == qualifier.PriorityReject {
			for _, r := range qRes.RejectionReasons {
				dc.Metrics.TopRejectionReasons[r]++
			}
			continue
		}

		// Record research difficulty distribution for accepted candidates
		dc.Metrics.TopResearchDifficulties[qRes.ResearchDifficulty]++

		// Track matches
		for _, capMatch := range qRes.MatchedCapabilities {
			dc.Metrics.TopCapabilities[capMatch.Value]++
		}
		for _, trigMatch := range qRes.MatchedBuyingTriggers {
			dc.Metrics.TopTriggers[trigMatch.Value]++
		}
		for _, techMatch := range qRes.MatchedTechnologies {
			dc.Metrics.TopTechnologies[techMatch.Value]++
		}
		for _, ind := range qRes.MatchedIndustries {
			dc.Metrics.TopIndustries[ind]++
		}

		totalOpportunityScore += qRes.OpportunityScore
		totalConfidenceScore += qRes.CandidateConfidence
		totalMetadataScore += qRes.ConfidenceDetails.MetadataScore
		totalAuthorityScore += qRes.ConfidenceDetails.AuthorityScore
		totalConsistencyScore += qRes.ConfidenceDetails.ConsistencyScore
		totalCoverageScore += qRes.ConfidenceDetails.CoverageScore

		qualified = append(qualified, qualifier.QualifiedCompany{
			DeduplicatedCompany: c,
			Qualification:       qRes,
		})
	}

	// Sort qualified by OpportunityScore (descending), CandidateConfidence (descending), name (alphabetical)
	sort.Slice(qualified, func(i, j int) bool {
		qi := qualified[i]
		qj := qualified[j]
		if qi.Qualification.OpportunityScore != qj.Qualification.OpportunityScore {
			return qi.Qualification.OpportunityScore > qj.Qualification.OpportunityScore
		}
		if qi.Qualification.CandidateConfidence != qj.Qualification.CandidateConfidence {
			return qi.Qualification.CandidateConfidence > qj.Qualification.CandidateConfidence
		}
		return strings.Compare(strings.ToLower(qi.Name), strings.ToLower(qj.Name)) < 0
	})

	selected := qualified
	if len(selected) > e.cfg.MaxCompanies {
		selected = selected[:e.cfg.MaxCompanies]
	}

	// Assign research priority sequence
	for idx := range selected {
		selected[idx].ResearchPriority = idx + 1
	}

	dc.Metrics.FilterDuration = time.Since(filterStart)
	dc.Metrics.AfterFilters = len(qualified)
	dc.Metrics.Selected = len(selected)

	if len(qualified) > 0 {
		dc.Metrics.AvgOpportunityScore = float64(totalOpportunityScore) / float64(len(qualified))
		dc.Metrics.AvgConfidence = float64(totalConfidenceScore) / float64(len(qualified))
		dc.Metrics.AvgMetadataScore = float64(totalMetadataScore) / float64(len(qualified))
		dc.Metrics.AvgAuthorityScore = float64(totalAuthorityScore) / float64(len(qualified))
		dc.Metrics.AvgConsistencyScore = float64(totalConsistencyScore) / float64(len(qualified))
		dc.Metrics.AvgCoverageScore = float64(totalCoverageScore) / float64(len(qualified))
	}

	// Track accepted/rejected stats for providers
	for _, c := range selected {
		for _, p := range c.Providers {
			dc.TrackAccepted(p, 1)
		}
	}
	rejectedMap := make(map[string]bool)
	for _, c := range selected {
		rejectedMap[c.Website] = true
	}
	for _, c := range rawCompanies {
		if !rejectedMap[c.Website] {
			dc.TrackRejected(c.Provider, 1)
		}
	}

	// 5. Validation Stage
	valStart := time.Now()
	if err := validator.Validate(selected); err != nil {
		dc.Metrics.ValidationDuration = time.Since(valStart)
		return nil, fmt.Errorf("discovery engine: validation failed: %w", err)
	}
	dc.Metrics.ValidationDuration = time.Since(valStart)

	// Clear checkpoint
	_ = e.clearCheckpoint()

	// 6. Enrich Output Knowledge Graph
	outputGraph := enrichGraph(inputGraph, selected, e.cfg.ModelName)

	dc.Metrics.TotalDuration = time.Since(pipelineStart)

	return &Result{
		Graph:   outputGraph,
		Metrics: dc.Metrics,
	}, nil
}

func (e *Engine) saveCheckpoint(profile planner.ResearchProfile, queries []planner.ProviderQuery, idx int, companies []providers.CandidateCompany) error {
	cp := Checkpoint{
		Profile:      profile,
		Queries:      queries,
		CurrentIndex: idx,
		RawCompanies: companies,
	}
	bytes, err := json.MarshalIndent(cp, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(e.cfg.CheckpointFilePath, bytes, 0644)
}

func (e *Engine) clearCheckpoint() error {
	return os.Remove(e.cfg.CheckpointFilePath)
}

func enrichGraph(inputGraph *graph.KnowledgeGraph, selected []qualifier.QualifiedCompany, modelName string) *graph.KnowledgeGraph {
	// Copy metadata and build output graph by copying nodes/edges
	out := graph.NewKnowledgeGraph(inputGraph.Metadata.RootURL)
	out.Metadata = inputGraph.Metadata
	out.Metadata.EngineVersion = "1.2.0"
	out.Metadata.UpdatedAt = time.Now().UTC()

	// Copy all existing nodes
	for id, n := range inputGraph.Nodes {
		nodeCopy := *n
		out.Nodes[id] = &nodeCopy
	}
	// Copy all existing relationships
	for _, r := range inputGraph.Relationships {
		relCopy := *r
		out.Relationships = append(out.Relationships, &relCopy)
	}

	// Add new Discovery nodes and relationships
	for _, c := range selected {
		compID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, c.Name)

		compNode := &graph.Node{
			ID:            compID,
			Type:          graph.NodeTypeCandidateCompany,
			Value:         c.Name,
			CanonicalName: c.Name,
			Aliases:       c.Aliases,
			Confidence:    c.Qualification.CandidateConfidence,
			SourceCount:   len(c.Providers),
			CreatedAt:     time.Now().UTC(),
			UpdatedAt:     time.Now().UTC(),
			Trace: graph.TraceInfo{
				ExtractionID:    "qualification_" + compID,
				PromptVersion:   "1.5.0",
				Model:           modelName,
				SourceExtractor: "qualification_engine",
			},
			Properties: map[string]string{
				"website":                 c.Website,
				"description":             c.Description,
				"industry":                c.Industry,
				"employees":               c.Employees,
				"funding":                 c.Funding,
				"location":                c.Location,
				"opportunity_score":       fmt.Sprintf("%d", c.Qualification.OpportunityScore),
				"score_breakdown":         serializeJSON(c.Qualification.ScoreBreakdown),
				"candidate_confidence":    fmt.Sprintf("%d", c.Qualification.CandidateConfidence),
				"research_priority":       fmt.Sprintf("%d", c.ResearchPriority),
				"priority":                string(c.Qualification.Priority),
				"discovery_status":        c.Qualification.Status,
				"qualification_version":   c.Qualification.QualificationVersion,
				"classification":          serializeJSON(c.Qualification.Classification),
				"primary_industry":        c.Qualification.PrimaryIndustry,
				"secondary_industries":    serializeJSON(c.Qualification.SecondaryIndustries),
				"industry_confidence":     fmt.Sprintf("%d", c.Qualification.IndustryConfidence),
				"industry_evidence":       serializeJSON(c.Qualification.IndustryEvidence),
				"confidence_details":      serializeJSON(c.Qualification.ConfidenceDetails),
				"research_difficulty":     c.Qualification.ResearchDifficulty,
				"missing_information":     serializeJSON(c.Qualification.MissingInformation),
				"selection_reasons":       serializeJSON(c.Qualification.SelectionReasons),
				"rejection_reasons":       serializeJSON(c.Qualification.RejectionReasons),
				"matched_capabilities":     serializeJSON(c.Qualification.MatchedCapabilities),
				"matched_buying_triggers": serializeJSON(c.Qualification.MatchedBuyingTriggers),
				"matched_technologies":    serializeJSON(c.Qualification.MatchedTechnologies),
				"matched_industries":      serializeJSON(c.Qualification.MatchedIndustries),
				"matched_icp_dimensions":  serializeJSON(c.Qualification.MatchedICPDimensions),
			},
		}
		out.AddNode(compNode)

		// Add selection reasons
		for _, r := range c.Qualification.SelectionReasons {
			reasonID := fmt.Sprintf("reason_%x", sha256.Sum256([]byte(r)))[:15]
			reasonNode := &graph.Node{
				ID:            reasonID,
				Type:          graph.NodeTypeSelectionReason,
				Value:         r,
				CanonicalName: r,
				Confidence:    100,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
			}
			out.AddNode(reasonNode)

			// Rel: Company -> SELECTED_FOR -> Reason
			relID := graph.GenerateRelationshipID(compID, reasonID, graph.RelTypeSelectedFor)
			_ = out.AddRelationship(&graph.Relationship{
				ID:         relID,
				SourceID:   compID,
				TargetID:   reasonID,
				Type:       graph.RelTypeSelectedFor,
				Confidence: 100,
				CreatedAt:  time.Now().UTC(),
			})
		}

		// Add discovery sources
		for _, u := range c.ProviderURLs {
			srcID := fmt.Sprintf("source_%x", sha256.Sum256([]byte(u)))[:15]
			providerName := getProviderFromURL(u)

			srcNode := &graph.Node{
				ID:            srcID,
				Type:          graph.NodeTypeDiscoverySource,
				Value:         providerName + " URL",
				CanonicalName: providerName + " URL",
				Confidence:    100,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
				Properties: map[string]string{
					"url":      u,
					"provider": providerName,
				},
			}
			out.AddNode(srcNode)

			// Rel: Company -> DISCOVERED_VIA -> Source
			relID := graph.GenerateRelationshipID(compID, srcID, graph.RelTypeDiscoveredVia)
			_ = out.AddRelationship(&graph.Relationship{
				ID:         relID,
				SourceID:   compID,
				TargetID:   srcID,
				Type:       graph.RelTypeDiscoveredVia,
				Confidence: 100,
				CreatedAt:  time.Now().UTC(),
			})
		}
	}

	return out
}

func serializeJSON(v interface{}) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func getProviderFromURL(u string) string {
	lower := strings.ToLower(u)
	if strings.Contains(lower, "crunchbase.com") {
		return "Crunchbase"
	}
	if strings.Contains(lower, "ycombinator.com") {
		return "YC"
	}
	if strings.Contains(lower, "producthunt.com") {
		return "Product Hunt"
	}
	if strings.Contains(lower, "github.com") {
		return "GitHub"
	}
	return "Google"
}
