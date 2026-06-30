package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery"
	dctx "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/context"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func main() {
	loadEnv(".env")

	// ── Flags ─────────────────────────────────────────────────────────────────
	var (
		inputFlag    = flag.String("graph", "market-graph.json", "Path to input Market Knowledge Graph")
		providerFlag = flag.String("provider", "gemini", "LLM provider: gemini | deepseek")
		modelFlag    = flag.String("model", "gemini-2.5-flash", "LLM model name")
		outputFlag   = flag.String("output", "discovery-graph.json", "Path to write Discovery Knowledge Graph")
		maxCompFlag  = flag.Int("max-companies", 100, "Max candidate companies to select")
		logLevel     = flag.String("log-level", "info", "Log level: debug | info | warn | error")
		resumeFlag   = flag.Bool("resume", false, "Resume from checkpoint if exists")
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

	// ── Load Input Graph ──────────────────────────────────────────────────────
	logger.Info("loading_market_graph", "path", *inputFlag)
	graphBytes, err := os.ReadFile(*inputFlag)
	if err != nil {
		logger.Error("failed to read market graph", "path", *inputFlag, "error", err)
		os.Exit(1)
	}

	var inputGraph graph.KnowledgeGraph
	if err := json.Unmarshal(graphBytes, &inputGraph); err != nil {
		logger.Error("failed to parse market graph", "error", err)
		os.Exit(1)
	}
	logger.Info("market_graph_loaded",
		"nodes", len(inputGraph.Nodes),
		"relationships", len(inputGraph.Relationships),
	)

	// ── LLM Provider ──────────────────────────────────────────────────────────
	var provider llm.Provider
	resolvedModel := *modelFlag
	switch strings.ToLower(*providerFlag) {
	case "gemini":
		provider = llm.NewGeminiProvider("", *modelFlag)
	case "deepseek":
		modelName := *modelFlag
		if modelName == "gemini-2.5-flash" {
			modelName = "deepseek-chat"
		}
		resolvedModel = modelName
		provider = llm.NewDeepSeekProvider("", modelName)
	default:
		logger.Error("unsupported provider", "provider", *providerFlag)
		os.Exit(1)
	}

	// ── Config ────────────────────────────────────────────────────────────────
	targetDomain := extractDomain(inputGraph.Metadata.RootURL)
	cfg := discovery.DefaultConfig(provider, targetDomain)
	cfg.MaxCompanies = *maxCompFlag
	cfg.ModelName = resolvedModel

	// ── Search Client ─────────────────────────────────────────────────────────
	searchClient := search.NewClient(5)

	// ── Resume Checkpoint if active ───────────────────────────────────────────
	var cp *discovery.Checkpoint
	if *resumeFlag {
		if cpBytes, err := os.ReadFile(cfg.CheckpointFilePath); err == nil {
			var loaded discovery.Checkpoint
			if err := json.Unmarshal(cpBytes, &loaded); err == nil {
				cp = &loaded
				logger.Info("checkpoint_loaded", "path", cfg.CheckpointFilePath)
			}
		}
	}

	// ── Run Engine ────────────────────────────────────────────────────────────
	logger.Info("discovery_engine_starting", "provider", *providerFlag, "model", *modelFlag)
	engine := discovery.NewEngine(cfg, searchClient, logger)

	var result *discovery.Result
	if cp != nil {
		result, err = engine.Resume(ctx, &inputGraph, cp)
	} else {
		result, err = engine.Run(ctx, &inputGraph)
	}

	if err != nil {
		logger.Error("discovery_engine_failed", "error", err)
		os.Exit(1)
	}

	// ── Save Output Graph ─────────────────────────────────────────────────────
	outBytes, err := json.MarshalIndent(result.Graph, "", "  ")
	if err != nil {
		logger.Error("failed to marshal discovery graph", "error", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outputFlag, outBytes, 0644); err != nil {
		logger.Error("failed to write discovery graph", "path", *outputFlag, "error", err)
		os.Exit(1)
	}
	logger.Info("discovery_graph_saved", "path", *outputFlag)

	// ── Print Summary ─────────────────────────────────────────────────────────
	printSummary(result.Metrics, *inputFlag, *outputFlag)
}

func printSummary(m *dctx.PipelineMetrics, inputPath, outputPath string) {
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n", div)
	fmt.Printf("  Discovery Engine Summary\n")
	fmt.Printf("%s\n\n", div)

	fmt.Printf("  Market Graph Input\n")
	fmt.Printf("    %-26s %s\n", "Market Graph:", inputPath)
	fmt.Println()

	fmt.Printf("  Qualification Pipeline\n")
	fmt.Printf("    %-26s %d\n", "Companies Collected:", m.TotalDiscovered)
	fmt.Printf("    %-26s %d\n", "After Deduplication:", m.AfterDeduplication)
	fmt.Printf("    %-26s %d\n", "Qualified (Pass):", m.AfterFilters)
	fmt.Printf("    %-26s %d\n", "  - High Priority:", m.HighCount)
	fmt.Printf("    %-26s %d\n", "  - Medium Priority:", m.MediumCount)
	fmt.Printf("    %-26s %d\n", "  - Low Priority:", m.LowCount)
	fmt.Printf("    %-26s %d\n", "Rejected (Fail):", m.RejectCount)
	fmt.Printf("    %-26s %d\n", "Final Selected:", m.Selected)
	fmt.Println()

	fmt.Printf("  Opportunity Metrics\n")
	fmt.Printf("    %-26s %.1f/100\n", "Average Opportunity Score:", m.AvgOpportunityScore)
	fmt.Printf("    %-26s %.1f/100\n", "Average Confidence Score:", m.AvgConfidence)
	fmt.Printf("    %-26s %.1f/100\n", "  - Metadata Completeness:", m.AvgMetadataScore)
	fmt.Printf("    %-26s %.1f/100\n", "  - Source Authority:", m.AvgAuthorityScore)
	fmt.Printf("    %-26s %.1f/100\n", "  - Attribute Consistency:", m.AvgConsistencyScore)
	fmt.Printf("    %-26s %.1f/100\n", "  - Metadata Coverage:", m.AvgCoverageScore)
	fmt.Println()

	fmt.Printf("  Top Match Statistics\n")
	fmt.Printf("    %-26s %s\n", "Top Industries:", strings.Join(getTopKeys(m.TopIndustries, 3), ", "))
	fmt.Printf("    %-26s %s\n", "Top Buying Triggers:", strings.Join(getTopKeys(m.TopTriggers, 3), ", "))
	fmt.Printf("    %-26s %s\n", "Top Capabilities:", strings.Join(getTopKeys(m.TopCapabilities, 3), ", "))
	fmt.Printf("    %-26s %s\n", "Top Technologies:", strings.Join(getTopKeys(m.TopTechnologies, 3), ", "))
	fmt.Printf("    %-26s %s\n", "Top Discovered Types:", strings.Join(getTopKeys(m.TopCandidateTypes, 3), ", "))
	fmt.Printf("    %-26s %s\n", "Research Difficulties:", strings.Join(getTopKeys(m.TopResearchDifficulties, 3), ", "))
	if len(m.TopRejectionReasons) > 0 {
		fmt.Printf("    %-26s %s\n", "Top Rejection Reasons:", strings.Join(getTopKeys(m.TopRejectionReasons, 3), ", "))
	}
	fmt.Println()

	fmt.Printf("  Provider Statistics\n")
	fmt.Printf("    %-15s %-12s %-12s %-12s\n", "Provider", "Collected", "Accepted", "Rejected")
	fmt.Printf("    %-15s %-12s %-12s %-12s\n", "--------", "---------", "--------", "--------")
	providersList := []string{"Crunchbase", "YC", "Product Hunt", "GitHub", "Google"}
	for _, p := range providersList {
		stats := m.ProviderStats[p]
		fmt.Printf("    %-15s %-12d %-12d %-12d\n", p, stats.Collected, stats.Accepted, stats.Rejected)
	}
	fmt.Println()

	fmt.Printf("  Stage Timings\n")
	fmt.Printf("    %-26s %s\n", "Planning:", m.PlannerDuration.Round(time.Millisecond))
	fmt.Printf("    %-26s %s\n", "Search & Parse:", m.SearchDuration.Round(time.Millisecond))
	fmt.Printf("    %-26s %s\n", "Deduplication:", m.DeduplicateDuration.Round(time.Millisecond))
	fmt.Printf("    %-26s %s\n", "Qualification:", m.FilterDuration.Round(time.Millisecond))
	fmt.Printf("    %-26s %s\n", "Validation:", m.ValidationDuration.Round(time.Millisecond))
	fmt.Printf("    %-26s %s\n", "Total Duration:", m.TotalDuration.Round(time.Millisecond))
	fmt.Println()

	fmt.Printf("  Output File\n")
	fmt.Printf("    %-26s %s\n", "Discovery Graph:", outputPath)
	fmt.Printf("%s\n", div)
}

func getTopKeys(m map[string]int, limit int) []string {
	type kv struct {
		Key   string
		Value int
	}
	var list []kv
	for k, v := range m {
		if k == "" {
			continue
		}
		list = append(list, kv{k, v})
	}
	// Sort descending
	sort.Slice(list, func(i, j int) bool {
		return list[i].Value > list[j].Value
	})
	var result []string
	for i := 0; i < len(list) && i < limit; i++ {
		result = append(result, fmt.Sprintf("%s (%d)", list[i].Key, list[i].Value))
	}
	if len(result) == 0 {
		return []string{"None"}
	}
	return result
}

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
