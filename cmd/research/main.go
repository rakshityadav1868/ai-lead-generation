package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/intake"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/pipeline"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/report"
)

func main() {
	loadEnv(".env")

	var (
		discoveryFlag = flag.String("discovery-graph", "discovery-graph.json", "Path to input Discovery Knowledge Graph")
		plannerFlag   = flag.String("planner", ".discovery/planner.json", "Path to the SDR Planner strategy (the ICP, read-only)")
		stateFlag     = flag.String("discovery-state", ".discovery/discovery_state.json", "Path to Discovery incremental state (optional)")
		businessFlag  = flag.String("business-graph", "", "Path to Business Knowledge Graph (optional)")
		marketFlag    = flag.String("market-graph", "", "Path to Market Knowledge Graph (optional)")
		outputFlag    = flag.String("output", "research-graph.json", "Path to write the Research Knowledge Graph")
		stateDirFlag  = flag.String("state-dir", ".research", "Research memory / checkpoint directory")

		providerFlag = flag.String("provider", "gemini", "LLM provider: gemini | deepseek | openrouter")
		modelFlag    = flag.String("model", "gemini-2.5-flash", "LLM model name")
		logLevel     = flag.String("log-level", "info", "Log level: debug | info | warn | error")

		admitFlag      = flag.String("admit", "HOT_LEAD,QUALIFIED,LOW_PRIORITY", "Discovery decisions admitted for research (csv)")
		strictnessFlag = flag.String("strictness", "normal", "Coverage strictness: normal | high")
		workersFlag    = flag.Int("workers", 5, "Concurrent company workers")
		maxPagesFlag   = flag.Int("max-pages", 12, "Max page fetches per company")
		maxTasksFlag   = flag.Int("max-tasks", 8, "Max planned tasks per company")
		maxLLMFlag     = flag.Int("max-llm-calls", 300, "Hard per-run LLM call ceiling")
		maxRuntimeFlag = flag.Duration("max-runtime", 30*time.Minute, "Maximum runtime for the research run")
		forceFlag      = flag.Bool("force", false, "Ignore research memory freshness and re-research everything admitted")
		verboseFlag    = flag.Bool("verbose", false, "Print every rejected company with reasons")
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
	logger.Info("loading_discovery_graph", "path", *discoveryFlag)
	discoveryGraph, err := intake.LoadGraph(*discoveryFlag)
	if err != nil {
		logger.Error("failed to read discovery graph", "path", *discoveryFlag, "error", err)
		os.Exit(1)
	}

	logger.Info("loading_planner_strategy", "path", *plannerFlag)
	plan, err := intake.LoadPlannerStrategy(*plannerFlag)
	if err != nil {
		logger.Error("failed to read planner strategy (the ICP)", "path", *plannerFlag, "error", err)
		os.Exit(1)
	}

	marketGraph := loadOptionalGraph(logger, "market", *marketFlag)
	businessGraph := loadOptionalGraph(logger, "business", *businessFlag)

	// ── Provider ──────────────────────────────────────────────────────────────
	var provider llm.Provider
	resolvedModel := *modelFlag
	switch strings.ToLower(*providerFlag) {
	case "gemini":
		provider = llm.NewGeminiProvider("", *modelFlag)
	case "deepseek", "openrouter":
		modelName := *modelFlag
		if modelName == "gemini-2.5-flash" || modelName == "deepseek-chat" {
			modelName = "deepseek/deepseek-chat"
		}
		resolvedModel = modelName
		provider = llm.NewOpenRouterProvider("", modelName)
	default:
		logger.Error("unsupported provider", "provider", *providerFlag)
		os.Exit(1)
	}

	// ── Config ────────────────────────────────────────────────────────────────
	cfg := research.DefaultConfig(provider)
	cfg.ModelName = resolvedModel
	cfg.DiscoveryGraphPath = *discoveryFlag
	cfg.PlannerPath = *plannerFlag
	cfg.OutputGraphPath = *outputFlag
	cfg.StateDir = *stateDirFlag
	cfg.AdmitDecisions = splitCSV(*admitFlag)
	cfg.CompanyWorkers = *workersFlag
	cfg.MaxPagesPerCompany = *maxPagesFlag
	cfg.MaxTasksPerCompany = *maxTasksFlag
	cfg.MaxLLMCalls = *maxLLMFlag
	cfg.MaxRuntime = *maxRuntimeFlag
	cfg.Force = *forceFlag
	if strings.EqualFold(*strictnessFlag, "high") {
		cfg.Strictness = research.StrictnessHigh
	}

	// ── Intake & admission ────────────────────────────────────────────────────
	dossiers := intake.BuildDossiers(discoveryGraph, *stateFlag)
	admitted, decisions := intake.AdmitWithReasons(dossiers, cfg.AdmitDecisions)

	logger.Info("intake_complete", "candidates", len(dossiers), "admitted", len(admitted))

	// Persist intake.json regardless of outcome.
	intakePath := filepath.Join(*stateDirFlag, "intake.json")
	if err := intake.SaveIntakeReport(intakePath, decisions); err != nil {
		logger.Warn("intake_report_save_failed", "error", err)
	} else {
		logger.Info("intake_report_saved", "path", intakePath)
	}

	// ── Verbose rejection listing ─────────────────────────────────────────────
	if *verboseFlag {
		printVerboseRejections(decisions)
	}

	// ── Hard error when nothing was admitted ─────────────────────────────────
	if len(admitted) == 0 {
		printAdmissionError(len(dossiers), intakePath, intake.MostCommonRejection(decisions), decisions)
		os.Exit(1)
	}

	// ── Run ───────────────────────────────────────────────────────────────────
	engine, _, err := pipeline.New(cfg, logger)
	if err != nil {
		logger.Error("failed to initialize research pipeline", "error", err)
		os.Exit(1)
	}

	logger.Info("research_engine_starting", "provider", *providerFlag, "model", resolvedModel)
	result, err := engine.Run(ctx, research.Inputs{
		DiscoveryGraph: discoveryGraph,
		Plan:           plan,
		MarketGraph:    marketGraph,
		BusinessGraph:  businessGraph,
		Dossiers:       admitted,
	})
	if err != nil {
		logger.Error("research_engine_failed", "error", err)
		os.Exit(1)
	}

	// ── Output ────────────────────────────────────────────────────────────────
	report.StampMetadata(result.Graph, cfg.ModelName)
	outBytes, err := json.MarshalIndent(result.Graph, "", "  ")
	if err != nil {
		logger.Error("failed to marshal research graph", "error", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outputFlag, outBytes, 0644); err != nil {
		logger.Error("failed to write research graph", "path", *outputFlag, "error", err)
		os.Exit(1)
	}
	logger.Info("research_graph_saved", "path", *outputFlag)

	printSummary(result, len(dossiers), decisions, *outputFlag, *stateDirFlag)
}

// ── Admission printing helpers ────────────────────────────────────────────────

// printVerboseRejections prints each rejected candidate with its reasons.
func printVerboseRejections(decisions []intake.AdmissionDecision) {
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n  Rejected Candidates\n%s\n", div, div)
	anyRejected := false
	for _, d := range decisions {
		if d.Admitted {
			continue
		}
		anyRejected = true
		fmt.Printf("\n✗ %s\n", d.CandidateName)
		fmt.Printf("  Stage:  %s\n", d.Stage)
		for i, r := range d.Reasons {
			if i == 0 {
				fmt.Printf("  Reason: %s\n", r)
			} else {
				fmt.Printf("          %s\n", r)
			}
		}
		if len(d.Missing) > 0 {
			fmt.Printf("  Missing: %s\n", strings.Join(d.Missing, ", "))
		}
	}
	if !anyRejected {
		fmt.Println("\n  (no rejections)")
	}
	fmt.Printf("\n%s\n", div)
}

// printAdmissionError prints a hard-stop error when admitted=0 and exits.
func printAdmissionError(total int, intakePath, mostCommon string, decisions []intake.AdmissionDecision) {
	div := "══════════════════════════════════════════════════════"
	fmt.Fprintf(os.Stderr, "\n%s\n  ERROR: Research aborted — 0 candidates admitted\n%s\n\n", div, div)
	fmt.Fprintf(os.Stderr, "  Candidates loaded: %d\n", total)
	fmt.Fprintf(os.Stderr, "  Admitted:          0\n\n")
	fmt.Fprintf(os.Stderr, "  Most common rejection: %s\n\n", mostCommon)
	fmt.Fprintf(os.Stderr, "  Rejection breakdown:\n")
	stats := intake.RejectionStats(decisions)
	// Sort for deterministic output.
	keys := make([]string, 0, len(stats))
	for k := range stats {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(os.Stderr, "    %-30s %d\n", k+":", stats[k])
	}
	fmt.Fprintf(os.Stderr, "\n  Full decision log: %s\n", intakePath)
	fmt.Fprintf(os.Stderr, "\n  Hint: run with --verbose to see every rejected company.\n")
	fmt.Fprintf(os.Stderr, "%s\n\n", div)
}

func loadOptionalGraph(logger *slog.Logger, name, path string) *graph.KnowledgeGraph {
	if path == "" {
		return nil
	}
	g, err := intake.LoadGraph(path)
	if err != nil {
		logger.Warn("failed to read optional graph — continuing without it", "graph", name, "path", path, "error", err)
		return nil
	}
	logger.Info(name+"_graph_loaded", "nodes", len(g.Nodes), "relationships", len(g.Relationships))
	return g
}

// printSummary renders the full post-run summary including intake breakdown.
func printSummary(result *research.Result, totalCandidates int, decisions []intake.AdmissionDecision, outputPath, stateDir string) {
	m := result.Metrics
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n  Research Summary\n%s\n\n", div, div)

	// ── Intake section ────────────────────────────────────────────────────────
	admittedCount := 0
	for _, d := range decisions {
		if d.Admitted {
			admittedCount++
		}
	}
	rejectedCount := totalCandidates - admittedCount

	fmt.Printf("  Candidates:               %d\n", totalCandidates)
	fmt.Printf("  Admitted:                 %d\n", admittedCount)
	fmt.Printf("  Rejected at Intake:       %d\n", rejectedCount)

	if rejectedCount > 0 {
		fmt.Printf("\n  Rejection Breakdown (intake):\n")
		stats := intake.RejectionStats(decisions)
		// Print primary reasons first, then sub-buckets.
		keys := make([]string, 0, len(stats))
		for k := range stats {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !strings.HasPrefix(k, "Missing:") {
				fmt.Printf("    %-32s %d\n", k+":", stats[k])
			}
		}
		fmt.Printf("  Missing Fields (counts):\n")
		hasMissing := false
		for _, k := range keys {
			if strings.HasPrefix(k, "Missing:") {
				fmt.Printf("    %-32s %d\n", k+":", stats[k])
				hasMissing = true
			}
		}
		if !hasMissing {
			fmt.Printf("    (none)\n")
		}
	}

	// ── Research verdicts ─────────────────────────────────────────────────────
	fmt.Printf("\n  Served from Memory:       %d\n", m.MemoryHits)
	fmt.Printf("  Researched this Run:      %d\n", m.Researched)
	fmt.Printf("\n  Verdicts:\n")
	fmt.Printf("    APPROVED:               %d\n", m.Approved)
	fmt.Printf("    REJECTED:               %d\n", m.Rejected)
	fmt.Printf("    INSUFFICIENT_EVIDENCE:  %d\n", m.Insufficient)
	fmt.Printf("    ERRORED:                %d\n", m.Errored)
	if len(m.RejectedByStage) > 0 {
		fmt.Printf("\n  Rejection Funnel (post-intake, by stage):\n")
		for stage, count := range m.RejectedByStage {
			fmt.Printf("    %-28s %d\n", stage+":", count)
		}
	}
	fmt.Printf("\n  Tasks Planned:            %d\n", m.TasksPlanned)
	fmt.Printf("  Tasks Executed:           %d\n", m.TasksExecuted)
	fmt.Printf("  Reflection Rounds:        %d\n", m.ReflectionRounds)
	fmt.Printf("  Evidence Gathered:        %d\n", m.EvidenceGathered)
	fmt.Printf("  Evidence Cache Hits:      %d\n", m.EvidenceCacheHits)
	fmt.Printf("\n  LLM Calls:                %d\n", m.LLMCalls)
	fmt.Printf("  RuleSet From Cache:       %v\n", m.RuleSetFromCache)
	fmt.Printf("  Estimated LLM Cost:       $%.4f\n", m.LLMEstimatedCost)
	fmt.Printf("\n  ICP Hash:                 %s\n", shortHash(result.ICPHash))
	fmt.Printf("  Intake Log:               %s\n", filepath.Join(stateDir, "intake.json"))
	fmt.Printf("  Reports Directory:        %s/reports\n", stateDir)
	fmt.Printf("  Graph Saved:              %s\n", outputPath)
	fmt.Printf("  Total Duration:           %s\n", m.TotalDuration.Round(time.Millisecond))
	fmt.Printf("%s\n", div)
}

func shortHash(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

func splitCSV(s string) []string {
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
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
