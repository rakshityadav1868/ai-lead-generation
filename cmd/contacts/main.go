// Command contacts runs the Contact Discovery Engine over qualification
// output: for every opportunity cleared for contact discovery it identifies
// buying-committee members from the company's own website, with verbatim
// evidence for every contact.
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
	"github.com/rakshityadav1868/ai-lead-generation/internal/contacts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/qualify"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/intake"
)

func main() {
	loadEnv(".env")

	var (
		oppsFlag     = flag.String("opportunities", ".qualify/opportunities.json", "Path to the qualification output")
		graphFlag    = flag.String("graph", "qualified-graph.json", "Path to the qualified knowledge graph (company metadata + overlay target)")
		plannerFlag  = flag.String("planner", ".discovery/planner.json", "Path to the SDR Planner strategy (the ICP, read-only)")
		outGraphFlag = flag.String("output-graph", "contacts-graph.json", "Path to write the graph with the contact overlay")
		outFlag      = flag.String("output", ".contacts/contacts.json", "Path to write discovered contacts")
		stateDirFlag = flag.String("state-dir", ".contacts", "Contact memory / checkpoint directory")

		providerFlag = flag.String("provider", "gemini", "LLM provider: gemini | deepseek | openrouter")
		modelFlag    = flag.String("model", "gemini-2.5-flash", "LLM model name")
		logLevel     = flag.String("log-level", "info", "Log level: debug | info | warn | error")

		workersFlag  = flag.Int("workers", 3, "Concurrent company workers")
		maxPagesFlag = flag.Int("max-pages", 5, "Max website pages fetched per company")
		maxLLMFlag   = flag.Int("max-llm-calls", 60, "Hard per-run LLM call ceiling")
		forceFlag    = flag.Bool("force", false, "Ignore contact memory freshness")
	)
	flag.Parse()

	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// ── Inputs ────────────────────────────────────────────────────────────────
	oppsData, err := os.ReadFile(*oppsFlag)
	if err != nil {
		logger.Error("failed to read opportunities - run cmd/qualify first", "path", *oppsFlag, "error", err)
		os.Exit(1)
	}
	var qualResult qualify.Result
	if err := json.Unmarshal(oppsData, &qualResult); err != nil {
		logger.Error("failed to parse opportunities", "path", *oppsFlag, "error", err)
		os.Exit(1)
	}

	g, err := intake.LoadGraph(*graphFlag)
	if err != nil {
		logger.Error("failed to read knowledge graph", "path", *graphFlag, "error", err)
		os.Exit(1)
	}

	plan, err := intake.LoadPlannerStrategy(*plannerFlag)
	if err != nil {
		logger.Warn("planner strategy unavailable - using PRD default buying-committee targets", "path", *plannerFlag, "error", err)
	}

	// ── Provider ──────────────────────────────────────────────────────────────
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

	// ── Config & engine ──────────────────────────────────────────────────────
	cfg := contacts.DefaultConfig(provider)
	cfg.ModelName = *modelFlag
	cfg.StateDir = *stateDirFlag
	cfg.Workers = *workersFlag
	cfg.MaxPagesPerCompany = *maxPagesFlag
	cfg.MaxLLMCalls = *maxLLMFlag
	cfg.Force = *forceFlag
	cfg.Plan = plan

	inputs := contacts.ResolveInputs(qualResult.Opportunities, g)
	logger.Info("contact_discovery_starting",
		"opportunities", len(qualResult.Opportunities),
		"companies_cleared", len(inputs),
	)
	if len(inputs) == 0 {
		fmt.Println("\nNo opportunities cleared for contact discovery (next_action=contact_discovery). Nothing to do.")
		return
	}

	engine, err := contacts.NewEngine(cfg, logger, nil)
	if err != nil {
		logger.Error("failed to initialize contact engine", "error", err)
		os.Exit(1)
	}

	result, err := engine.Run(ctx, inputs)
	if err != nil {
		logger.Error("contact_discovery_failed", "error", err)
		os.Exit(1)
	}

	// ── Outputs ───────────────────────────────────────────────────────────────
	if err := os.MkdirAll(*stateDirFlag, 0755); err != nil {
		logger.Error("failed to create state dir", "error", err)
		os.Exit(1)
	}
	if err := contacts.Save(*outFlag, result); err != nil {
		logger.Error("failed to save contacts", "path", *outFlag, "error", err)
		os.Exit(1)
	}
	logger.Info("contacts_saved", "path", *outFlag)

	nodes, rels := contacts.ApplyToGraph(g, result, cfg.ModelName)
	contacts.StampMetadata(g, cfg.ModelName)
	outBytes, _ := json.MarshalIndent(g, "", "  ")
	if err := os.WriteFile(*outGraphFlag, outBytes, 0644); err != nil {
		logger.Error("failed to write contacts graph", "path", *outGraphFlag, "error", err)
		os.Exit(1)
	}
	logger.Info("graph_overlay_saved", "path", *outGraphFlag, "nodes_added", nodes, "rels_added", rels)

	printSummary(result, *outFlag)
}

func printSummary(result *contacts.Result, outputPath string) {
	m := result.Metrics
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n  Contact Discovery Summary\n%s\n\n", div, div)
	fmt.Printf("  Companies In:             %d\n", m.CompaniesIn)
	fmt.Printf("  Served from Memory:       %d\n", m.MemoryHits)
	fmt.Printf("  Processed this Run:       %d\n", m.Processed)
	fmt.Printf("  Pages Fetched:            %d\n", m.PagesFetched)
	fmt.Printf("  LLM Calls:                %d\n", m.LLMCalls)
	fmt.Printf("\n  Contacts Verified:        %d\n", m.ContactsFound)
	fmt.Printf("  Contacts Rejected:        %d  (failed evidence verification)\n", m.ContactsRejected)
	fmt.Printf("  Companies w/o Contacts:   %d\n", m.CompaniesNoResult)
	fmt.Printf("  Errored:                  %d\n", m.Errored)

	shown := 0
	for _, cc := range result.Companies {
		for _, c := range cc.Contacts {
			if shown == 0 {
				fmt.Printf("\n  Top Contacts:\n")
			}
			if shown >= 10 {
				break
			}
			fmt.Printf("    %-24s %-28s %-15s conf %d  (%s)\n",
				truncate(c.Name, 24), truncate(c.Role, 28), c.Influence, c.Confidence, truncate(cc.CompanyName, 24))
			shown++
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
