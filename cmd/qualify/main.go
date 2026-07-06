// Command qualify runs the post-research Qualification Engine: it ranks
// research-approved companies into a prioritized opportunity list with a
// deterministic score, tier, next action, and reasoning. Zero LLM calls.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/qualify"
)

func main() {
	var (
		reportsFlag  = flag.String("reports", ".research/reports", "Directory of persisted research reports")
		graphFlag    = flag.String("research-graph", "research-graph.json", "Path to the Research Knowledge Graph (optional; overlay skipped if missing)")
		outGraphFlag = flag.String("output-graph", "qualified-graph.json", "Path to write the graph with the opportunity overlay")
		outFlag      = flag.String("output", ".qualify/opportunities.json", "Path to write the ranked opportunity list")
		minScoreFlag = flag.Int("min-score", 0, "Drop opportunities scoring below this (0 keeps all)")
		logLevel     = flag.String("log-level", "info", "Log level: debug | info | warn | error")
	)
	flag.Parse()

	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	cfg := qualify.DefaultConfig()
	cfg.ReportsDir = *reportsFlag
	cfg.MinScore = *minScoreFlag

	reports, err := qualify.LoadReports(cfg.ReportsDir)
	if err != nil {
		logger.Error("failed to load research reports", "dir", cfg.ReportsDir, "error", err)
		os.Exit(1)
	}
	logger.Info("reports_loaded", "count", len(reports), "dir", cfg.ReportsDir)

	result := qualify.Run(cfg, reports)

	if err := qualify.Save(*outFlag, result); err != nil {
		logger.Error("failed to save opportunities", "path", *outFlag, "error", err)
		os.Exit(1)
	}
	logger.Info("opportunities_saved", "path", *outFlag)

	// Graph overlay is best-effort: the artifact above is the primary output.
	if data, err := os.ReadFile(*graphFlag); err == nil {
		var g graph.KnowledgeGraph
		if err := json.Unmarshal(data, &g); err != nil {
			logger.Warn("research graph unreadable — skipping overlay", "path", *graphFlag, "error", err)
		} else {
			nodes, rels := qualify.ApplyToGraph(&g, result)
			qualify.StampMetadata(&g)
			outBytes, _ := json.MarshalIndent(&g, "", "  ")
			if err := os.WriteFile(*outGraphFlag, outBytes, 0644); err != nil {
				logger.Error("failed to write qualified graph", "path", *outGraphFlag, "error", err)
				os.Exit(1)
			}
			logger.Info("graph_overlay_saved", "path", *outGraphFlag, "nodes_added", nodes, "rels_added", rels)
		}
	} else {
		logger.Warn("research graph not found — skipping overlay", "path", *graphFlag)
	}

	printSummary(result, *outFlag)
}

func printSummary(result *qualify.Result, outputPath string) {
	m := result.Metrics
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n  Qualification Summary\n%s\n\n", div, div)
	fmt.Printf("  Reports Loaded:           %d\n", m.ReportsLoaded)
	fmt.Printf("  Approved:                 %d\n", m.Approved)
	fmt.Printf("  Rejected:                 %d\n", m.Rejected)
	fmt.Printf("  Insufficient Evidence:    %d\n", m.Insufficient)
	fmt.Printf("  Errored:                  %d\n", m.Errored)
	fmt.Printf("\n  Opportunities Ranked:     %d  (P1: %d  P2: %d  P3: %d)\n", m.Opportunities, m.P1, m.P2, m.P3)
	fmt.Printf("  Re-research Queue:        %d\n", m.ReResearch)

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
