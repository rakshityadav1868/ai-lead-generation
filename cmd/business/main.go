package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler"
	crawlerconfig "github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/storage"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func main() {
	loadEnv(".env")

	// --- Flags ---
	var (
		targetURL       = flag.String("url", "", "Website URL to analyze (required)")
		providerFlag    = flag.String("provider", "gemini", "LLM provider: gemini | mock")
		modelFlag       = flag.String("model", "gemini-2.5-flash", "LLM model name")
		outputFlag      = flag.String("output", "business-graph.json", "Output JSON path for the Knowledge Graph")
		logLevel        = flag.String("log-level", "info", "Log level: debug | info | warn | error")
		concurrencyFlag = flag.Int("concurrency", 1, "LLM extraction concurrency limit")
	)
	flag.Parse()

	if *targetURL == "" {
		fmt.Fprintln(os.Stderr, "error: -url is required")
		flag.Usage()
		os.Exit(1)
	}

	// --- Logger ---
	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	// --- Context with signal handling ---
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// --- Storage for Crawler ---
	// If DATABASE_URL is set, use Postgres; otherwise NoOpStore
	var store storage.Store
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL != "" {
		var err error
		store, err = storage.NewPostgresStore(ctx, dbURL)
		if err != nil {
			logger.Error("failed to connect to database", "error", err)
			os.Exit(1)
		}
		defer store.Close()
		logger.Info("database connected for crawling results persistence")
	} else {
		store = storage.NewNoOpStore()
	}

	// --- Crawler execution ---
	logger.Info("starting crawler", "url", *targetURL)
	c := crawler.New(store, logger)
	session, err := c.Crawl(ctx, crawlerconfig.CrawlConfig{
		StartURL: *targetURL,
		Profile:  crawlerconfig.ProfileBusinessUnderstanding,
	})
	if err != nil {
		logger.Error("crawl failed", "error", err)
		os.Exit(1)
	}
	logger.Info("crawl completed", "pages_visited", session.Stats.PagesVisited, "duration", session.Stats.Duration)

	// --- Initialize Provider ---
	var provider llm.Provider
	switch strings.ToLower(*providerFlag) {
	case "gemini":
		provider = llm.NewGeminiProvider("", *modelFlag)
	case "deepseek":
		modelName := *modelFlag
		if modelName == "gemini-2.5-flash" || modelName == "deepseek-chat" {
			modelName = "deepseek/deepseek-chat"
		}
		provider = llm.NewOpenRouterProvider("", modelName)
	case "openrouter":
		modelName := *modelFlag
		if modelName == "gemini-2.5-flash" || modelName == "deepseek-chat" {
			modelName = "deepseek/deepseek-chat"
		}
		provider = llm.NewOpenRouterProvider("", modelName)
	case "mock":
		mockProv := llm.NewMockProvider()
		mockProv.Model = *modelFlag
		// Seed mock provider responses for the extractors/reasoner to run successfully
		mockProv.Responses["identity"] = `{"entities": [{"type": "company", "value": "Stripe", "confidence": 95, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Stripe", "confidence": 95}]}], "relationships": []}`
		mockProv.Responses["product"] = `{"entities": [{"type": "product", "value": "Payments", "confidence": 90, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Payments", "confidence": 90}], "properties": {"description": "Payment gateway", "category": "API"}}], "relationships": [{"source_value": "Stripe", "source_type": "company", "target_value": "Payments", "target_type": "product", "rel_type": "OFFERS", "confidence": 90, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Stripe offers Payments", "confidence": 90}]}]}`
		mockProv.Responses["feature"] = `{"entities": [{"type": "feature", "value": "Billing", "confidence": 85, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Billing features", "confidence": 85}]}], "relationships": []}`
		mockProv.Responses["pricing"] = `{"entities": [{"type": "pricing", "value": "Usage-based", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Usage pricing", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["business model"] = `{"entities": [{"type": "business_model", "value": "SaaS", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "SaaS business model", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["customer"] = `{"entities": [{"type": "customer", "value": "Startups", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Startup customers", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["persona"] = `{"entities": [{"type": "buyer_persona", "value": "Developer", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "For developers", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["use case"] = `{"entities": [{"type": "use_case", "value": "Online Sales", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Online sales use case", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["integration"] = `{"entities": [{"type": "integration", "value": "Salesforce", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Salesforce integration", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["competitor"] = `{"entities": [{"type": "competitor", "value": "Adyen", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Adyen competitor", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["technology"] = `{"entities": [{"type": "technology", "value": "Go", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Built with Go", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["reasoning"] = `{"inferred_relationships": [], "reclassifications": [], "insights": [], "contradictions": []}`
		provider = mockProv
	default:
		logger.Error("unsupported provider", "provider", *providerFlag)
		os.Exit(1)
	}

	// --- Initialize Engine ---
	cfg := business.DefaultConfig(provider)
	cfg.Concurrency = *concurrencyFlag
	engine := business.NewEngine(cfg)

	// --- Analyze CrawlSession ---
	logger.Info("starting business engine analysis")
	analyzeStart := time.Now()
	result, err := engine.Analyze(ctx, session)
	analyzeDuration := time.Since(analyzeStart)
	if err != nil {
		logger.Error("analysis failed", "error", err)
		os.Exit(1)
	}
	logger.Info("analysis complete")

	// --- Save Knowledge Graph ---
	graphBytes, err := json.MarshalIndent(result.Graph, "", "  ")
	if err != nil {
		logger.Error("failed to marshal knowledge graph", "error", err)
		os.Exit(1)
	}

	err = os.WriteFile(*outputFlag, graphBytes, 0644)
	if err != nil {
		logger.Error("failed to save knowledge graph", "error", err, "path", *outputFlag)
		os.Exit(1)
	}
	logger.Info("saved knowledge graph to file", "path", *outputFlag)

	// --- Metrics Calculation ---
	// 1. Average Confidence
	var totalConfidence float64
	var totalCount int
	for _, node := range result.Graph.Nodes {
		totalConfidence += float64(node.Confidence)
		totalCount++
	}
	for _, rel := range result.Graph.Relationships {
		totalConfidence += float64(rel.Confidence)
		totalCount++
	}
	avgConfidence := 0.0
	if totalCount > 0 {
		avgConfidence = totalConfidence / float64(totalCount)
	}

	// 2. Graph Health
	valErrs := result.Graph.Validate()
	var numErrors, numWarnings int
	for _, valErr := range valErrs {
		if valErr.Severity == "error" {
			numErrors++
		} else {
			numWarnings++
		}
	}
	healthScore := 100 - (numErrors * 25) - (numWarnings * 5)
	if healthScore < 0 {
		healthScore = 0
	}
	healthStr := fmt.Sprintf("%d%% (%d errors, %d warnings)", healthScore, numErrors, numWarnings)
	if numErrors == 0 && numWarnings == 0 {
		healthStr = "100% (Healthy)"
	}

	// 3. Token usage
	totalInputTokens := result.Costs.TotalInputTokens()
	totalOutputTokens := result.Costs.TotalOutputTokens()
	totalTokens := totalInputTokens + totalOutputTokens

	// 4. Extractor counts
	numExtractors := 11
	numFailed := len(result.Metrics.ExtractorFailures)
	numSucceeded := numExtractors - numFailed
	pagesSelected := result.Metrics.PagesLoaded - result.Metrics.PagesFiltered

	// 5. Total extractor wall time (sum, not parallel — for throughput insight)
	var totalExtractorTime time.Duration
	for _, d := range result.Metrics.ExtractorDurations {
		totalExtractorTime += d
	}

	// --- Print Business Understanding Summary ---
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n", div)
	fmt.Printf("  Business Understanding Summary\n")
	fmt.Printf("%s\n\n", div)

	// Pipeline section
	fmt.Printf("  Pipeline\n")
	fmt.Printf("    %-24s %d\n", "Pages Crawled:", session.Stats.PagesVisited)
	fmt.Printf("    %-24s %d (Filtered: %d)\n", "Pages Selected:", pagesSelected, result.Metrics.PagesFiltered)
	fmt.Printf("    %-24s %d run, %d succeeded, %d failed\n", "Extractors:", numExtractors, numSucceeded, numFailed)
	if numFailed > 0 {
		for name, errMsg := range result.Metrics.ExtractorFailures {
			short := errMsg
			if len(short) > 60 {
				short = short[:60] + "..."
			}
			fmt.Printf("      ✗ %-20s %s\n", name+":", short)
		}
	}
	fmt.Println()

	// Stage timing
	fmt.Printf("  Stage Timing\n")
	if totalExtractorTime > 0 {
		fmt.Printf("    %-24s %s\n", "Extractors (total):", totalExtractorTime.Round(time.Millisecond))
	}
	if result.Metrics.ReasoningDuration > 0 {
		fmt.Printf("    %-24s %s\n", "Reasoning Pipeline:", result.Metrics.ReasoningDuration.Round(time.Millisecond))
	}
	if result.Metrics.GraphBuildDuration > 0 {
		fmt.Printf("    %-24s %s\n", "Graph Build:", result.Metrics.GraphBuildDuration.Round(time.Millisecond))
	}
	fmt.Printf("    %-24s %s\n", "Total Execution:", analyzeDuration.Round(time.Millisecond))
	fmt.Println()

	// Per-extractor breakdown (only if any succeeded)
	if len(result.Metrics.ExtractorDurations) > 0 {
		fmt.Printf("  Extractor Breakdown\n")
		// Ordered extractor names for deterministic output
		extractorOrder := []string{
			"identity", "product", "feature", "pricing", "business_model",
			"customer", "persona", "usecase", "integration", "competitor", "technology",
		}
		perExt := result.Costs.PerExtractor()
		for _, name := range extractorOrder {
			d, hasDuration := result.Metrics.ExtractorDurations[name]
			_, hasFailed := result.Metrics.ExtractorFailures[name]
			usage := perExt[name]
			status := "✓"
			if hasFailed {
				status = "✗"
			}
			if hasDuration || hasFailed {
				tokStr := ""
				if usage.InputTokens+usage.OutputTokens > 0 {
					tokStr = fmt.Sprintf("  (%d tok)", usage.InputTokens+usage.OutputTokens)
				}
				dStr := ""
				if hasDuration {
					dStr = d.Round(time.Millisecond).String()
				} else {
					dStr = "failed"
				}
				fmt.Printf("    %s %-20s %8s%s\n", status, name+":", dStr, tokStr)
			}
		}
		fmt.Println()
	}

	// Graph section
	fmt.Printf("  Knowledge Graph\n")
	fmt.Printf("    %-24s %d\n", "Total Nodes:", result.Graph.NodeCount())
	fmt.Printf("    %-24s %d\n", "Total Relationships:", result.Graph.RelationshipCount())
	fmt.Printf("    %-24s %.1f%%\n", "Average Confidence:", avgConfidence)
	fmt.Printf("    %-24s %s\n", "Graph Health:", healthStr)
	fmt.Println()

	// Tokens & cost section
	fmt.Printf("  Tokens & Cost\n")
	fmt.Printf("    %-24s %s\n", "Input Tokens:", formatInt(totalInputTokens))
	fmt.Printf("    %-24s %s\n", "Output Tokens:", formatInt(totalOutputTokens))
	fmt.Printf("    %-24s %s\n", "Total Tokens:", formatInt(totalTokens))
	fmt.Printf("    %-24s $%.6f\n", "Estimated Cost:", result.Costs.TotalEstimatedCost())
	fmt.Println()

	// Market Inference sections (shown only if market inference produced nodes)
	if result.Metrics.MarketInferenceNodes > 0 {
		// Market Position (Inferred)
		fmt.Printf("  Market Position (Inferred)\n")
		printInferredSingleton(result.Graph, graph.NodeTypeProductCategory, "Product Category:")
		printInferredSingleton(result.Graph, graph.NodeTypeMarketPosition, "Market Position:")
		printInferredSingleton(result.Graph, graph.NodeTypeTechnicalMaturity, "Technical Maturity:")
		printInferredSingleton(result.Graph, graph.NodeTypeBuyingMotion, "Buying Motion:")
		fmt.Println()

		// Target Market (Inferred)
		fmt.Printf("  Target Market (Inferred)\n")
		printInferredList(result.Graph, graph.NodeTypeIndustry, "true", "Primary Industries:")
		printInferredList(result.Graph, graph.NodeTypeIndustry, "false", "Secondary Industries:")
		printInferredList(result.Graph, graph.NodeTypeMarketSegment, "", "Company Sizes:")
		printInferredList(result.Graph, graph.NodeTypeDepartment, "", "Departments:")
		fmt.Println()
	}

	// Output path
	fmt.Printf("  Output: %s\n", *outputFlag)
	fmt.Printf("%s\n", div)
}

// formatInt formats an integer with comma separators for readability.
func formatInt(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var result []byte
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			result = append(result, ',')
		}
		result = append(result, byte(c))
	}
	return string(result)
}

// printInferredSingleton prints a single-value inferred market attribute.
// Only nodes with the "inferred":"true" property are shown.
func printInferredSingleton(g *graph.KnowledgeGraph, nodeType graph.NodeType, label string) {
	nodes := g.GetNodesByType(nodeType)
	for _, n := range nodes {
		if n.Properties["inferred"] != "true" {
			continue
		}
		fmt.Printf("    %-24s %-30s (confidence: %d%%)\n", label, n.Value, n.Confidence)
		return
	}
}

// printInferredList prints a multi-value inferred market attribute list.
// primaryFilter: if non-empty, only shows nodes where is_primary==primaryFilter.
// Nodes are joined with " · " for compact display.
func printInferredList(g *graph.KnowledgeGraph, nodeType graph.NodeType, primaryFilter string, label string) {
	nodes := g.GetNodesByType(nodeType)
	var values []string
	for _, n := range nodes {
		if n.Properties["inferred"] != "true" {
			continue
		}
		if primaryFilter != "" {
			if n.Properties["is_primary"] != primaryFilter {
				continue
			}
		}
		values = append(values, n.Value)
	}
	if len(values) > 0 {
		fmt.Printf("    %-24s %s\n", label, strings.Join(values, " · "))
	}
}

func loadEnv(filename string) {
	bytes, err := os.ReadFile(filename)
	if err != nil {
		return
	}
	lines := strings.Split(string(bytes), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			val := strings.TrimSpace(parts[1])
			if strings.HasPrefix(val, "\"") && strings.HasSuffix(val, "\"") {
				val = val[1 : len(val)-1]
			} else if strings.HasPrefix(val, "'") && strings.HasSuffix(val, "'") {
				val = val[1 : len(val)-1]
			}
			if os.Getenv(key) == "" {
				os.Setenv(key, val)
			}
		}
	}
}
