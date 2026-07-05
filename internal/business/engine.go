package business

import (
	"context"
	"fmt"
	"sync"
	"time"

	bctx "github.com/rakshityadav1868/ai-lead-generation/internal/business/context"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/market"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/reasoning"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/builder"
	crawlertypes "github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// Engine is the core interface for the Business Understanding Engine.
// It transforms raw crawler outputs into a structured Business Knowledge Graph.
type Engine interface {
	Analyze(ctx context.Context, session *crawlertypes.CrawlSession) (*Result, error)
}

// Result holds the generated KnowledgeGraph along with cost and pipeline metrics.
type Result struct {
	Graph   *graph.KnowledgeGraph
	Metrics *bctx.PipelineMetrics
	Costs   *bctx.CostTracker
}

type engineImpl struct {
	cfg            Config
	promptManager  *prompts.Manager
	extractors     []extractor.Extractor
	reasoner       *reasoning.Pipeline
	builder        *builder.Builder
	validator      *builder.Validator
	marketInferrer *market.Inferrer
}

// NewEngine creates a production ready Business Understanding Engine implementation.
func NewEngine(cfg Config) Engine {
	pm := prompts.NewManager()
	providerWithRetry := llm.WithRetry(cfg.LLMProvider, cfg.RetryConfig)

	// Register all 11 independent extractors.
	extractors := []extractor.Extractor{
		extractor.NewIdentityExtractor(providerWithRetry, pm),
		extractor.NewProductExtractor(providerWithRetry, pm),
		extractor.NewFeatureExtractor(providerWithRetry, pm),
		extractor.NewPricingExtractor(providerWithRetry, pm),
		extractor.NewBusinessModelExtractor(providerWithRetry, pm),
		extractor.NewCustomerExtractor(providerWithRetry, pm),
		extractor.NewPersonaExtractor(providerWithRetry, pm),
		extractor.NewUseCaseExtractor(providerWithRetry, pm),
		extractor.NewIntegrationExtractor(providerWithRetry, pm),
		extractor.NewCompetitorExtractor(providerWithRetry, pm),
		extractor.NewTechnologyExtractor(providerWithRetry, pm),
	}

	return &engineImpl{
		cfg:            cfg,
		promptManager:  pm,
		extractors:     extractors,
		reasoner:       reasoning.NewPipeline(providerWithRetry, pm),
		builder:        builder.NewBuilder(),
		validator:      builder.NewValidator(),
		marketInferrer: market.NewInferrer(cfg.LLMProvider, cfg.RetryConfig),
	}
}

func (e *engineImpl) Analyze(ctx context.Context, session *crawlertypes.CrawlSession) (*Result, error) {
	if session == nil {
		return nil, fmt.Errorf("engine: crawl session is nil")
	}

	// 1. Create BusinessContext.
	bContext := bctx.NewBusinessContext(session.StartURL, nil)
	bContext.Logger.Info("business_understanding_started", "root_url", session.StartURL)

	// Set crawler and engine version metadata.
	bContext.GraphMetadata.CrawlerVersion = session.Profile
	bContext.GraphMetadata.EngineVersion = "1.0.0"
	bContext.GraphMetadata.WebsiteURL = session.StartURL

	// 2. Load & rank pages.
	rankedPages, err := e.loadPages(session, bContext)
	if err != nil {
		return nil, err
	}

	// 3. Run extractors.
	extractorResults, err := e.runExtractors(ctx, rankedPages, bContext)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	// 4. Run Reasoning.
	reasoningRes, err := e.runReasoning(ctx, extractorResults, rankedPages, bContext)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	// 5. Build Graph.
	g, err := e.buildGraph(reasoningRes, bContext)
	if err != nil {
		return nil, err
	}

	// 6. Validate Graph.
	valErrs, err := e.validateGraph(g, bContext)
	if err != nil {
		return nil, err
	}

	// 7. Market Inference — infer target market from the complete graph.
	// Non-fatal: on failure the base graph is returned without market nodes.
	e.runMarketInference(ctx, g, bContext)

	bContext.Logger.Info("business_understanding_complete",
		"nodes", len(g.Nodes),
		"relationships", len(g.Relationships),
		"validation_errors", len(valErrs),
		"market_nodes", bContext.Metrics.MarketInferenceNodes,
	)

	return &Result{
		Graph:   g,
		Metrics: bContext.Metrics,
		Costs:   bContext.CostTracker,
	}, nil
}

// runMarketInference runs Step 7: market position inference.
// It is non-fatal — failure is logged but does not fail the analysis.
func (e *engineImpl) runMarketInference(
	ctx context.Context,
	g *graph.KnowledgeGraph,
	bContext *bctx.BusinessContext,
) {
	if len(g.Nodes) == 0 {
		// Empty graph — nothing to infer from.
		bContext.Logger.Warn("market_inference_skipped", "reason", "empty graph")
		return
	}

	bContext.Logger.Info("running_market_inference")
	start := time.Now()

	result, err := e.marketInferrer.Infer(ctx, g)
	if err != nil {
		bContext.Logger.Error("market_inference_failed", "error", err)
		// Still apply the deterministic fallback result.
	}

	if result != nil {
		nodesBefore := len(g.Nodes)
		market.ApplyToGraph(g, result, e.cfg.MinConfidence)
		nodesAdded := len(g.Nodes) - nodesBefore
		d := time.Since(start)
		bContext.Metrics.RecordMarketInference(d, nodesAdded)
		bContext.Logger.Info("market_inference_complete",
			"nodes_added", nodesAdded,
			"duration", d.Round(time.Millisecond),
		)
	}
}

func (e *engineImpl) loadPages(session *crawlertypes.CrawlSession, bContext *bctx.BusinessContext) ([]loader.RankedPage, error) {
	rankedPages := loader.Load(session)
	bContext.Metrics.PagesLoaded = len(session.Results)
	bContext.Metrics.PagesFiltered = len(session.Results) - len(rankedPages)
	bContext.Logger.Info("pages_loaded_and_ranked", "total", len(rankedPages))

	if len(rankedPages) == 0 {
		return nil, fmt.Errorf("engine: no crawled pages with text content found")
	}

	// For logging purposes we can also log batch creation here
	batches := loader.CreateBatches(rankedPages)
	bContext.Logger.Info("created_page_batches", "count", len(batches))

	return rankedPages, nil
}

func (e *engineImpl) runExtractors(ctx context.Context, rankedPages []loader.RankedPage, bContext *bctx.BusinessContext) (map[string]*extractor.ExtractionResult, error) {
	// Token Budgeting (select pages that fit token limit per batch).
	budgetManager := loader.NewContextBuilder(e.cfg.MaxTokenBudget)

	// Collect extraction results per extractor.
	extractorResults := make(map[string]*extractor.ExtractionResult)
	var resultsMu sync.Mutex

	// Bounded concurrency pool for extractor executions.
	sem := make(chan struct{}, e.cfg.Concurrency)

	var wg sync.WaitGroup
	for _, ext := range e.extractors {
		wg.Add(1)
		go func(ext extractor.Extractor) {
			defer wg.Done()

			// Bounded concurrency.
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				bContext.Metrics.RecordExtractorFailure(ext.Name(), "cancelled")
				return
			}

			// Get the target ranked pages for this extractor.
			// The extractor internally filters pages based on target PageTypes.
			// We apply token budgeting to fit inside LLM limits.
			selectedPages := budgetManager.SelectPages(rankedPages)

			bContext.Logger.Info("running_extractor", "name", ext.Name(), "pages", len(selectedPages))

			extractorStart := time.Now()
			res, err := ext.Extract(ctx, selectedPages)
			extractorDuration := time.Since(extractorStart)
			bContext.Metrics.RecordExtractorDuration(ext.Name(), extractorDuration)

			if err != nil {
				// Graceful degradation (Recovery Mode): Record error in metrics, proceed with empty/unknown node values.
				bContext.Logger.Error("extractor_failed", "name", ext.Name(), "error", err, "duration", extractorDuration.Round(time.Millisecond))
				bContext.Metrics.RecordExtractorFailure(ext.Name(), err.Error())
				return
			}

			bContext.Logger.Info("extractor_completed", "name", ext.Name(), "entities", len(res.Entities), "relationships", len(res.Relationships), "duration", extractorDuration.Round(time.Millisecond))

			// Parse response, clean it and validate structured outputs.
			cleanedRes, valErrs := extractor.ValidateResult(res)
			if len(valErrs) > 0 {
				bContext.Logger.Warn("extractor_validation_issues", "name", ext.Name(), "count", len(valErrs))
			}

			// Record LLM costs and usage metrics.
			bContext.CostTracker.Record(res.TokenUsage)

			// Record extracted counts.
			bContext.Metrics.IncrementEntities(len(cleanedRes.Entities))
			bContext.Metrics.IncrementRelationships(len(cleanedRes.Relationships))

			resultsMu.Lock()
			extractorResults[ext.Name()] = cleanedRes
			resultsMu.Unlock()
		}(ext)
	}

	wg.Wait()
	return extractorResults, nil
}

func (e *engineImpl) runReasoning(ctx context.Context, extractorResults map[string]*extractor.ExtractionResult, rankedPages []loader.RankedPage, bContext *bctx.BusinessContext) (*reasoning.ReasoningResult, error) {
	bContext.Logger.Info("running_reasoning_pipeline")
	reasonStart := time.Now()
	reasoningRes, err := e.reasoner.Run(ctx, extractorResults, rankedPages)
	bContext.Metrics.ReasoningDuration = time.Since(reasonStart)
	if err != nil {
		return nil, fmt.Errorf("engine: reasoning pipeline failed: %w", err)
	}
	return reasoningRes, nil
}

func (e *engineImpl) buildGraph(reasoningRes *reasoning.ReasoningResult, bContext *bctx.BusinessContext) (*graph.KnowledgeGraph, error) {
	bContext.Logger.Info("building_knowledge_graph")
	buildStart := time.Now()
	g, err := e.builder.Build(reasoningRes, bContext.GraphMetadata)
	bContext.Metrics.GraphBuildDuration = time.Since(buildStart)
	if err != nil {
		return nil, fmt.Errorf("engine: graph builder failed: %w", err)
	}
	return g, nil
}

func (e *engineImpl) validateGraph(g *graph.KnowledgeGraph, bContext *bctx.BusinessContext) ([]graph.ValidationError, error) {
	valErrs := e.validator.Validate(g)
	bContext.Metrics.ValidationErrors = len(valErrs)

	// Log warnings/errors from validation.
	for _, valErr := range valErrs {
		if valErr.Severity == "error" {
			bContext.Logger.Error("graph_validation_error", "msg", valErr.Message, "node", valErr.NodeID)
		} else {
			bContext.Logger.Warn("graph_validation_warning", "msg", valErr.Message, "node", valErr.NodeID)
		}
	}
	return valErrs, nil
}
