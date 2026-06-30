// Package market provides the Market Understanding Engine.
// It reads a completed Business Knowledge Graph, performs deep internet
// research via DuckDuckGo, and produces an enriched Market Knowledge Graph.
package market

import (
	"context"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/builder"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/collector"
	mctx "github.com/rakshityadav1868/ai-lead-generation/internal/market/context"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/processor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/research"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/validator"
)

// SearchClient abstracts the search provider for unit testing.
type SearchClient interface {
	Search(query string) ([]search.Result, error)
}

// Result holds the output of the Market Understanding Engine.
type Result struct {
	// Graph is the Business Knowledge Graph enriched with market intelligence.
	Graph *graph.KnowledgeGraph
	// Metrics tracks pipeline-level observability.
	Metrics *mctx.PipelineMetrics
	// Costs tracks LLM token usage.
	Costs *mctx.CostTracker
	// ValidationIssues lists any graph structural problems found.
	ValidationIssues []validator.ValidationIssue
}

// Engine is the top-level Market Understanding Engine.
type Engine struct {
	cfg      Config
	provider llm.Provider
	planner  *planner.Planner
	search   SearchClient
	builder  *builder.Builder
}

// NewEngine creates a production-ready Market Understanding Engine.
func NewEngine(cfg Config) *Engine {
	providerWithRetry := llm.WithRetry(cfg.LLMProvider, cfg.RetryConfig)
	return &Engine{
		cfg:      cfg,
		provider: providerWithRetry,
		planner:  planner.New(providerWithRetry),
		search:   search.New(cfg.ResultsPerQuery),
		builder:  builder.New(cfg.MinConfidence),
	}
}

// SetSearchClient allows overriding the default DuckDuckGo search client in unit tests.
func (e *Engine) SetSearchClient(client SearchClient) {
	e.search = client
}

// Run executes the redesigned Market Understanding pipeline and returns an enriched graph.
func (e *Engine) Run(ctx context.Context, inputGraph *graph.KnowledgeGraph) (*Result, error) {
	if inputGraph == nil {
		return nil, fmt.Errorf("market engine: input graph is nil")
	}

	// Clean historical competitor types and deduplicate the loaded graph
	inputGraph.ConvertCompetitorsToCompanies()
	inputGraph.Deduplicate()

	mc := mctx.NewMarketContext(nil)
	mc.Logger.Info("market_understanding_started",
		"nodes", len(inputGraph.Nodes),
		"root_url", inputGraph.Metadata.RootURL,
	)

	pipelineStart := time.Now()

	// ── Stage 1: Source Discovery ──────────────────────────────────────────
	mc.Logger.Info("stage_planning_started")
	planStart := time.Now()
	plan, err := e.planner.Plan(ctx, inputGraph, e.cfg.MaxQueries)
	mc.Metrics.PlannerDuration = time.Since(planStart)
	if err != nil {
		return nil, fmt.Errorf("market engine: planner failed: %w", err)
	}

	allQueries := plan.AllQueries()
	mc.Logger.Info("pages_discovered", "count", len(allQueries))
	mc.Logger.Info("stage_planning_complete",
		"tasks", len(plan.ResearchTasks),
		"total_queries", len(allQueries),
		"duration", mc.Metrics.PlannerDuration.Round(time.Millisecond),
	)
	for _, task := range plan.ResearchTasks {
		mc.Logger.Info("research_task",
			"name", task.Name,
			"goal", task.Goal,
			"queries", len(task.Queries),
		)
	}
	mc.Metrics.IncrementQueries(len(allQueries))

	// ── Stage 2: Page Fetching (incorporating Content Extraction) ─────────────
	mc.Logger.Info("stage_collection_started", "queries", len(allQueries))
	collectStart := time.Now()
	coll, err := collector.New(e.cfg.TargetDomain, e.cfg.MaxPages)
	if err != nil {
		return nil, fmt.Errorf("market engine: collector init failed: %w", err)
	}

	// We cast/adapt search client to fulfill collector's requirement
	// Wait, collector currently accepts *search.Client concrete type.
	// Let's modify collector.Collect signature to accept search.Searcher or SearchClient!
	// Actually, wait, let's keep search.Client and we can implement Searcher in search package,
	// or change collector.go to accept the interface.
	// Let's see collector.Collect signature in internal/market/collector/collector.go:
	// func (c *Collector) Collect(searchClient *search.Client, ...)
	// Let's change collector's parameter to the interface or change collector.go to accept interface!
	// Yes, let's change collector to accept the interface! That's even cleaner.
	pages, fetched, skipped := coll.Collect(ctx, e.search, allQueries, e.cfg.ResultsPerQuery)
	mc.Metrics.CollectorDuration = time.Since(collectStart)
	mc.Metrics.IncrementPagesFetched(fetched)
	mc.Metrics.IncrementPagesSkipped(skipped)
	mc.Logger.Info("pages_fetched", "count", fetched)
	mc.Logger.Info("pages_skipped", "count", skipped)
	mc.Logger.Info("stage_collection_complete",
		"pages_fetched", fetched,
		"pages_skipped", skipped,
		"duration", mc.Metrics.CollectorDuration.Round(time.Millisecond),
	)

	// ── Stage 3: Content Filtering & Selection (processor) ───────────────────
	signals := extractGraphSignals(inputGraph)
	rankedEvidence := processor.Process(pages, signals, allQueries, e.cfg.MaxPages)
	mc.Metrics.IncrementEvidenceSnippets(len(rankedEvidence))
	mc.Logger.Info("stage_processing_complete",
		"raw_pages", len(pages),
		"ranked_evidence", len(rankedEvidence),
	)

	// Redesign Requirement 10: If no external evidence exists, return empty Market Graph
	if len(rankedEvidence) == 0 {
		mc.Logger.Warn("no_external_evidence_collected_skipping_inference")
		mc.Metrics.TotalDuration = time.Since(pipelineStart)
		return &Result{
			Graph:            inputGraph,
			Metrics:          mc.Metrics,
			Costs:            mc.CostTracker,
			ValidationIssues: nil,
		}, nil
	}

	// ── Stage 4: Evidence Extraction ─────────────────────────────────────────
	mc.Logger.Info("stage_evidence_extraction_started")
	rawFacts, err := research.ExtractEvidence(ctx, e.provider, rankedEvidence)
	if err != nil {
		return nil, fmt.Errorf("market engine: evidence extraction failed: %w", err)
	}
	mc.Metrics.IncrementEvidenceExtracted(len(rawFacts))
	mc.Logger.Info("evidence_extracted", "count", len(rawFacts))

	// ── Stage 5: Evidence Validation ─────────────────────────────────────────
	validatedFacts, validatedCount, rejectedCount := research.ValidateEvidence(rawFacts, rankedEvidence)
	mc.Metrics.IncrementEvidenceRejected(rejectedCount)
	mc.Logger.Info("evidence_rejected", "count", rejectedCount)
	mc.Logger.Info("stage_evidence_validation_complete",
		"validated", validatedCount,
		"rejected", rejectedCount,
	)

	// If validation leaves 0 facts, do not infer anything
	if len(validatedFacts) == 0 {
		mc.Logger.Warn("no_validated_evidence_remaining_skipping_inference")
		mc.Metrics.TotalDuration = time.Since(pipelineStart)
		return &Result{
			Graph:            inputGraph,
			Metrics:          mc.Metrics,
			Costs:            mc.CostTracker,
			ValidationIssues: nil,
		}, nil
	}

	// ── Stage 6: Market Inference ────────────────────────────────────────────
	mc.Logger.Info("stage_research_started")
	researchStart := time.Now()
	researcher := research.New(e.provider)
	inferences, err := researcher.Run(ctx, buildGraphSummaryForEngine(inputGraph), validatedFacts)
	mc.Metrics.ReasonerDuration = time.Since(researchStart)
	if err != nil {
		return nil, fmt.Errorf("market engine: research inference failed: %w", err)
	}

	inferencesCount := countInferences(inferences)
	mc.Metrics.IncrementInferencesCreated(inferencesCount)
	mc.Logger.Info("inferences_created", "count", inferencesCount)

	logConfidenceDistribution(mc.Logger, inferences)

	mc.Logger.Info("stage_research_complete",
		"primary_industries", len(inferences.PrimaryIndustries),
		"buying_triggers", len(inferences.BuyingTriggers),
		"pain_triggers", len(inferences.PainTriggers),
		"negative_targets", len(inferences.NegativeTargets),
		"search_strategies", len(inferences.SearchStrategies),
		"competitors", len(inferences.Competitors),
		"duration", mc.Metrics.ReasonerDuration.Round(time.Millisecond),
	)

	// ── Stage 7: Market Graph Building ───────────────────────────────────────
	mc.Logger.Info("stage_build_started")
	buildStart := time.Now()
	nodesAdded, relsAdded := e.builder.Apply(inputGraph, inferences, validatedFacts)
	
	// Convert any new competitors, enrich with deep paths, and deduplicate
	inputGraph.ConvertCompetitorsToCompanies()
	inputGraph.EnrichGraph()
	inputGraph.Deduplicate()
	
	mc.Metrics.BuilderDuration = time.Since(buildStart)
	// Recalculate added counts based on nodes/relationships now present
	mc.Metrics.IncrementNodes(nodesAdded)
	mc.Metrics.IncrementRelationships(relsAdded)

	mc.Metrics.BuyingTriggers = len(inputGraph.GetNodesByType(graph.NodeTypeBuyingTrigger))
	mc.Metrics.PainTriggers = len(inputGraph.GetNodesByType(graph.NodeTypePainTrigger))
	mc.Metrics.NegativeTargets = len(inputGraph.GetNodesByType(graph.NodeTypeNegativeTarget))
	mc.Metrics.SearchStrategies = len(inputGraph.GetNodesByType(graph.NodeTypeSearchStrategy))

	mc.Logger.Info("stage_build_complete",
		"nodes_added", nodesAdded,
		"rels_added", relsAdded,
		"duration", mc.Metrics.BuilderDuration.Round(time.Millisecond),
	)

	// ── Validation ──────────────────────────────────────────────────────────
	issues := validator.Validate(inputGraph)
	mc.Metrics.ValidationErrors = len(issues)
	for _, issue := range issues {
		if issue.Severity == "error" {
			mc.Logger.Error("market_graph_validation_error", "msg", issue.Message)
		} else {
			mc.Logger.Warn("market_graph_validation_warning", "msg", issue.Message)
		}
	}

	mc.Metrics.TotalDuration = time.Since(pipelineStart)
	mc.Logger.Info("market_understanding_complete",
		"total_nodes", len(inputGraph.Nodes),
		"total_relationships", len(inputGraph.Relationships),
		"validation_issues", len(issues),
		"total_duration", mc.Metrics.TotalDuration.Round(time.Millisecond),
	)

	return &Result{
		Graph:            inputGraph,
		Metrics:          mc.Metrics,
		Costs:            mc.CostTracker,
		ValidationIssues: issues,
	}, nil
}

// extractGraphSignals pulls all node values from the graph to use as scoring
// keywords in the evidence processor.
func extractGraphSignals(g *graph.KnowledgeGraph) []string {
	signals := make([]string, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		if n.Value != "" {
			signals = append(signals, n.Value)
		}
	}
	return signals
}

// buildGraphSummaryForEngine builds the text summary passed to research modules.
func buildGraphSummaryForEngine(g *graph.KnowledgeGraph) string {
	typeLabels := map[graph.NodeType]string{
		graph.NodeTypeCompany:           "Company",
		graph.NodeTypeProduct:           "Product",
		graph.NodeTypeFeature:           "Feature",
		graph.NodeTypeProblem:           "Problem Solved",
		graph.NodeTypeCustomer:          "Customer",
		graph.NodeTypeBuyerPersona:      "Buyer Persona",
		graph.NodeTypeUseCase:           "Use Case",
		graph.NodeTypeIntegration:       "Integration",
		graph.NodeTypeCompetitor:        "Competitor",
		graph.NodeTypeTechnology:        "Technology",
		graph.NodeTypeIndustry:          "Industry",
		graph.NodeTypePricing:           "Pricing",
		graph.NodeTypeBusinessModel:     "Business Model",
		graph.NodeTypeRegion:            "Region",
		graph.NodeTypeDepartment:        "Department",
		graph.NodeTypeMarketSegment:     "Market Segment",
		graph.NodeTypeTechnicalMaturity: "Technical Maturity",
		graph.NodeTypeBuyingMotion:      "Buying Motion",
		graph.NodeTypeProductCategory:   "Product Category",
		graph.NodeTypeMarketPosition:    "Market Position",
	}

	groups := make(map[graph.NodeType][]string)
	for _, n := range g.Nodes {
		groups[n.Type] = append(groups[n.Type], n.Value)
	}

	var sb strings.Builder
	for nt, label := range typeLabels {
		vals := groups[nt]
		if len(vals) == 0 {
			continue
		}
		sb.WriteString(label + ": " + strings.Join(vals, ", ") + "\n")
	}

	if g.Metadata.RootURL != "" {
		if u, err := url.Parse(g.Metadata.RootURL); err == nil {
			sb.WriteString("Domain: " + u.Host + "\n")
		}
	}

	return sb.String()
}

func countInferences(inferences *research.MarketInferences) int {
	count := 0
	count += len(inferences.PrimaryIndustries)
	count += len(inferences.SecondaryIndustries)
	count += len(inferences.ICP.EmployeeSizeRanges)
	count += len(inferences.ICP.RevenueRanges)
	count += len(inferences.ICP.TechnicalMaturity)
	count += len(inferences.ICP.Regions)
	count += len(inferences.ICP.Departments)
	count += len(inferences.TechSignals)
	count += len(inferences.BuyingTriggers)
	count += len(inferences.PainTriggers)
	count += len(inferences.NegativeTargets)
	count += len(inferences.SearchStrategies)
	count += len(inferences.Competitors)
	return count
}

func logConfidenceDistribution(logger *slog.Logger, inferences *research.MarketInferences) {
	dist := map[string]int{
		"40-59":  0,
		"60-79":  0,
		"80-100": 0,
	}

	classify := func(conf int) {
		switch {
		case conf >= 80:
			dist["80-100"]++
		case conf >= 60:
			dist["60-79"]++
		case conf >= 40:
			dist["40-59"]++
		}
	}

	for _, item := range inferences.PrimaryIndustries {
		classify(item.Confidence)
	}
	for _, item := range inferences.SecondaryIndustries {
		classify(item.Confidence)
	}
	for _, item := range inferences.ICP.EmployeeSizeRanges {
		classify(item.Confidence)
	}
	for _, item := range inferences.ICP.RevenueRanges {
		classify(item.Confidence)
	}
	for _, item := range inferences.ICP.TechnicalMaturity {
		classify(item.Confidence)
	}
	for _, item := range inferences.ICP.Regions {
		classify(item.Confidence)
	}
	for _, item := range inferences.ICP.Departments {
		classify(item.Confidence)
	}
	for _, item := range inferences.BuyingTriggers {
		classify(item.Confidence)
	}
	for _, item := range inferences.PainTriggers {
		classify(item.Confidence)
	}
	for _, item := range inferences.NegativeTargets {
		classify(item.Confidence)
	}
	for _, item := range inferences.SearchStrategies {
		classify(item.Confidence)
	}
	for _, item := range inferences.Competitors {
		classify(item.Confidence)
	}

	for _, ts := range inferences.TechSignals {
		classify(ts.Confidence)
	}

	logger.Info("confidence_distribution",
		"range_40_59", dist["40-59"],
		"range_60_79", dist["60-79"],
		"range_80_100", dist["80-100"],
	)
}
