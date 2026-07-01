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
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/classifier"
	dctx "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/context"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/deduplicator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/entity"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providers"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/resolver"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/buyer"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/validator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type Checkpoint struct {
	Plan         planner.Plan            `json:"plan"`
	CurrentIndex int                     `json:"current_index"`
	Mentions     []entity.EntityMention  `json:"mentions"`
}

type Result struct {
	Graph   *graph.KnowledgeGraph
	Metrics *dctx.PipelineMetrics
}

type Engine struct {
	cfg        Config
	planner    *planner.Planner
	reasoner   *qualifier.Reasoner
	search     search.Searcher
	router     *providers.Router
	cache      *cache.FileCache
	classifier *classifier.Classifier
	extractor  *entity.Extractor
	logger     *slog.Logger
}

func NewEngine(cfg Config, searcher search.Searcher, logger *slog.Logger) *Engine {
	if logger == nil {
		logger = slog.Default()
	}
	return &Engine{
		cfg:        cfg,
		planner:    planner.New(cfg.LLMProvider),
		reasoner:   qualifier.NewReasoner(cfg.LLMProvider),
		search:     searcher,
		router:     providers.NewRouter(),
		cache:      cache.New(cfg.CacheFilePath, cfg.CacheTTL),
		classifier: classifier.New(),
		extractor:  entity.New(cfg.LLMProvider),
		logger:     logger,
	}
}

// Run executes the discovery pipeline from scratch on both the Market and Business Graphs.
func (e *Engine) Run(ctx context.Context, marketGraph *graph.KnowledgeGraph, businessGraph *graph.KnowledgeGraph) (*Result, error) {
	return e.runInternal(ctx, marketGraph, businessGraph, nil)
}

// Resume resumes a previously saved discovery run using checkpoint data.
func (e *Engine) Resume(ctx context.Context, marketGraph *graph.KnowledgeGraph, businessGraph *graph.KnowledgeGraph, cp *Checkpoint) (*Result, error) {
	return e.runInternal(ctx, marketGraph, businessGraph, cp)
}

func (e *Engine) runInternal(ctx context.Context, inputGraph *graph.KnowledgeGraph, businessGraph *graph.KnowledgeGraph, cp *Checkpoint) (*Result, error) {
	if inputGraph == nil {
		return nil, fmt.Errorf("discovery engine: input graph is nil")
	}

	pipelineStart := time.Now()
	dc := dctx.NewDiscoveryContext()

	var profile planner.ResearchProfile
	var allMentions []entity.EntityMention
	startIndex := 0
	var vendorSummary string // used in Stage 5 reasoning
	var plannerPlan *planner.Plan

	// 1. Planning Stage
	if cp != nil {
		e.logger.Info("resuming_discovery_from_checkpoint",
			"mentions_collected", len(cp.Mentions),
			"query_index", cp.CurrentIndex,
		)
		plannerPlan = &cp.Plan
		allMentions = cp.Mentions
		startIndex = cp.CurrentIndex
	} else {
		e.logger.Info("discovery_planning_started", "root_url", inputGraph.Metadata.RootURL)
		planStart := time.Now()
		var err error
		plannerPlan, err = e.planner.Plan(ctx, inputGraph, businessGraph)
		dc.Metrics.PlannerDuration = time.Since(planStart)
		if err != nil {
			return nil, fmt.Errorf("discovery engine planner failed: %w", err)
		}

		// Log the LLM-generated hypotheses so the user can see the AI reasoning
		if len(plannerPlan.Hypotheses) > 0 {
			e.logger.Info("discovery_hypotheses_generated", "count", len(plannerPlan.Hypotheses))
			for i, h := range plannerPlan.Hypotheses {
				e.logger.Debug("discovery_hypothesis", "index", i+1, "hypothesis", h)
			}
		}
	}

	// Map to ResearchProfile
	profile = planner.ResearchProfile{
		PrimaryIndustries:    plannerPlan.TargetIndustries,
		Regions:              []string{"North America", "Europe"},
		EmployeeSizeRanges:   []string{"11-50", "51-200", "201-500", "501-1000", "1001-5000", "5001-10000", "10000+"},
		Keywords:             []string{},
		Technologies:         []string{},
		BusinessModels:       []string{"B2B", "SaaS"},
		NegativeIndustries:   plannerPlan.NegativeSignals,
		NegativeCompanyTypes: []string{"agency", "freelance", "university", "government"},
		BuyingTriggerHints:   plannerPlan.RequiredSignals,
	}

	vendorSummary = buildVendorSummaryFromPlan(plannerPlan, inputGraph, businessGraph)

	// Build query tasks
	type QueryTask struct {
		Query         string
		Source        string // "Company Search" or "Intent Discovery"
		IntentType    string // Hiring, Migration, etc.
		TargetSources []string
	}
	var queryTasks []QueryTask
	for _, q := range plannerPlan.CompanyQueries {
		queryTasks = append(queryTasks, QueryTask{
			Query:  q,
			Source: "Company Search",
		})
	}
	for _, item := range plannerPlan.IntentSearchPlan {
		for _, kw := range item.Keywords {
			queryTasks = append(queryTasks, QueryTask{
				Query:         kw,
				Source:        "Intent Discovery",
				IntentType:    item.Type,
				TargetSources: item.TargetPostSources,
			})
		}
	}

	// 2. Collection Stage
	searchStart := time.Now()
	totalQueryCount := len(queryTasks)

	currentQueryNum := 0
	for _, task := range queryTasks {
		if currentQueryNum < startIndex {
			currentQueryNum++
			continue
		}

		formattedQuery := task.Query
		if task.Source == "Company Search" {
			if !strings.Contains(strings.ToLower(formattedQuery), "site:") {
				formattedQuery = "site:linkedin.com/company/ " + formattedQuery
			}
		} else if task.Source == "Intent Discovery" {
			if !strings.Contains(strings.ToLower(formattedQuery), "site:") {
				formattedQuery = "site:linkedin.com/posts/ " + formattedQuery
			}
		}

		e.logger.Info("searching_provider_query",
			"source", task.Source,
			"intent_type", task.IntentType,
			"query", formattedQuery,
			"progress", fmt.Sprintf("%d/%d", currentQueryNum+1, totalQueryCount),
		)

		// Try cache first
		var results []search.Result
		var found bool
		if e.cache != nil {
			results, found = e.cache.Get(formattedQuery)
		}

		if found {
			e.logger.Debug("cache_hit_for_query", "query", formattedQuery)
		} else {
			var err error
			results, err = e.search.Search(ctx, formattedQuery)
			if err != nil {
				e.logger.Error("search_failed_for_query", "query", formattedQuery, "error", err)
			} else if e.cache != nil {
				_ = e.cache.Set(formattedQuery, results)
			}
		}

		// Entity-centric Extraction
		for _, res := range results {
			pt := e.classifier.Classify(ctx, res)
			if task.Source == "Intent Discovery" && pt != classifier.LinkedInPost {
				pt = classifier.LinkedInPost
			}
			mentions := e.extractor.Extract(ctx, res, pt, task.Query, "LinkedIn", task.IntentType)
			for i := range mentions {
				mentions[i].DiscoverySource = task.Source
			}
			allMentions = append(allMentions, mentions...)
		}

		dc.TrackCollected("LinkedIn", len(results))

		// Save checkpoint
		currentQueryNum++
		_ = e.saveCheckpoint(*plannerPlan, currentQueryNum, allMentions)
	}
	dc.Metrics.SearchDuration = time.Since(searchStart)

	// 3. Resolution & Validation Stage
	e.logger.Info("resolving_canonical_companies", "mentions_count", len(allMentions))
	resolvedCompanies := resolver.Resolve(ctx, e.cfg.LLMProvider, allMentions)

	// Calculate total queries run for search results metric
	totalQueryCount = len(plannerPlan.CompanyQueries)
	for _, item := range plannerPlan.IntentSearchPlan {
		totalQueryCount += len(item.Keywords)
	}

	var totalResConf int
	var peopleFiltered int
	var companiesFiltered int
	var domainsResolved int
	var intentPostsParsed int
	var mentionedCompaniesCount int
	var evidenceCount int
	var publishersResolved int
	var candidatesRejected int

	var rawCompanies []providers.CandidateCompany
	for _, rc := range resolvedCompanies {
		evidenceCount += len(rc.Evidences)
		totalResConf += rc.ResolutionConfidence

		if rc.DiscoveryStatus == "REJECTED" {
			candidatesRejected++
			hasResolutionLow := false
			hasConfidenceLow := false
			for _, r := range rc.RejectionReasons {
				if strings.Contains(r, "Resolution confidence") {
					hasResolutionLow = true
				}
				if strings.Contains(r, "Low Discovery Confidence") {
					hasConfidenceLow = true
				}
			}
			if hasResolutionLow || hasConfidenceLow {
				companiesFiltered++
			}
		} else {
			publishersResolved++
		}

		isPerson := false
		for _, r := range rc.RejectionReasons {
			if strings.Contains(strings.ToLower(r), "person") || strings.Contains(strings.ToLower(r), "profile") {
				isPerson = true
				break
			}
		}
		if isPerson || strings.Contains(strings.ToLower(rc.ExplainReason), "person") || strings.Contains(strings.ToLower(rc.ExplainReason), "profile") {
			peopleFiltered++
		}

		if len(rc.ResolvedDomains) > 0 {
			domainsResolved++
		}

		for _, ev := range rc.Evidences {
			if ev.PageType == "LinkedInPost" {
				intentPostsParsed++
			}
			mentionedCompaniesCount += len(ev.MentionedCompanies)
		}

		web := ""
		if len(rc.ResolvedDomains) > 0 {
			web = rc.ResolvedDomains[0].Domain
			if !strings.HasPrefix(web, "http") {
				web = "https://" + web
			}
		}
		fallbackURL := ""
		if len(rc.Evidences) > 0 {
			fallbackURL = rc.Evidences[0].URL
		}

		rawCompanies = append(rawCompanies, providers.CandidateCompany{
			Name:                 rc.Name,
			Website:              web,
			Description:          rc.Description,
			Industry:             "Technology",
			Employees:            "11-50",
			Funding:              "Seed",
			Location:             "United States",
			Confidence:           float64(rc.EntityConfidence),
			Provider:             strings.Join(rc.DiscoveredFrom, ", "),
			ProviderURL:          fallbackURL,
			Aliases:              rc.Aliases,
			Evidences:            rc.Evidences,
			ResolvedDomains:      rc.ResolvedDomains,
			EntityConfidence:     rc.EntityConfidence,
			DiscoveryRelevance:   rc.DiscoveryRelevance,
			DiscoveredFrom:       rc.DiscoveredFrom,
			DiscoveryStage:       rc.DiscoveryStage,
			DiscoveryStatus:      rc.DiscoveryStatus,
			RejectionStage:       rc.RejectionStage,
			RejectionReasons:     rc.RejectionReasons,
			DiscoverySources:     rc.DiscoverySources,
			DiscoveryConfidence:  rc.DiscoveryConfidence,
			Signals:              rc.Signals,
			PublisherCompany:     rc.PublisherCompany,
			MentionedCompanies:   rc.MentionedCompanies,
			ResolutionConfidence: rc.ResolutionConfidence,
			CompanyType:          rc.CompanyType,
			ExplainReason:        rc.ExplainReason,
		})
	}

	dc.Metrics.SearchResults = totalQueryCount
	dc.Metrics.PagesParsed = len(allMentions)
	dc.Metrics.PeopleFiltered = peopleFiltered
	dc.Metrics.CompaniesFiltered = companiesFiltered
	dc.Metrics.DomainsResolved = domainsResolved
	dc.Metrics.IntentPostsParsed = intentPostsParsed
	dc.Metrics.MentionedCompaniesCount = mentionedCompaniesCount
	dc.Metrics.EvidenceCount = evidenceCount
	dc.Metrics.PublishersResolved = publishersResolved
	dc.Metrics.CandidatesRejected = candidatesRejected
	if len(resolvedCompanies) > 0 {
		dc.Metrics.AvgResolutionConfidence = float64(totalResConf) / float64(len(resolvedCompanies))
	}

	// 4. Deduplication Stage
	dedupStart := time.Now()
	deduped := deduplicator.Deduplicate(rawCompanies)
	dc.Metrics.DeduplicateDuration = time.Since(dedupStart)
	dc.Metrics.AfterDeduplication = len(deduped)
	dc.Metrics.CandidatesCreated = len(deduped)

	if dc.Metrics.CandidatesCreated > 0 {
		dc.Metrics.PublisherResolutionRate = (float64(dc.Metrics.PublishersResolved) / float64(dc.Metrics.CandidatesCreated)) * 100
	}

	// 5. Qualification Stage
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

	for idx := range deduped {
		c := &deduped[idx]
		qRes := qualifier.Qualify(*c, profile, inputGraph, e.cfg.TargetDomain)

		// Overwrite qualification for already rejected/validation-failed candidates
		if c.DiscoveryStatus == "REJECTED" {
			qRes.Priority = qualifier.PriorityReject
			qRes.Status = "REJECTED"
			qRes.RejectionReasons = append(qRes.RejectionReasons, c.RejectionReasons...)
		}

		c.DiscoveryConfidence = calculateDiscoveryConfidence(*c, qRes)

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

		// Record research difficulty distribution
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

		// Run Buyer Eligibility Reasoning (NEW)
		var bEligibility buyer.BuyerEligibility
		if c.DiscoveryStatus == "REJECTED" {
			bEligibility = buyer.BuyerEligibility{
				Category:          "UNKNOWN",
				BuyingProbability: "NO",
				CommercialFit:     0,
				RecommendedAction: "REJECT",
				Reason:            strings.Join(c.RejectionReasons, ", "),
			}
		} else {
			var negativeTargets []string
			for _, nt := range profile.NegativeCompanyTypes {
				negativeTargets = append(negativeTargets, nt)
			}
			for _, nt := range profile.NegativeIndustries {
				negativeTargets = append(negativeTargets, nt)
			}
			if inputGraph != nil {
				for _, n := range inputGraph.GetNodesByType(graph.NodeTypeNegativeTarget) {
					negativeTargets = append(negativeTargets, n.Value)
				}
			}

			var err error
			bEligibility, err = buyer.RunEligibilityReasoning(ctx, e.cfg.LLMProvider, businessGraph, inputGraph, *c, qRes.Classification.CandidateType, negativeTargets, e.cfg.TargetDomain)
			if err != nil {
				e.logger.Warn("buyer_eligibility_reasoning_failed", "company", c.Name, "error", err)
				bEligibility = buyer.BuyerEligibility{
					Category:          "UNKNOWN",
					BuyingProbability: "UNCERTAIN",
					CommercialFit:     50,
					RecommendedAction: "RESEARCH_REQUIRED",
					Reason:            "Failed to run LLM eligibility check: " + err.Error(),
				}
			} else if bEligibility.RecommendedAction == "REJECT" {
				c.DiscoveryStatus = "REJECTED"
				c.RejectionStage = "Validation"
				c.RejectionReasons = append(c.RejectionReasons, bEligibility.Reason)
				
				qRes.Priority = qualifier.PriorityReject
				qRes.Status = "REJECTED"
				qRes.RejectionReasons = append(qRes.RejectionReasons, bEligibility.Reason)
			}
		}

		// Keep lifecycle stages updated
		if c.DiscoveryStatus != "REJECTED" {
			c.DiscoveryStatus = "QUALIFIED"
		}
		c.DiscoveryStage = "QUALIFIED"

		qualified = append(qualified, qualifier.QualifiedCompany{
			DeduplicatedCompany: *c,
			Qualification:       qRes,
			BuyerEligibility:    &bEligibility,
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

	// 6. Deep Evidence Reasoning Stage (LLM)
	if !e.cfg.SkipEvidenceReasoning && vendorSummary != "" && len(selected) > 0 {
		reasoningStart := time.Now()
		e.logger.Info("evidence_reasoning_started", "candidate_count", len(selected))
		for i := range selected {
			c := &selected[i]
			// Skip deep reasoning for already rejected candidates
			if c.DiscoveryStatus == "REJECTED" {
				continue
			}

			reasoning, err := e.reasoner.Reason(ctx, c.DeduplicatedCompany, c.Qualification, vendorSummary)
			if err != nil {
				e.logger.Warn("evidence_reasoning_failed", "company", c.Name, "error", err)
				continue
			}
			c.Qualification.EvidenceReasoning = reasoning
			if reasoning.RequiresResearch {
				c.Qualification.Status = "RESEARCH_PENDING"
				c.DiscoveryStatus = "RESEARCH_PENDING"
				c.DiscoveryStage = "RESEARCH_PENDING"
			}
			e.logger.Debug("evidence_reasoning_complete",
				"company", c.Name,
				"confidence", reasoning.Confidence,
				"requires_research", reasoning.RequiresResearch,
			)
		}
		e.logger.Info("evidence_reasoning_complete", "duration", time.Since(reasoningStart).Round(time.Millisecond))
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
		if c.DiscoveryStatus != "REJECTED" {
			for _, p := range c.Providers {
				dc.TrackAccepted(p, 1)
			}
		}
	}
	rejectedMap := make(map[string]bool)
	for _, c := range selected {
		if c.DiscoveryStatus != "REJECTED" {
			rejectedMap[c.Website] = true
		}
	}
	for _, c := range rawCompanies {
		if !rejectedMap[c.Website] {
			dc.TrackRejected(c.Provider, 1)
		}
	}

	// 7. Validation Stage
	valStart := time.Now()
	// Filter commercial verified ones to run standard validator
	var validationTargets []qualifier.QualifiedCompany
	for _, c := range selected {
		if c.DiscoveryStatus != "REJECTED" {
			validationTargets = append(validationTargets, c)
		}
	}
	if err := validator.Validate(validationTargets); err != nil {
		dc.Metrics.ValidationDuration = time.Since(valStart)
		return nil, fmt.Errorf("discovery engine: validation failed: %w", err)
	}
	dc.Metrics.ValidationDuration = time.Since(valStart)

	// Clear checkpoint
	_ = e.clearCheckpoint()

	// 8. Enrich Output Knowledge Graph
	outputGraph := enrichGraph(inputGraph, selected, e.cfg.ModelName, plannerPlan)

	dc.Metrics.TotalDuration = time.Since(pipelineStart)

	return &Result{
		Graph:   outputGraph,
		Metrics: dc.Metrics,
	}, nil
}

func (e *Engine) saveCheckpoint(plan planner.Plan, idx int, mentions []entity.EntityMention) error {
	cp := Checkpoint{
		Plan:         plan,
		CurrentIndex: idx,
		Mentions:     mentions,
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

func enrichGraph(inputGraph *graph.KnowledgeGraph, selected []qualifier.QualifiedCompany, modelName string, plan *planner.Plan) *graph.KnowledgeGraph {
	out := graph.NewKnowledgeGraph(inputGraph.Metadata.RootURL)
	out.Metadata = inputGraph.Metadata
	out.Metadata.EngineVersion = "1.6.0"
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

	// Find the root vendor company node
	var vendorNode *graph.Node
	for _, n := range out.Nodes {
		if n.Type == graph.NodeTypeCompany {
			vendorNode = n
			break
		}
	}

	// 1. Add Hypothesis and Query nodes from the planner plan
	if plan != nil {
		for _, h := range plan.Hypotheses {
			hypID := graph.GenerateNodeID(graph.NodeTypeHypothesis, h)
			out.AddNode(&graph.Node{
				ID:            hypID,
				Type:          graph.NodeTypeHypothesis,
				Value:         h,
				CanonicalName: h,
				Confidence:    100,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
			})
		}
		for _, q := range plan.CompanyQueries {
			queryID := graph.GenerateNodeID(graph.NodeTypeQuery, q)
			out.AddNode(&graph.Node{
				ID:            queryID,
				Type:          graph.NodeTypeQuery,
				Value:         q,
				CanonicalName: q,
				Confidence:    100,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
			})

			matchedHyp := ""
			if len(plan.Hypotheses) > 0 {
				matchedHyp = plan.Hypotheses[0]
			}
			if matchedHyp != "" {
				hypID := graph.GenerateNodeID(graph.NodeTypeHypothesis, matchedHyp)
				_ = out.AddRelationship(&graph.Relationship{
					ID:         graph.GenerateRelationshipID(queryID, hypID, graph.RelTypeGeneratedFrom),
					SourceID:   queryID,
					TargetID:   hypID,
					Type:       graph.RelTypeGeneratedFrom,
					Confidence: 100,
					CreatedAt:  time.Now().UTC(),
				})
			}
		}
		for _, item := range plan.IntentSearchPlan {
			for _, q := range item.Keywords {
				queryID := graph.GenerateNodeID(graph.NodeTypeQuery, q)
				out.AddNode(&graph.Node{
					ID:            queryID,
					Type:          graph.NodeTypeQuery,
					Value:         q,
					CanonicalName: q,
					Confidence:    100,
					CreatedAt:     time.Now().UTC(),
					UpdatedAt:     time.Now().UTC(),
				})

				matchedHyp := ""
				if len(plan.Hypotheses) > 0 {
					matchedHyp = plan.Hypotheses[0]
				}
				if matchedHyp != "" {
					hypID := graph.GenerateNodeID(graph.NodeTypeHypothesis, matchedHyp)
					_ = out.AddRelationship(&graph.Relationship{
						ID:         graph.GenerateRelationshipID(queryID, hypID, graph.RelTypeGeneratedFrom),
						SourceID:   queryID,
						TargetID:   hypID,
						Type:       graph.RelTypeGeneratedFrom,
						Confidence: 100,
						CreatedAt:  time.Now().UTC(),
					})
				}
			}
		}
	}

	// 2. Add Candidate Companies and Evidences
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
				PromptVersion:   "1.6.0",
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
				"matched_capabilities":    serializeJSON(c.Qualification.MatchedCapabilities),
				"matched_buying_triggers": serializeJSON(c.Qualification.MatchedBuyingTriggers),
				"matched_technologies":    serializeJSON(c.Qualification.MatchedTechnologies),
				"matched_industries":      serializeJSON(c.Qualification.MatchedIndustries),
				"matched_icp_dimensions":  serializeJSON(c.Qualification.MatchedICPDimensions),
				"github":                  c.GitHub,
				"linkedin":                c.LinkedIn,
				"blog":                    c.Blog,
				"pricing":                 c.Pricing,
				"technologies":            serializeJSON(c.Technologies),
				"hiring_pages":            serializeJSON(c.HiringPages),
				"integrations":            serializeJSON(c.Integrations),
				"snippets":                serializeJSON(c.Snippets),
				"evidence_urls":           serializeJSON(c.EvidenceURLs),
				"evidence_reasoning":      serializeJSON(c.Qualification.EvidenceReasoning),

				// Phase 1.6 Custom properties
				"entity_confidence":       fmt.Sprintf("%d", c.EntityConfidence),
				"discovery_relevance":     fmt.Sprintf("%d", c.DiscoveryRelevance),
				"discovered_from":         serializeJSON(c.DiscoveredFrom),
				"discovery_stage":         c.DiscoveryStage,
				"discovery_status":        c.DiscoveryStatus,
				"rejection_stage":         c.RejectionStage,
				"discovery_sources":       serializeJSON(c.DiscoverySources),
				"discovery_confidence":    fmt.Sprintf("%d", c.DiscoveryConfidence),
				"signals":                 serializeJSON(c.Signals),

				// Phase 1.7 Buyer Eligibility properties
				"commercial_fit":          fmt.Sprintf("%d", func() int {
					if c.BuyerEligibility != nil {
						return c.BuyerEligibility.CommercialFit
					}
					return 0
				}()),
			},
		}
		out.AddNode(compNode)

		// Ensure BusinessGraph and MarketGraph representation nodes exist
		bizGraphNodeID := "business_graph_metadata"
		if _, ok := out.Nodes[bizGraphNodeID]; !ok {
			out.AddNode(&graph.Node{
				ID:            bizGraphNodeID,
				Type:          graph.NodeTypeBusinessGraph,
				Value:         "Business Knowledge Graph",
				CanonicalName: "Business Knowledge Graph",
				Confidence:    100,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
			})
		}
		mktGraphNodeID := "market_graph_metadata"
		if _, ok := out.Nodes[mktGraphNodeID]; !ok {
			out.AddNode(&graph.Node{
				ID:            mktGraphNodeID,
				Type:          graph.NodeTypeMarketGraph,
				Value:         "Market Knowledge Graph",
				CanonicalName: "Market Knowledge Graph",
				Confidence:    100,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
			})
		}

		// Add Buyer Eligibility Node and relationships
		if c.BuyerEligibility != nil {
			eligNodeID := fmt.Sprintf("buyer_eligibility_%s", compID)
			out.AddNode(&graph.Node{
				ID:            eligNodeID,
				Type:          graph.NodeTypeBuyerEligibility,
				Value:         fmt.Sprintf("Buyer Eligibility for %s", c.Name),
				CanonicalName: fmt.Sprintf("Buyer Eligibility for %s", c.Name),
				Confidence:    c.BuyerEligibility.Confidence,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
				Properties: map[string]string{
					"category":               c.BuyerEligibility.Category,
					"buying_probability":     c.BuyerEligibility.BuyingProbability,
					"commercial_fit":         fmt.Sprintf("%d", c.BuyerEligibility.CommercialFit),
					"confidence":             fmt.Sprintf("%d", c.BuyerEligibility.Confidence),
					"reason":                 c.BuyerEligibility.Reason,
					"recommended_action":     c.BuyerEligibility.RecommendedAction,
					"supporting_evidence":    serializeJSON(c.BuyerEligibility.SupportingEvidence),
					"contradicting_evidence": serializeJSON(c.BuyerEligibility.ContradictingEvidence),
					"missing_evidence":       serializeJSON(c.BuyerEligibility.MissingEvidence),
				},
			})

			// Rel: Candidate -HAS_BUYER_ELIGIBILITY-> BuyerEligibility
			_ = out.AddRelationship(&graph.Relationship{
				ID:         graph.GenerateRelationshipID(compID, eligNodeID, graph.RelTypeHasBuyerEligibility),
				SourceID:   compID,
				TargetID:   eligNodeID,
				Type:       graph.RelTypeHasBuyerEligibility,
				Confidence: 100,
				CreatedAt:  time.Now().UTC(),
			})

			// Rel: BuyerEligibility -DERIVED_FROM-> BusinessGraph
			_ = out.AddRelationship(&graph.Relationship{
				ID:         graph.GenerateRelationshipID(eligNodeID, bizGraphNodeID, graph.RelTypeDerivedFrom),
				SourceID:   eligNodeID,
				TargetID:   bizGraphNodeID,
				Type:       graph.RelTypeDerivedFrom,
				Confidence: 100,
				CreatedAt:  time.Now().UTC(),
			})

			// Rel: BuyerEligibility -DERIVED_FROM-> MarketGraph
			_ = out.AddRelationship(&graph.Relationship{
				ID:         graph.GenerateRelationshipID(eligNodeID, mktGraphNodeID, graph.RelTypeDerivedFrom),
				SourceID:   eligNodeID,
				TargetID:   mktGraphNodeID,
				Type:       graph.RelTypeDerivedFrom,
				Confidence: 100,
				CreatedAt:  time.Now().UTC(),
			})

			// Rel: BuyerEligibility -SUPPORTED_BY-> Evidence
			for _, ev := range c.Evidences {
				evidenceID := graph.GenerateNodeID(graph.NodeTypeEvidence, ev.URL)
				_ = out.AddRelationship(&graph.Relationship{
					ID:         graph.GenerateRelationshipID(eligNodeID, evidenceID, graph.RelTypeSupportedBy),
					SourceID:   eligNodeID,
					TargetID:   evidenceID,
					Type:       graph.RelTypeSupportedBy,
					Confidence: ev.Confidence,
					CreatedAt:  time.Now().UTC(),
				})
			}
		}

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

		// 1. Link CandidateCompany -> DISCOVERED_FROM -> DiscoverySource
		for _, src := range c.DiscoverySources {
			srcNodeID := "discovery_source_company"
			srcName := "Company Discovery"
			if src == "Intent Discovery" {
				srcNodeID = "discovery_source_intent"
				srcName = "Intent Discovery"
			}
			
			// Ensure DiscoverySource node exists
			if _, ok := out.Nodes[srcNodeID]; !ok {
				out.AddNode(&graph.Node{
					ID:            srcNodeID,
					Type:          graph.NodeTypeDiscoverySource,
					Value:         srcName,
					CanonicalName: srcName,
					Confidence:    100,
					CreatedAt:     time.Now().UTC(),
					UpdatedAt:     time.Now().UTC(),
				})
			}
			
			_ = out.AddRelationship(&graph.Relationship{
				ID:         graph.GenerateRelationshipID(compID, srcNodeID, graph.RelTypeDiscoveredFrom),
				SourceID:   compID,
				TargetID:   srcNodeID,
				Type:       graph.RelTypeDiscoveredFrom,
				Confidence: 100,
				CreatedAt:  time.Now().UTC(),
			})
		}

		// 2. Add Evidences and links (Discovery Signal Graph)
		for _, ev := range c.Evidences {
			evidenceID := graph.GenerateNodeID(graph.NodeTypeEvidence, ev.URL)
			
			valStr := ev.Title
			if valStr == "" {
				valStr = ev.URL
			}

			evNode := &graph.Node{
				ID:            evidenceID,
				Type:          graph.NodeTypeEvidence,
				Value:         valStr,
				CanonicalName: ev.URL,
				Confidence:    ev.Confidence,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
				Properties: map[string]string{
					"url":       ev.URL,
					"page_type": ev.PageType,
					"snippet":   ev.Snippet,
					"provider":  ev.Provider,
					"authority": fmt.Sprintf("%d", ev.Authority),
				},
			}
			if ev.Author != "" {
				evNode.Properties["author"] = ev.Author
			}
			if ev.PostDate != "" {
				evNode.Properties["post_date"] = ev.PostDate
			}
			if ev.ReactionCount > 0 {
				evNode.Properties["reaction_count"] = fmt.Sprintf("%d", ev.ReactionCount)
			}
			if ev.CommentCount > 0 {
				evNode.Properties["comment_count"] = fmt.Sprintf("%d", ev.CommentCount)
			}
			if ev.CompanyLinkedInURL != "" {
				evNode.Properties["company_linkedin_url"] = ev.CompanyLinkedInURL
			}
			if len(ev.ReferencedCompanies) > 0 {
				evNode.Properties["referenced_companies"] = serializeJSON(ev.ReferencedCompanies)
			}
			out.AddNode(evNode)

			// Rel: CandidateCompany -> SUPPORTED_BY -> Evidence
			_ = out.AddRelationship(&graph.Relationship{
				ID:         graph.GenerateRelationshipID(compID, evidenceID, graph.RelTypeSupportedBy),
				SourceID:   compID,
				TargetID:   evidenceID,
				Type:       graph.RelTypeSupportedBy,
				Confidence: ev.Confidence,
				CreatedAt:  time.Now().UTC(),
			})

			// Rel: Evidence -> PUBLISHED_BY -> Publisher Company (the CandidateCompany node)
			_ = out.AddRelationship(&graph.Relationship{
				ID:         graph.GenerateRelationshipID(evidenceID, compID, graph.RelTypePublishedBy),
				SourceID:   evidenceID,
				TargetID:   compID,
				Type:       graph.RelTypePublishedBy,
				Confidence: 100,
				CreatedAt:  time.Now().UTC(),
			})

			// Rel: Evidence -> MENTIONS -> Other Companies
			for _, mc := range ev.MentionedCompanies {
				mcID := graph.GenerateNodeID(graph.NodeTypeCompany, mc)
				if _, ok := out.Nodes[mcID]; !ok {
					out.AddNode(&graph.Node{
						ID:            mcID,
						Type:          graph.NodeTypeCompany,
						Value:         mc,
						CanonicalName: mc,
						Confidence:    100,
						CreatedAt:     time.Now().UTC(),
						UpdatedAt:     time.Now().UTC(),
					})
				}
				_ = out.AddRelationship(&graph.Relationship{
					ID:         graph.GenerateRelationshipID(evidenceID, mcID, graph.RelTypeMentions),
					SourceID:   evidenceID,
					TargetID:   mcID,
					Type:       graph.RelTypeMentions,
					Confidence: 100,
					CreatedAt:  time.Now().UTC(),
				})
			}

			// Rel: Evidence -> ASSERTS -> Technologies / Competitors
			for _, ref := range ev.ReferencedCompanies {
				refID := graph.GenerateNodeID(graph.NodeTypeTechnology, ref)
				isCompetitor := false
				refLower := strings.ToLower(ref)
				competitorKeywords := []string{"auth0", "clerk", "supabase", "okta", "keycloak", "workos", "firebase", "fusionauth", "canva", "figma", "adobe"}
				for _, comp := range competitorKeywords {
					if strings.Contains(refLower, comp) {
						isCompetitor = true
						break
					}
				}

				targetType := graph.NodeTypeTechnology
				if isCompetitor {
					targetType = graph.NodeTypeCompetitor
					refID = graph.GenerateNodeID(graph.NodeTypeCompetitor, ref)
				}

				if _, ok := out.Nodes[refID]; !ok {
					out.AddNode(&graph.Node{
						ID:            refID,
						Type:          targetType,
						Value:         ref,
						CanonicalName: ref,
						Confidence:    100,
						CreatedAt:     time.Now().UTC(),
						UpdatedAt:     time.Now().UTC(),
					})
				}

				_ = out.AddRelationship(&graph.Relationship{
					ID:         graph.GenerateRelationshipID(evidenceID, refID, graph.RelTypeAssertsUseOf),
					SourceID:   evidenceID,
					TargetID:   refID,
					Type:       graph.RelTypeAssertsUseOf,
					Confidence: 100,
					CreatedAt:  time.Now().UTC(),
				})

				_ = out.AddRelationship(&graph.Relationship{
					ID:         graph.GenerateRelationshipID(evidenceID, refID, graph.RelTypeAssertsTool),
					SourceID:   evidenceID,
					TargetID:   refID,
					Type:       graph.RelTypeAssertsTool,
					Confidence: 100,
					CreatedAt:  time.Now().UTC(),
				})

				if isCompetitor {
					_ = out.AddRelationship(&graph.Relationship{
						ID:         graph.GenerateRelationshipID(evidenceID, refID, graph.RelTypeAssertsCompetitor),
						SourceID:   evidenceID,
						TargetID:   refID,
						Type:       graph.RelTypeAssertsCompetitor,
						Confidence: 100,
						CreatedAt:  time.Now().UTC(),
					})
				}

				hasMigration := false
				for _, sig := range ev.Signals {
					if strings.ToLower(sig.Type) == "migration" {
						hasMigration = true
						break
					}
				}
				if hasMigration {
					_ = out.AddRelationship(&graph.Relationship{
						ID:         graph.GenerateRelationshipID(evidenceID, refID, graph.RelTypeAssertsMigration),
						SourceID:   evidenceID,
						TargetID:   refID,
						Type:       graph.RelTypeAssertsMigration,
						Confidence: 100,
						CreatedAt:  time.Now().UTC(),
					})
				}
			}

			// Rel: Company (Root Vendor) -> HAS_EVIDENCE -> Evidence
			if vendorNode != nil {
				_ = out.AddRelationship(&graph.Relationship{
					ID:         graph.GenerateRelationshipID(vendorNode.ID, evidenceID, graph.RelTypeHasEvidence),
					SourceID:   vendorNode.ID,
					TargetID:   evidenceID,
					Type:       graph.RelTypeHasEvidence,
					Confidence: 100,
					CreatedAt:  time.Now().UTC(),
				})
			}

			// Rel: Evidence -> FOUND_BY -> Query
			if ev.QueryString != "" {
				queryID := graph.GenerateNodeID(graph.NodeTypeQuery, ev.QueryString)
				if _, ok := out.Nodes[queryID]; !ok {
					out.AddNode(&graph.Node{
						ID:            queryID,
						Type:          graph.NodeTypeQuery,
						Value:         ev.QueryString,
						CanonicalName: ev.QueryString,
						Confidence:    100,
						CreatedAt:     time.Now().UTC(),
						UpdatedAt:     time.Now().UTC(),
					})
				}
				_ = out.AddRelationship(&graph.Relationship{
					ID:         graph.GenerateRelationshipID(evidenceID, queryID, graph.RelTypeFoundBy),
					SourceID:   evidenceID,
					TargetID:   queryID,
					Type:       graph.RelTypeFoundBy,
					Confidence: 100,
					CreatedAt:  time.Now().UTC(),
				})
			}

			// 3. For each signal in this evidence, create a DiscoverySignal node
			for _, sig := range ev.Signals {
				sigHash := fmt.Sprintf("%x", sha256.Sum256([]byte(sig.Description)))[:15]
				sigNodeID := fmt.Sprintf("signal_%s_%s_%s", compID, strings.ToLower(sig.Type), sigHash)
				
				sigNode := &graph.Node{
					ID:            sigNodeID,
					Type:          graph.NodeTypeDiscoverySignal,
					Value:         sig.Description,
					CanonicalName: sig.Description,
					Confidence:    100,
					CreatedAt:     time.Now().UTC(),
					UpdatedAt:     time.Now().UTC(),
					Properties: map[string]string{
						"type":        sig.Type,
						"description": sig.Description,
						"date":        sig.Date,
					},
				}
				out.AddNode(sigNode)
				
				// Rel: CandidateCompany -HAS_SIGNAL-> DiscoverySignal
				_ = out.AddRelationship(&graph.Relationship{
					ID:         graph.GenerateRelationshipID(compID, sigNodeID, graph.RelTypeHasSignal),
					SourceID:   compID,
					TargetID:   sigNodeID,
					Type:       graph.RelTypeHasSignal,
					Confidence: 100,
					CreatedAt:  time.Now().UTC(),
				})
				
				// Rel: DiscoverySignal -SUPPORTED_BY-> Evidence
				_ = out.AddRelationship(&graph.Relationship{
					ID:         graph.GenerateRelationshipID(sigNodeID, evidenceID, graph.RelTypeSupportedBy),
					SourceID:   sigNodeID,
					TargetID:   evidenceID,
					Type:       graph.RelTypeSupportedBy,
					Confidence: 100,
					CreatedAt:  time.Now().UTC(),
				})
			}
		}

		// Semantic Relationships: MATCHES_ICP dimensions
		for _, dim := range c.Qualification.MatchedICPDimensions {
			dimID := fmt.Sprintf("icp_%x", sha256.Sum256([]byte(dim)))[:15]
			dimNode := &graph.Node{
				ID: dimID, Type: graph.NodeTypeMarketSegment,
				Value: dim, CanonicalName: dim,
				Confidence: 80, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
			}
			out.AddNode(dimNode)
			_ = out.AddRelationship(&graph.Relationship{
				ID: graph.GenerateRelationshipID(compID, dimID, graph.RelTypeMatchesICP),
				SourceID: compID, TargetID: dimID,
				Type: graph.RelTypeMatchesICP, Confidence: 80,
				CreatedAt: time.Now().UTC(),
			})
		}

		// Semantic Relationships: USES_TECHNOLOGY for matched technologies
		for _, tech := range c.Qualification.MatchedTechnologies {
			techNodeID := fmt.Sprintf("tech_%x", sha256.Sum256([]byte(tech.Value)))[:15]
			techNode := &graph.Node{
				ID: techNodeID, Type: graph.NodeTypeTechnology,
				Value: tech.Value, CanonicalName: tech.Value,
				Confidence: 70, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
			}
			out.AddNode(techNode)
			_ = out.AddRelationship(&graph.Relationship{
				ID: graph.GenerateRelationshipID(compID, techNodeID, graph.RelTypeUsesTechnology),
				SourceID: compID, TargetID: techNodeID,
				Type: graph.RelTypeUsesTechnology, Confidence: 70,
				CreatedAt: time.Now().UTC(),
			})
		}

		// Semantic Relationships: SHOWS_BUYING_SIGNAL for matched buying triggers
		for _, trig := range c.Qualification.MatchedBuyingTriggers {
			trigID := fmt.Sprintf("btrig_%x", sha256.Sum256([]byte(trig.Value)))[:15]
			trigNode := &graph.Node{
				ID: trigID, Type: graph.NodeTypeBuyingTrigger,
				Value: trig.Value, CanonicalName: trig.Value,
				Confidence: 80, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
				Properties: map[string]string{"evidence": trig.Evidence, "matched_from": trig.MatchedFrom},
			}
			out.AddNode(trigNode)
			_ = out.AddRelationship(&graph.Relationship{
				ID: graph.GenerateRelationshipID(compID, trigID, graph.RelTypeShowsBuyingSignal),
				SourceID: compID, TargetID: trigID,
				Type: graph.RelTypeShowsBuyingSignal, Confidence: 80,
				CreatedAt: time.Now().UTC(),
			})
		}

		// Semantic Relationships: REQUIRES_RESEARCH flag
		if c.Qualification.Status == "RESEARCH_PENDING" {
			rresID := fmt.Sprintf("rres_%x", sha256.Sum256([]byte(compID)))[:15]
			rresNode := &graph.Node{
				ID: rresID, Type: graph.NodeTypeMarketInsight,
				Value: "Requires Deep Research", CanonicalName: "Requires Deep Research",
				Confidence: 100, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
			}
			out.AddNode(rresNode)
			_ = out.AddRelationship(&graph.Relationship{
				ID: graph.GenerateRelationshipID(compID, rresID, graph.RelTypeRequiresResearch),
				SourceID: compID, TargetID: rresID,
				Type: graph.RelTypeRequiresResearch, Confidence: 100,
				CreatedAt: time.Now().UTC(),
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

// buildVendorSummaryFromPlan constructs a compact vendor context string for the Stage 5 reasoner.
func buildVendorSummaryFromPlan(plan *planner.Plan, marketGraph *graph.KnowledgeGraph, businessGraph *graph.KnowledgeGraph) string {
	var sb strings.Builder

	sb.WriteString("Vendor Product: ")
	if businessGraph != nil {
		for _, n := range businessGraph.GetNodesByType(graph.NodeTypeCompany) {
			sb.WriteString(n.Value)
			if desc := n.Properties["description"]; desc != "" {
				sb.WriteString(" — " + desc)
			}
			break
		}
	}
	sb.WriteString("\n")

	if len(plan.Hypotheses) > 0 {
		sb.WriteString("Discovery Hypotheses:\n")
		for _, h := range plan.Hypotheses {
			sb.WriteString("  - " + h + "\n")
		}
	}

	if len(plan.RequiredSignals) > 0 {
		sb.WriteString("Required Evidence to Qualify:\n")
		for _, e := range plan.RequiredSignals {
			sb.WriteString("  - " + e + "\n")
		}
	}

	if len(plan.TargetIndustries) > 0 {
		sb.WriteString("Target Industries: " + strings.Join(plan.TargetIndustries, ", ") + "\n")
	}
	if len(plan.RequiredSignals) > 0 {
		sb.WriteString("Buying Signals to Look For: " + strings.Join(plan.RequiredSignals, ", ") + "\n")
	}
	if len(plan.NegativeSignals) > 0 {
		sb.WriteString("Negative Targets (exclude): " + strings.Join(plan.NegativeSignals, ", ") + "\n")
	}

	return sb.String()
}

func matchQueryToHypothesisAndObjective(q string, hypotheses []string, objectives []string) (string, string) {
	matchedHyp := ""
	matchedObj := ""

	ql := strings.ToLower(q)
	for _, h := range hypotheses {
		hl := strings.ToLower(h)
		words := strings.Fields(ql)
		matchCount := 0
		for _, w := range words {
			if len(w) > 3 && strings.Contains(hl, w) {
				matchCount++
			}
		}
		if matchCount > 0 {
			matchedHyp = h
			break
		}
	}
	for _, o := range objectives {
		ol := strings.ToLower(o)
		words := strings.Fields(ql)
		matchCount := 0
		for _, w := range words {
			if len(w) > 3 && strings.Contains(ol, w) {
				matchCount++
			}
		}
		if matchCount > 0 {
			matchedObj = o
			break
		}
	}

	// Fallback to first if not matched
	if matchedHyp == "" && len(hypotheses) > 0 {
		matchedHyp = hypotheses[0]
	}
	if matchedObj == "" && len(objectives) > 0 {
		matchedObj = objectives[0]
	}

	return matchedHyp, matchedObj
}

func calculateDiscoveryConfidence(c deduplicator.DeduplicatedCompany, qRes qualifier.QualificationResult) int {
	score := 0
	
	if c.Name != "" && !strings.Contains(strings.ToLower(c.Name), "unknown") {
		score += 30
	} else {
		score -= 50
	}

	if len(c.ResolvedDomains) > 0 && c.ResolvedDomains[0].Domain != "" {
		score += 25
	}

	hasLinkedIn := false
	for _, ev := range c.Evidences {
		if strings.Contains(strings.ToLower(ev.URL), "linkedin.com/company") {
			hasLinkedIn = true
			break
		}
	}
	if hasLinkedIn {
		score += 20
	}

	if len(c.Evidences) >= 2 {
		score += 10
	}

	if len(c.DiscoverySources) >= 2 {
		score += 10
	}

	hasHighAuthority := false
	for _, ev := range c.Evidences {
		if ev.Authority >= 90 {
			hasHighAuthority = true
			break
		}
	}
	if hasHighAuthority {
		score += 5
	}

	hasBlog := false
	hasForum := false
	for _, ev := range c.Evidences {
		if ev.PageType == "Blog" || ev.PageType == "News" {
			hasBlog = true
		}
		if ev.PageType == "Forum" || strings.Contains(strings.ToLower(ev.URL), "reddit.com") {
			hasForum = true
		}
	}
	if hasBlog {
		score -= 30
	}
	if hasForum {
		score -= 30
	}

	for _, ev := range c.Evidences {
		if strings.Contains(ev.URL, "linkedin.com/in/") || strings.Contains(ev.URL, "linkedin.com/pub/") {
			return 0
		}
	}

	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}
	return score
}
