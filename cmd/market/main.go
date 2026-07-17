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

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/validator"
)

func main() {
	loadEnv(".env")

	// ── Flags ─────────────────────────────────────────────────────────────────
	var (
		inputFlag    = flag.String("graph", "business-graph.json", "Path to input Business Knowledge Graph")
		providerFlag = flag.String("provider", "gemini", "LLM provider: gemini | deepseek")
		modelFlag    = flag.String("model", "gemini-2.5-flash", "LLM model name")
		outputFlag   = flag.String("output", "market-graph.json", "Path to write Market Knowledge Graph")
		queriesFlag  = flag.Int("queries", 5, "Max DuckDuckGo search queries to run")
		logLevel     = flag.String("log-level", "info", "Log level: debug | info | warn | error")
	)
	flag.Parse()

	// ── Logger ────────────────────────────────────────────────────────────────
	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	// ── Context + Signal handling ─────────────────────────────────────────────
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// ── Load Business Graph ───────────────────────────────────────────────────
	logger.Info("loading_business_graph", "path", *inputFlag)
	graphBytes, err := os.ReadFile(*inputFlag)
	if err != nil {
		logger.Error("failed to read business graph", "path", *inputFlag, "error", err)
		os.Exit(1)
	}

	var inputGraph graph.KnowledgeGraph
	if err := json.Unmarshal(graphBytes, &inputGraph); err != nil {
		logger.Error("failed to parse business graph", "error", err)
		os.Exit(1)
	}
	logger.Info("business_graph_loaded",
		"nodes", len(inputGraph.Nodes),
		"relationships", len(inputGraph.Relationships),
		"root_url", inputGraph.Metadata.RootURL,
	)

	// ── LLM Provider ──────────────────────────────────────────────────────────
	var provider llm.Provider
	switch strings.ToLower(*providerFlag) {
	case "gemini":
		provider = llm.NewGeminiProvider("", *modelFlag)
	case "deepseek":
		modelName := *modelFlag
		if modelName == "gemini-2.5-flash" || modelName == "deepseek-v4-flash" {
			modelName = "deepseek/deepseek-v4-flash"
		}
		provider = llm.NewOpenRouterProvider("", modelName)
	case "openrouter":
		modelName := *modelFlag
		if modelName == "gemini-2.5-flash" || modelName == "deepseek-v4-flash" {
			modelName = "deepseek/deepseek-v4-flash"
		}
		provider = llm.NewOpenRouterProvider("", modelName)
	default:
		logger.Error("unsupported provider", "provider", *providerFlag)
		os.Exit(1)
	}

	// ── Build engine config ───────────────────────────────────────────────────
	targetDomain := extractDomain(inputGraph.Metadata.RootURL)
	cfg := market.DefaultConfig(provider, targetDomain)
	cfg.MaxQueries = *queriesFlag

	// ── Run Engine ────────────────────────────────────────────────────────────
	logger.Info("market_engine_starting", "provider", *providerFlag, "model", *modelFlag, "max_queries", cfg.MaxQueries)
	engineStart := time.Now()

	engine := market.NewEngine(cfg)
	result, err := engine.Run(ctx, &inputGraph)
	totalDuration := time.Since(engineStart)
	if err != nil {
		logger.Error("market_engine_failed", "error", err)
		os.Exit(1)
	}

	// ── Save Market Graph ─────────────────────────────────────────────────────
	outBytes, err := json.MarshalIndent(result.Graph, "", "  ")
	if err != nil {
		logger.Error("failed to marshal market graph", "error", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outputFlag, outBytes, 0644); err != nil {
		logger.Error("failed to write market graph", "path", *outputFlag, "error", err)
		os.Exit(1)
	}
	logger.Info("market_graph_saved", "path", *outputFlag)

	// ── Compute Report Metrics ────────────────────────────────────────────────
	var numErrors, numWarnings int
	for _, issue := range result.ValidationIssues {
		if issue.Severity == "error" {
			numErrors++
		} else {
			numWarnings++
		}
	}
	healthScore := 100 - numErrors*25 - numWarnings*5
	if healthScore < 0 {
		healthScore = 0
	}
	healthStr := fmt.Sprintf("%d%% (%d errors, %d warnings)", healthScore, numErrors, numWarnings)
	if numErrors == 0 && numWarnings == 0 {
		healthStr = "100% (Healthy)"
	}

	totalInputTok := result.Costs.TotalInputTokens()
	totalOutputTok := result.Costs.TotalOutputTokens()
	totalTok := totalInputTok + totalOutputTok

	// ── Print Summary ─────────────────────────────────────────────────────────
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n", div)
	fmt.Printf("  Market Understanding Summary\n")
	fmt.Printf("%s\n\n", div)

	fmt.Printf("  Input\n")
	fmt.Printf("    %-26s %s\n", "Business Graph:", *inputFlag)
	fmt.Printf("    %-26s %d nodes, %d relationships\n", "Graph Size:",
		len(result.Graph.Nodes)-result.Metrics.NodesAdded,
		len(result.Graph.Relationships)-result.Metrics.RelationshipsAdded)
	fmt.Println()

	fmt.Printf("  Research\n")
	fmt.Printf("    %-26s %d\n", "Search Queries Run:", result.Metrics.QueriesRun)
	fmt.Printf("    %-26s %d\n", "Pages Fetched:", result.Metrics.PagesFetched)
	fmt.Printf("    %-26s %d\n", "Pages Skipped:", result.Metrics.PagesSkipped)
	fmt.Printf("    %-26s %d\n", "Evidence Snippets:", result.Metrics.EvidenceSnippets)
	fmt.Printf("    %-26s %d\n", "Evidence Extracted:", result.Metrics.EvidenceExtracted)
	fmt.Printf("    %-26s %d\n", "Evidence Rejected:", result.Metrics.EvidenceRejected)
	fmt.Printf("    %-26s %d\n", "Inferences Created:", result.Metrics.InferencesCreated)
	fmt.Println()

	fmt.Printf("  Stage Timing\n")
	fmt.Printf("    %-26s %s\n", "Planning:", result.Metrics.PlannerDuration.Round(time.Millisecond))
	fmt.Printf("    %-26s %s\n", "Collection:", result.Metrics.CollectorDuration.Round(time.Millisecond))
	fmt.Printf("    %-26s %s\n", "Reasoning/Research:", result.Metrics.ReasonerDuration.Round(time.Millisecond))
	fmt.Printf("    %-26s %s\n", "Graph Build:", result.Metrics.BuilderDuration.Round(time.Millisecond))
	fmt.Printf("    %-26s %s\n", "Total:", totalDuration.Round(time.Millisecond))
	fmt.Println()

	fmt.Printf("  Market Graph Output\n")
	fmt.Printf("    %-26s %d\n", "Total Nodes:", len(result.Graph.Nodes))
	fmt.Printf("    %-26s %d\n", "Total Relationships:", len(result.Graph.Relationships))
	fmt.Printf("    %-26s %d\n", "Nodes Added:", result.Metrics.NodesAdded)
	fmt.Printf("    %-26s %d\n", "Relationships Added:", result.Metrics.RelationshipsAdded)
	fmt.Println()

	fmt.Printf("  Market Intelligence Nodes\n")
	fmt.Printf("    %-26s %d\n", "Buying Triggers:", result.Metrics.BuyingTriggers)
	fmt.Printf("    %-26s %d\n", "Pain Triggers:", result.Metrics.PainTriggers)
	fmt.Printf("    %-26s %d\n", "Negative Targets:", result.Metrics.NegativeTargets)
	fmt.Printf("    %-26s %d\n", "Search Strategies:", result.Metrics.SearchStrategies)
	fmt.Println()

	// Print search strategies if any.
	strategies := result.Graph.GetNodesByType(graph.NodeTypeSearchStrategy)
	if len(strategies) > 0 {
		fmt.Printf("  Search Strategies\n")
		for _, s := range strategies {
			short := s.Value
			if len(short) > 70 {
				short = short[:70] + "..."
			}
			fmt.Printf("    • %s (confidence: %d%%)\n", short, s.Confidence)
		}
		fmt.Println()
	}

	// Print competitors.
	competitors := result.Graph.GetNodesByType(graph.NodeTypeCompetitor)
	if len(competitors) > 0 {
		fmt.Printf("  Inferred Competitors\n")
		for _, c := range competitors {
			fmt.Printf("    • %s (confidence: %d%%)\n", c.Value, c.Confidence)
		}
		fmt.Println()
	}

	// Print buying triggers.
	triggers := result.Graph.GetNodesByType(graph.NodeTypeBuyingTrigger)
	if len(triggers) > 0 {
		fmt.Printf("  Buying Triggers\n")
		for _, t := range triggers {
			fmt.Printf("    • %s (confidence: %d%%)\n", t.Value, t.Confidence)
		}
		fmt.Println()
	}

	// Print validation issues.
	if len(result.ValidationIssues) > 0 {
		fmt.Printf("  Validation\n")
		fmt.Printf("    %-26s %s\n", "Graph Health:", healthStr)
		for _, issue := range result.ValidationIssues {
			symbol := "⚠"
			if issue.Severity == "error" {
				symbol = "✗"
			}
			fmt.Printf("    %s %s\n", symbol, issue.Message)
		}
		fmt.Println()
	}

	fmt.Printf("  Tokens & Cost\n")
	fmt.Printf("    %-26s %s\n", "Input Tokens:", formatInt(totalInputTok))
	fmt.Printf("    %-26s %s\n", "Output Tokens:", formatInt(totalOutputTok))
	fmt.Printf("    %-26s %s\n", "Total Tokens:", formatInt(totalTok))
	fmt.Printf("    %-26s $%.6f\n", "Estimated Cost:", result.Costs.TotalEstimatedCost())
	fmt.Println()

	fmt.Printf("  Output: %s\n", *outputFlag)
	fmt.Printf("%s\n", div)
}

// ── Helpers ────────────────────────────────────────────────────────────────

func extractDomain(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	s := rawURL
	if idx := strings.Index(s, "://"); idx >= 0 {
		s = s[idx+3:]
	}
	if idx := strings.Index(s, "/"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimPrefix(s, "www.")
	return strings.ToLower(s)
}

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

func printValidation(issues []validator.ValidationIssue) {
	for _, issue := range issues {
		if issue.Severity == "error" {
			fmt.Fprintf(os.Stderr, "  ✗ %s\n", issue.Message)
		} else {
			fmt.Fprintf(os.Stderr, "  ⚠ %s\n", issue.Message)
		}
	}
}

func loadEnv(filename string) {
	data, err := os.ReadFile(filename)
	if err != nil {
		return
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key := strings.TrimSpace(parts[0])
		val := strings.TrimSpace(parts[1])
		if (strings.HasPrefix(val, "\"") && strings.HasSuffix(val, "\"")) ||
			(strings.HasPrefix(val, "'") && strings.HasSuffix(val, "'")) {
			val = val[1 : len(val)-1]
		}
		if os.Getenv(key) == "" {
			os.Setenv(key, val)
		}
	}
}
