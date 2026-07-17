// Command outreach runs the Outreach Engine: it drafts evidence-grounded
// outreach for research-approved companies and their verified contacts, and
// manages the human approval workflow. Drafts are never sent - approval is a
// human action and sending is out of scope by design.
//
// Modes:
//
//	outreach                       generate drafts (default)
//	outreach -list                 list stored drafts and their status
//	outreach -approve <draft-id>   approve a pending draft
//	outreach -reject  <draft-id>   reject a pending draft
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
	"github.com/rakshityadav1868/ai-lead-generation/internal/outreach"
	"github.com/rakshityadav1868/ai-lead-generation/internal/qualify"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/intake"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	loadEnv(".env")

	var (
		contactsFlag = flag.String("contacts", ".contacts/contacts.json", "Path to the contact discovery output")
		reportsFlag  = flag.String("reports", ".research/reports", "Directory of persisted research reports")
		plannerFlag  = flag.String("planner", ".discovery/planner.json", "Path to the SDR Planner strategy (vendor summary, read-only)")
		graphFlag    = flag.String("graph", "contacts-graph.json", "Path to the contacts knowledge graph (overlay target, optional)")
		outGraphFlag = flag.String("output-graph", "outreach-graph.json", "Path to write the graph with the outreach overlay")
		outFlag      = flag.String("output", ".outreach/outreach.json", "Path to write the outreach run result")
		stateDirFlag = flag.String("state-dir", ".outreach", "Outreach draft store directory")

		providerFlag = flag.String("provider", "gemini", "LLM provider: gemini | deepseek | openrouter")
		modelFlag    = flag.String("model", "gemini-2.5-flash", "LLM model name")
		logLevel     = flag.String("log-level", "info", "Log level: debug | info | warn | error")

		workersFlag    = flag.Int("workers", 3, "Concurrent generation workers")
		maxLLMFlag     = flag.Int("max-llm-calls", 40, "Hard per-run LLM call ceiling")
		perCompanyFlag = flag.Int("contacts-per-company", 3, "Top contacts drafted per company")
		forceFlag      = flag.Bool("force", false, "Regenerate drafts even when they already exist")

		listFlag    = flag.Bool("list", false, "List stored drafts and exit")
		approveFlag = flag.String("approve", "", "Approve a pending draft by ID and exit")
		rejectFlag  = flag.String("reject", "", "Reject a pending draft by ID and exit")
		noteFlag    = flag.String("note", "", "Review note recorded with -approve / -reject")

		campaignFlag = flag.String("campaign", "campaign-config.json", "Path to CampaignConfig JSON (resolves the campaign for database persistence)")
	)
	flag.Parse()

	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	// ── Review / list modes need no LLM provider ─────────────────────────────
	if *listFlag || *approveFlag != "" || *rejectFlag != "" {
		store, err := outreach.NewStore(*stateDirFlag)
		if err != nil {
			logger.Error("failed to open draft store", "error", err)
			os.Exit(1)
		}
		switch {
		case *listFlag:
			listDrafts(store)
		case *approveFlag != "":
			review(store, *approveFlag, true, *noteFlag, logger)
		case *rejectFlag != "":
			review(store, *rejectFlag, false, *noteFlag, logger)
		}
		return
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// ── Inputs ────────────────────────────────────────────────────────────────
	contactsData, err := os.ReadFile(*contactsFlag)
	if err != nil {
		logger.Error("failed to read contacts - run cmd/contacts first", "path", *contactsFlag, "error", err)
		os.Exit(1)
	}
	var contactsResult contacts.Result
	if err := json.Unmarshal(contactsData, &contactsResult); err != nil {
		logger.Error("failed to parse contacts", "path", *contactsFlag, "error", err)
		os.Exit(1)
	}

	reports, err := qualify.LoadReports(*reportsFlag)
	if err != nil {
		logger.Error("failed to load research reports", "dir", *reportsFlag, "error", err)
		os.Exit(1)
	}

	vendorSummary := ""
	if plan, err := intake.LoadPlannerStrategy(*plannerFlag); err == nil {
		vendorSummary = plan.VendorSummary
	} else {
		logger.Warn("planner strategy unavailable - drafts get no vendor summary", "path", *plannerFlag, "error", err)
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
	cfg := outreach.DefaultConfig(provider)
	cfg.ModelName = *modelFlag
	cfg.StateDir = *stateDirFlag
	cfg.Workers = *workersFlag
	cfg.MaxLLMCalls = *maxLLMFlag
	cfg.ContactsPerCompany = *perCompanyFlag
	cfg.Force = *forceFlag
	cfg.VendorSummary = vendorSummary

	pairs, planRejections := outreach.PlanPairs(reports, &contactsResult, cfg.ContactsPerCompany)
	logger.Info("outreach_starting", "pairs", len(pairs), "plan_rejections", len(planRejections))
	if len(pairs) == 0 {
		fmt.Println("\nNo (approved company, verified contact) pairs available. Nothing to draft.")
		for _, r := range planRejections {
			fmt.Printf("  - %s: %s\n", r.CompanyID, r.Reason)
		}
		return
	}

	engine, err := outreach.NewEngine(cfg, logger)
	if err != nil {
		logger.Error("failed to initialize outreach engine", "error", err)
		os.Exit(1)
	}

	result, err := engine.Run(ctx, pairs, planRejections)
	if err != nil {
		logger.Error("outreach_failed", "error", err)
		os.Exit(1)
	}

	// ── Outputs ───────────────────────────────────────────────────────────────
	if err := outreach.Save(*outFlag, result); err != nil {
		logger.Error("failed to save outreach result", "path", *outFlag, "error", err)
		os.Exit(1)
	}
	logger.Info("outreach_saved", "path", *outFlag)

	// ── Persist to PostgreSQL (single source of truth) ────────────────────────
	persistCtx, cancelPersist := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelPersist()
	attempted, err := store.WithStore(persistCtx, func(st *store.Store) error {
		campaignID, err := st.EnsureCampaignFromFile(persistCtx, *campaignFlag)
		if err != nil {
			return err
		}
		n, err := st.SaveOutreachResult(persistCtx, campaignID, result)
		if err != nil {
			return err
		}
		if err := st.RefreshAgentStats(persistCtx, campaignID, ""); err != nil {
			return err
		}
		logger.Info("outreach_persisted_to_database", "campaign", campaignID, "drafts", n)
		return nil
	})
	if err != nil {
		logger.Error("failed to persist outreach drafts to database", "error", err)
	} else if !attempted {
		logger.Warn("DATABASE_URL not set - outreach drafts saved to JSON only")
	}

	if g, err := intake.LoadGraph(*graphFlag); err == nil {
		nodes, rels := outreach.ApplyToGraph(g, result, cfg.ModelName)
		outreach.StampMetadata(g, cfg.ModelName)
		outBytes, _ := json.MarshalIndent(g, "", "  ")
		if err := os.WriteFile(*outGraphFlag, outBytes, 0644); err != nil {
			logger.Error("failed to write outreach graph", "path", *outGraphFlag, "error", err)
		} else {
			logger.Info("graph_overlay_saved", "path", *outGraphFlag, "nodes_added", nodes, "rels_added", rels)
		}
	} else {
		logger.Warn("knowledge graph not found - skipping overlay", "path", *graphFlag)
	}

	printSummary(result, *outFlag, *stateDirFlag)
}

func listDrafts(store *outreach.Store) {
	drafts, err := store.List()
	if err != nil {
		fmt.Fprintf(os.Stderr, "failed to list drafts: %v\n", err)
		os.Exit(1)
	}
	if len(drafts) == 0 {
		fmt.Println("No drafts stored.")
		return
	}
	fmt.Printf("\n%-52s %-24s %-18s %s\n", "DRAFT ID", "CONTACT", "STATUS", "SUBJECT")
	for _, d := range drafts {
		fmt.Printf("%-52s %-24s %-18s %s\n",
			truncate(d.ID, 52), truncate(d.ContactName, 24), d.Status, truncate(d.ColdEmail.Subject, 48))
	}
}

func review(store *outreach.Store, id string, approve bool, note string, logger *slog.Logger) {
	d, err := store.Review(id, approve, note)
	if err != nil {
		logger.Error("review_failed", "draft", id, "error", err)
		os.Exit(1)
	}
	fmt.Printf("Draft %s → %s (note: %q)\n", d.ID, d.Status, note)
}

func printSummary(result *outreach.Result, outputPath, stateDir string) {
	m := result.Metrics
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n  Outreach Summary\n%s\n\n", div, div)
	fmt.Printf("  Companies In:             %d\n", m.CompaniesIn)
	fmt.Printf("  Pairs Planned:            %d\n", m.PairsPlanned)
	fmt.Printf("  Already Drafted:          %d\n", m.AlreadyDrafted)
	fmt.Printf("  LLM Calls:                %d\n", m.LLMCalls)
	fmt.Printf("\n  Drafts Generated:         %d  (all pending_approval)\n", m.DraftsGenerated)
	fmt.Printf("  Drafts Rejected:          %d  (failed citation verification)\n", m.DraftsRejected)
	fmt.Printf("  Errored:                  %d\n", m.Errored)

	if len(result.Drafts) > 0 {
		fmt.Printf("\n  Drafts:\n")
		max := len(result.Drafts)
		if max > 10 {
			max = 10
		}
		for _, d := range result.Drafts[:max] {
			fmt.Printf("    %-24s %-28s [%s]\n", truncate(d.ContactName, 24), truncate(d.CompanyName, 28), d.Status)
		}
	}

	fmt.Printf("\n  Output:                   %s\n", outputPath)
	fmt.Printf("  Draft Store:              %s/drafts\n", stateDir)
	fmt.Printf("  Review:                   go run ./cmd/outreach -list | -approve <id> | -reject <id>\n")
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
