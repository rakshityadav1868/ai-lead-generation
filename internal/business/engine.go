package business

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	bctx "github.com/rakshityadav1868/ai-lead-generation/internal/business/context"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/reasoning"
	crawlertypes "github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// Engine understands a business from its crawled website and produces a single
// structured BusinessProfile. It has one responsibility - describe the business
// factually. It does not analyze the company's market.
type Engine interface {
	Analyze(ctx context.Context, session *crawlertypes.CrawlSession) (*BusinessProfile, error)
}

type engineImpl struct {
	cfg           Config
	promptManager *prompts.Manager
	extractors    []extractor.Extractor
	reasoner      *reasoning.Pipeline
}

// NewEngine creates a production ready Business Understanding Engine implementation.
func NewEngine(cfg Config) Engine {
	pm := prompts.NewManager()
	providerWithRetry := llm.WithRetry(cfg.LLMProvider, cfg.RetryConfig)

	// Register the factual business-fact extractors. Each maps to a field of the
	// BusinessProfile - no market inference, competitive, or technology analysis.
	extractors := []extractor.Extractor{
		extractor.NewBusinessCoreExtractor(providerWithRetry, pm),
		extractor.NewProductExtractor(providerWithRetry, pm),
		extractor.NewFeatureExtractor(providerWithRetry, pm),
		extractor.NewUseCaseExtractor(providerWithRetry, pm),
		extractor.NewCustomerUnderstandingExtractor(providerWithRetry, pm),
		extractor.NewPricingExtractor(providerWithRetry, pm),
	}

	return &engineImpl{
		cfg:           cfg,
		promptManager: pm,
		extractors:    extractors,
		reasoner:      reasoning.NewPipeline(providerWithRetry, pm),
	}
}

func (e *engineImpl) Analyze(ctx context.Context, session *crawlertypes.CrawlSession) (*BusinessProfile, error) {
	if session == nil {
		return nil, fmt.Errorf("engine: crawl session is nil")
	}

	// 1. Create BusinessContext.
	bContext := bctx.NewBusinessContext(session.StartURL, nil)
	bContext.Logger.Info("business_understanding_started", "root_url", session.StartURL)

	// Set crawler and engine version metadata.
	bContext.GraphMetadata.CrawlerVersion = session.Profile
	bContext.GraphMetadata.EngineVersion = "2.0.0"
	bContext.GraphMetadata.WebsiteURL = session.StartURL

	// 2. Load & rank pages.
	loaderStart := time.Now()
	rankedPages, err := e.loadPages(session, bContext)
	bContext.Metrics.LoaderDuration = time.Since(loaderStart)
	if err != nil {
		return nil, err
	}

	// 3. Run extractors.
	extractorStart := time.Now()
	extractorResults, err := e.runExtractors(ctx, rankedPages, bContext)
	extractorDuration := time.Since(extractorStart)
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

	// 5. Project the resolved entities directly into the public BusinessProfile.
	projectionStart := time.Now()
	profile := buildProfile(reasoningRes.Entities, e.cfg.MinConfidence, session.StartURL)
	bContext.Metrics.ProjectionDuration = time.Since(projectionStart)

	// Count raw customer-typed entities for ops when UI shows customers=0.
	rawCustomers := 0
	for _, ent := range reasoningRes.Entities {
		if ent.Type == "customer" || string(ent.Type) == string(graph.NodeTypeCustomer) {
			rawCustomers++
		}
	}
	bContext.Logger.Info("business_understanding_complete",
		"entities", len(reasoningRes.Entities),
		"products", len(profile.Products),
		"customers", len(profile.TargetCustomers),
		"raw_customer_entities", rawCustomers,
		"personas", len(profile.BuyerPersonas),
	)

	// Print performance profiling summary sorted from slowest stage to fastest.
	printPerformanceSummary(session.Stats.Duration, extractorDuration, bContext.Metrics)

	return profile, nil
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

			// Skip empty extractors (e.g. Pricing when no pricing pages exist).
			if ext.SkipIfNoTargets() && !hasTargetPage(rankedPages, ext.TargetPageTypes()) {
				bContext.Logger.Info("skipping_extractor_no_targets", "name", ext.Name())
				resultsMu.Lock()
				extractorResults[ext.Name()] = &extractor.ExtractionResult{ExtractorName: ext.Name()}
				resultsMu.Unlock()
				return
			}

			// Bounded concurrency.
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-ctx.Done():
				bContext.Metrics.RecordExtractorFailure(ext.Name(), "cancelled")
				return
			}

			// Get the target ranked pages for this extractor.
			// Filter pages to the ones this extractor actually targets before budgeting.
			filteredPages := loader.FilterPages(rankedPages, ext.TargetPageTypes())
			// We apply token budgeting to fit inside LLM limits.
			selectedPages := budgetManager.SelectPages(filteredPages)

			bContext.Logger.Info("running_extractor", "name", ext.Name(), "pages", len(selectedPages))

			// Create context with timeout for this extractor (default 90s).
			// One retry on timeout so customer_understanding / use_case don't leave customers=0.
			extractorStart := time.Now()
			timeoutCtx, cancel := context.WithTimeout(ctx, e.cfg.ExtractorTimeout)
			res, err := ext.Extract(timeoutCtx, selectedPages)
			cancel()
			if err != nil && (timeoutCtx.Err() == context.DeadlineExceeded ||
				strings.Contains(strings.ToLower(err.Error()), "timeout") ||
				strings.Contains(strings.ToLower(err.Error()), "deadline")) {
				bContext.Logger.Warn("extractor_timeout_retry",
					"name", ext.Name(), "timeout", e.cfg.ExtractorTimeout)
				retryCtx, retryCancel := context.WithTimeout(ctx, e.cfg.ExtractorTimeout)
				res, err = ext.Extract(retryCtx, selectedPages)
				retryCancel()
			}
			extractorDuration := time.Since(extractorStart)
			bContext.Metrics.RecordExtractorDuration(ext.Name(), extractorDuration)

			if err != nil {
				if strings.Contains(strings.ToLower(err.Error()), "timeout") ||
					strings.Contains(strings.ToLower(err.Error()), "deadline") {
					bContext.Logger.Error("extractor_timeout", "name", ext.Name(), "timeout", e.cfg.ExtractorTimeout)
					bContext.Metrics.RecordExtractorFailure(ext.Name(), "timeout exceeded")
				} else {
					bContext.Logger.Error("extractor_failed", "name", ext.Name(), "error", err, "duration", extractorDuration.Round(time.Millisecond))
					bContext.Metrics.RecordExtractorFailure(ext.Name(), err.Error())
				}
				return
			}

			bContext.Logger.Info("extractor_completed",
				"name", ext.Name(),
				"duration", fmt.Sprintf("%.1fs", extractorDuration.Seconds()),
				"prompt_tokens", res.TokenUsage.InputTokens,
				"completion_tokens", res.TokenUsage.OutputTokens,
				"total_tokens", res.TokenUsage.InputTokens+res.TokenUsage.OutputTokens,
				"page_count", res.TokenUsage.PageCount,
				"input_characters", res.TokenUsage.InputChars,
			)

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

			// Record detailed performance profiling metrics.
			perf := bctx.ExtractorPerf{
				Name:               ext.Name(),
				Duration:           extractorDuration,
				PageCount:          res.TokenUsage.PageCount,
				PromptTokens:       res.TokenUsage.InputTokens,
				CompletionTokens:   res.TokenUsage.OutputTokens,
				TotalTokens:        res.TokenUsage.InputTokens + res.TokenUsage.OutputTokens,
				InputChars:         res.TokenUsage.InputChars,
				OriginalInputChars: res.TokenUsage.OriginalInputChars,
				FilteredInputChars: res.TokenUsage.FilteredInputChars,
				SectionCount:       res.TokenUsage.SectionCount,
				CompressionRatio:   res.TokenUsage.CompressionRatio,
			}
			bContext.Metrics.RecordExtractorPerf(perf)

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

func hasTargetPage(pages []loader.RankedPage, targets []crawlertypes.PageType) bool {
	if len(targets) == 0 {
		return true
	}
	for _, p := range pages {
		for _, t := range targets {
			if p.Result.PageType == t {
				return true
			}
		}
	}
	return false
}

func printPerformanceSummary(crawlerDur time.Duration, extractionDur time.Duration, m *bctx.PipelineMetrics) {
	// Sort extractors from slowest to fastest.
	extractorPerfs := m.GetExtractorPerfs()
	sort.Slice(extractorPerfs, func(i, j int) bool {
		return extractorPerfs[i].Duration > extractorPerfs[j].Duration
	})

	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n", div)
	fmt.Printf("  Performance Diagnostics per Extractor (Slowest to Fastest)\n")
	fmt.Printf("%s\n", div)
	for i, p := range extractorPerfs {
		fmt.Printf("  %d. Extractor (%s): %.3fs\n", i+1, p.Name, p.Duration.Seconds())
		fmt.Printf("     - Prompt Tokens: %d | Completion Tokens: %d | Compression Ratio: %.1f%%\n",
			p.PromptTokens, p.CompletionTokens, p.CompressionRatio)
		fmt.Printf("     - Original Input Chars: %d | Filtered Input Chars: %d | Section Count: %d\n",
			p.OriginalInputChars, p.FilteredInputChars, p.SectionCount)
	}

	overallRuntime := crawlerDur + m.LoaderDuration + extractionDur + m.ReasoningDuration + m.ProjectionDuration

	fmt.Printf("%s\n", div)
	fmt.Printf("  Overall Pipeline Runtime Summary\n")
	fmt.Printf("%s\n", div)
	fmt.Printf("  Total Crawler Time:    %.3fs\n", crawlerDur.Seconds())
	fmt.Printf("  Total Loader Time:     %.3fs\n", m.LoaderDuration.Seconds())
	fmt.Printf("  Total Extraction Time: %.3fs\n", extractionDur.Seconds())
	fmt.Printf("  Total Reasoning Time:  %.3fs\n", m.ReasoningDuration.Seconds())
	fmt.Printf("  Projection Time:       %.3fs\n", m.ProjectionDuration.Seconds())
	fmt.Printf("  Overall Runtime:       %.3fs\n", overallRuntime.Seconds())
	fmt.Printf("%s\n\n", div)
}
