// Command qualify runs the post-research Qualification Engine: it ranks
// candidate companies into a prioritized opportunity list using exactly one LLM call
// per company based statically on the enriched Discovery graph facts.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/qualify"
)

func main() {
	var (
		discoveryGraphFlag = flag.String("discovery-graph", "discovery-graph.json", "Path to the enriched Discovery Knowledge Graph")
		plannerFlag        = flag.String("planner", ".discovery/planner.json", "Path to the planner strategy JSON file containing ICP guidelines")
		outGraphFlag       = flag.String("output-graph", "qualified-graph.json", "Path to write the graph with qualification decisions")
		outFlag            = flag.String("output", "qualified-leads.json", "Path to write the ranked qualified leads list")
		providerFlag       = flag.String("provider", "gemini", "LLM provider: gemini | deepseek | openrouter")
		modelFlag          = flag.String("model", "gemini-2.5-flash", "LLM model to use")
		logLevel           = flag.String("log-level", "info", "Log level: debug | info | warn | error")
	)
	flag.Parse()

	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	// Initialize LLM provider
	var provider llm.Provider
	switch strings.ToLower(*providerFlag) {
	case "gemini":
		provider = llm.NewGeminiProvider("", *modelFlag)
	case "deepseek", "openrouter":
		modelName := *modelFlag
		if modelName == "gemini-2.5-flash" || modelName == "deepseek-v4-flash" {
			modelName = "deepseek/deepseek-v4-flash"
		}
		provider = llm.NewOpenRouterProvider("", modelName)
	default:
		logger.Error("unsupported provider", "provider", *providerFlag)
		os.Exit(1)
	}

	// Read planner strategy (ICP guidelines)
	var plan ltypes.PlannerStrategy
	planData, err := os.ReadFile(*plannerFlag)
	if err != nil {
		logger.Warn("planner strategy file not found, using empty guidelines", "path", *plannerFlag, "error", err)
	} else {
		if err := json.Unmarshal(planData, &plan); err != nil {
			logger.Error("failed to parse planner strategy", "path", *plannerFlag, "error", err)
			os.Exit(1)
		}
	}

	// Read enriched discovery graph
	graphData, err := os.ReadFile(*discoveryGraphFlag)
	if err != nil {
		logger.Error("failed to read discovery graph", "path", *discoveryGraphFlag, "error", err)
		os.Exit(1)
	}

	var g graph.KnowledgeGraph
	if err := json.Unmarshal(graphData, &g); err != nil {
		logger.Error("failed to parse discovery graph", "path", *discoveryGraphFlag, "error", err)
		os.Exit(1)
	}

	ctx := context.Background()
	qualEngine := qualify.NewQualificationEngine(provider)

	logger.Info("running qualification phase 3", "companies", len(g.GetNodesByType(graph.NodeTypeCandidateCompany)))
	result, err := qualEngine.RunQualification(ctx, &g, &plan)
	if err != nil {
		logger.Error("qualification run failed", "error", err)
		os.Exit(1)
	}

	// Save ranked opportunities
	if err := qualify.Save(*outFlag, result); err != nil {
		logger.Error("failed to save qualified opportunities", "path", *outFlag, "error", err)
		os.Exit(1)
	}
	logger.Info("qualified_leads_saved", "path", *outFlag)

	// Save qualified graph with qualification details
	qualify.StampMetadata(&g)
	outBytes, err := json.MarshalIndent(&g, "", "  ")
	if err != nil {
		logger.Error("failed to marshal qualified graph", "error", err)
		os.Exit(1)
	}

	if err := os.WriteFile(*outGraphFlag, outBytes, 0644); err != nil {
		logger.Error("failed to write qualified graph", "path", *outGraphFlag, "error", err)
		os.Exit(1)
	}
	logger.Info("qualified_graph_saved", "path", *outGraphFlag)

	printSummary(result, *outFlag)
}

func printSummary(result *qualify.Result, outputPath string) {
	m := result.Metrics
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n  Qualification Summary\n%s\n\n", div, div)
	fmt.Printf("  Reports Loaded:           %d\n", m.ReportsLoaded)
	fmt.Printf("  Approved (HOT/QUALIFIED):  %d\n", m.Approved)
	fmt.Printf("  Rejected:                 %d\n", m.Rejected)
	fmt.Printf("  Insufficient Evidence:    %d\n", m.Insufficient)
	fmt.Printf("  Errored:                  %d\n", m.Errored)
	fmt.Printf("\n  Opportunities Ranked:     %d  (P1: %d  P2: %d  P3: %d)\n", m.Opportunities, m.P1, m.P2, m.P3)

	if len(result.Opportunities) > 0 {
		fmt.Printf("\n  Top Opportunities:\n")
		max := len(result.Opportunities)
		if max > 10 {
			max = 10
		}
		for _, o := range result.Opportunities[:max] {
			fmt.Printf("    [%s] %-36s score %3d  → %s\n", o.Tier, truncate(o.CompanyName, 36), o.Priority, o.NextAction)
		}
	}

	fmt.Printf("\n  Output:                   %s\n", outputPath)
	fmt.Printf("  Duration:                 %s\n", m.Duration.Round(time.Millisecond))
	fmt.Printf("%s\n", div)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n-1] + "…"
}
