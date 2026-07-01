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
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func main() {
	loadEnv(".env")

	// ── Flags ─────────────────────────────────────────────────────────────────
	var (
		inputFlag        = flag.String("graph", "market-graph.json", "Path to input Market Knowledge Graph")
		businessFlag     = flag.String("business-graph", "", "Path to Business Knowledge Graph (optional but recommended)")
		providerFlag     = flag.String("provider", "gemini", "LLM provider: gemini | deepseek")
		modelFlag        = flag.String("model", "gemini-2.5-flash", "LLM model name")
		outputFlag       = flag.String("output", "discovery-graph.json", "Path to write Discovery Knowledge Graph")
		maxCompFlag      = flag.Int("max-companies", 100, "Max candidate companies to select")
		logLevel         = flag.String("log-level", "info", "Log level: debug | info | warn | error")
		resumeFlag       = flag.Bool("resume", false, "Resume from checkpoint if exists")
		skipReasoningFlag = flag.Bool("skip-reasoning", false, "Skip Stage 5 LLM evidence reasoning (faster, lower cost)")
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

	// ── Load Business Graph (optional) ────────────────────────────────────────
	var businessGraph *graph.KnowledgeGraph
	if *businessFlag != "" {
		logger.Info("loading_business_graph", "path", *businessFlag)
		bizBytes, err := os.ReadFile(*businessFlag)
		if err != nil {
			logger.Warn("failed to read business graph — continuing without it", "path", *businessFlag, "error", err)
		} else {
			var bg graph.KnowledgeGraph
			if err := json.Unmarshal(bizBytes, &bg); err != nil {
				logger.Warn("failed to parse business graph — continuing without it", "error", err)
			} else {
				businessGraph = &bg
				logger.Info("business_graph_loaded",
					"nodes", len(bg.Nodes),
					"relationships", len(bg.Relationships),
				)
			}
		}
	}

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
	if *skipReasoningFlag {
		cfg.SkipEvidenceReasoning = true
	}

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
		result, err = engine.Resume(ctx, &inputGraph, businessGraph, cp)
	} else {
		result, err = engine.Run(ctx, &inputGraph, businessGraph)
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
	printSummary(result, *inputFlag, *outputFlag)
}

func printSummary(result *discovery.Result, inputPath, outputPath string) {
	m := result.Metrics
	g := result.Graph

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

	fmt.Printf("  High Precision Company Discovery (Engine 2.2)\n")
	fmt.Printf("    %-26s %d\n", "Search Results:", m.SearchResults)
	fmt.Printf("    %-26s %d\n", "Pages Parsed:", m.PagesParsed)
	fmt.Printf("    %-26s %d\n", "Publishers Resolved:", m.PublishersResolved)
	fmt.Printf("    %-26s %d\n", "People Filtered:", m.PeopleFiltered)
	fmt.Printf("    %-26s %d\n", "Companies Filtered:", m.CompaniesFiltered)
	fmt.Printf("    %-26s %d\n", "Candidates Created:", m.CandidatesCreated)
	fmt.Printf("    %-26s %d\n", "Candidates Rejected:", m.CandidatesRejected)
	fmt.Printf("    %-26s %d\n", "Domains Resolved:", m.DomainsResolved)
	fmt.Printf("    %-26s %d\n", "Intent Posts Parsed:", m.IntentPostsParsed)
	fmt.Printf("    %-26s %d\n", "Mentioned Companies:", m.MentionedCompaniesCount)
	fmt.Printf("    %-26s %d\n", "Evidence Count:", m.EvidenceCount)
	fmt.Printf("    %-26s %.1f%%\n", "Avg Resolution Conf:", m.AvgResolutionConfidence)
	fmt.Printf("    %-26s %.1f%%\n", "Pub Resolution Rate:", m.PublisherResolutionRate)
	fmt.Println()

	// Buyer Eligibility Metrics (Phase 1.8)
	eligNodes := g.GetNodesByType(graph.NodeTypeBuyerEligibility)
	var totalFit int
	var totalConf int
	var fitCount int
	fitDist := map[string]int{
		"90-100": 0,
		"70-89":  0,
		"50-69":  0,
		"30-49":  0,
		"0-29":   0,
	}
	counts := map[string]int{
		"POTENTIAL_CUSTOMER":  0,
		"PARTNER":             0,
		"ADJACENT_COMPANY":    0,
		"DIRECT_COMPETITOR":   0,
		"INDIRECT_COMPETITOR": 0,
		"SUPPLIER":            0,
		"SYSTEM_INTEGRATOR":   0,
		"UNKNOWN":             0,
	}
	var rejectedCount int
	acceptedReasons := make(map[string]int)
	rejectedReasons := make(map[string]int)

	for _, n := range eligNodes {
		cat := n.Properties["category"]
		action := n.Properties["recommended_action"]
		counts[cat]++
		if action == "REJECT" {
			rejectedCount++
		}

		var fit int
		fmt.Sscanf(n.Properties["commercial_fit"], "%d", &fit)
		totalFit += fit

		var conf int
		fmt.Sscanf(n.Properties["confidence"], "%d", &conf)
		totalConf += conf

		fitCount++

		if fit >= 90 {
			fitDist["90-100"]++
		} else if fit >= 70 {
			fitDist["70-89"]++
		} else if fit >= 50 {
			fitDist["50-69"]++
		} else if fit >= 30 {
			fitDist["30-49"]++
		} else {
			fitDist["0-29"]++
		}

		r := n.Properties["reason"]
		if r != "" {
			if action == "REJECT" {
				rejectedReasons[r]++
			} else {
				acceptedReasons[r]++
			}
		}
	}

	avgCommercialFit := 0.0
	avgConfidence := 0.0
	if fitCount > 0 {
		avgCommercialFit = float64(totalFit) / float64(fitCount)
		avgConfidence = float64(totalConf) / float64(fitCount)
	}

	fmt.Printf("  Buyer Eligibility (Phase 1.8)\n")
	fmt.Printf("    %-26s %d\n", "Potential Customers:", counts["POTENTIAL_CUSTOMER"])
	fmt.Printf("    %-26s %d\n", "Partners:", counts["PARTNER"])
	fmt.Printf("    %-26s %d\n", "Competitors:", counts["DIRECT_COMPETITOR"]+counts["INDIRECT_COMPETITOR"])
	fmt.Printf("    %-26s %d\n", "Adjacent Companies:", counts["ADJACENT_COMPANY"])
	fmt.Printf("    %-26s %d\n", "Unknown:", counts["UNKNOWN"])
	fmt.Printf("    %-26s %d\n", "Rejected:", rejectedCount)
	fmt.Printf("    %-26s %.1f/100\n", "Average Commercial Fit:", avgCommercialFit)
	fmt.Printf("    %-26s %.1f%%\n", "Average Buyer Confidence:", avgConfidence)
	fmt.Println()

	fmt.Printf("  Commercial Fit Distribution\n")
	fmt.Printf("    %-26s %d\n", "90-100 (High Fit):", fitDist["90-100"])
	fmt.Printf("    %-26s %d\n", "70-89  (Good Fit):", fitDist["70-89"])
	fmt.Printf("    %-26s %d\n", "50-69  (Fair Fit):", fitDist["50-69"])
	fmt.Printf("    %-26s %d\n", "30-49  (Poor Fit):", fitDist["30-49"])
	fmt.Printf("    %-26s %d\n", "0-29   (Competitor/Reject):", fitDist["0-29"])
	fmt.Println()

	topAcc := getTopKeys(acceptedReasons, 3)
	if len(topAcc) > 0 && topAcc[0] != "None" {
		fmt.Printf("  Top Acceptance Reasons\n")
		for _, r := range topAcc {
			fmt.Printf("    • %s\n", r)
		}
		fmt.Println()
	}
	topRej := getTopKeys(rejectedReasons, 3)
	if len(topRej) > 0 && topRej[0] != "None" {
		fmt.Printf("  Top Rejection Reasons\n")
		for _, r := range topRej {
			fmt.Printf("    • %s\n", r)
		}
		fmt.Println()
	}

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
