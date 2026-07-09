// Command pipeline runs the streaming GTM pipeline: the Discovery engine crawls
// planner queries and emits batches of companies, while the orchestrator
// concurrently enriches, qualifies, discovers contacts for, and persists each
// batch — emitting qualified leads to the console the instant they are ready.
//
// Unlike cmd/discovery (which finishes the whole crawl before any downstream
// stage runs), this command demonstrates the producer/consumer pipeline: the
// qualified-lead count rises while Discovery is still crawling.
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
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/contacts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/enrichment"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/session"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/safety"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
	"github.com/rakshityadav1868/ai-lead-generation/internal/pipeline"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
)

func main() {
	loadEnv(".env")

	var (
		inputFlag     = flag.String("graph", "", "Path to input Market Knowledge Graph (optional)")
		planFlag      = flag.String("plan", "lead-search-plan.json", "Path to input LeadSearchPlan JSON")
		strategyFlag  = flag.String("strategy", "", "Optional PlannerStrategy JSON (supplies business description + ICP for qualification and contact targeting)")
		providerFlag  = flag.String("provider", "gemini", "LLM provider: gemini | deepseek | openrouter")
		modelFlag     = flag.String("model", "gemini-2.5-flash", "LLM model name")
		outputFlag    = flag.String("output", "pipeline-graph.json", "Path to write the final merged Knowledge Graph")
		batchSizeFlag = flag.Int("batch-size", discovery.DefaultDiscoveryBatchSize, "Companies per discovery batch")
		logLevel      = flag.String("log-level", "info", "Log level: debug | info | warn | error")
		headlessFlag  = flag.Bool("headless", false, "Run the browser in headless mode")
		browserFlag   = flag.String("browser", "chrome", "Browser engine: chrome | firefox")
		profileFlag   = flag.String("chrome-profile", "", "Path to Chrome profile directory")
		firefoxProf   = flag.String("firefox-profile", "", "Persistent Firefox profile directory")
		debugBrowser  = flag.Bool("debug-browser", false, "Enable browser debugging mode")
		maxCompFlag   = flag.Int("max-companies", 2000, "Max candidate companies to select")
		collectWorkersFlag = flag.Int("collect-workers", 1, "Number of concurrent browser tabs for profile collection")
		safetyProfileFlag  = flag.String("safety-profile", "Balanced", "Safety profile: Safe | Balanced | Fast")
		safetyMaxSearchesFlag = flag.Int("safety-max-searches", 500, "Safety budget limit: max searches")
		safetyMaxProfileVisitsFlag = flag.Int("safety-max-profile-visits", 1000, "Safety budget limit: max profile visits")
		safetyRiskBudgetFlag = flag.Int("safety-risk-budget", 10000, "Safety budget limit: risk points budget")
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

	// --- Load inputs ---
	inputGraph := mustLoadGraph(logger, *inputFlag)
	leadPlan := mustLoadPlan(logger, *planFlag)
	strategy := loadStrategy(logger, *strategyFlag) // may be nil
	logger.Info("inputs_loaded", "queries", len(leadPlan.SearchQueries), "batch_size", *batchSizeFlag)

	// --- Browser + session ---
	b, err := launchBrowser(*browserFlag, *headlessFlag, *profileFlag, *firefoxProf)
	if err != nil {
		logger.Error("failed to launch browser", "error", err)
		os.Exit(1)
	}
	defer b.Close()

	sm := session.NewSessionManager(*profileFlag, *debugBrowser)
	if strings.ToLower(os.Getenv("MOCK_LINKEDIN")) != "true" {
		if err := sm.Validate(b); err != nil {
			logger.Error("linkedin_session_validation_failed", "error", err)
			os.Exit(1)
		}
		logger.Info("linkedin_session_validated")
	} else {
		logger.Info("mock_linkedin_mode_enabled")
	}

	// --- LLM provider ---
	provider, resolvedModel := buildProvider(logger, *providerFlag, *modelFlag)

	// --- Discovery engine (producer) ---
	discoCfg := discovery.DefaultConfig(provider)
	discoCfg.MaxCompanies = *maxCompFlag
	discoCfg.ModelName = resolvedModel
	discoCfg.DebugBrowser = *debugBrowser
	discoCfg.OutputGraphPath = *outputFlag
	discoCfg.CollectWorkers = *collectWorkersFlag
	discoCfg.BrowserEngine = *browserFlag
	discoCfg.Headless = *headlessFlag
	discoCfg.ChromeProfile = *profileFlag
	discoCfg.FirefoxProfile = *firefoxProf
	
	// Safety scheduler config
	discoCfg.Safety.Profile = safety.SafetyProfile(*safetyProfileFlag)
	discoCfg.Safety.MaxSearches = *safetyMaxSearchesFlag
	discoCfg.Safety.MaxProfileVisits = *safetyMaxProfileVisitsFlag
	discoCfg.Safety.RiskBudget = *safetyRiskBudgetFlag
	engine := discovery.NewEngine(discoCfg, b, logger, false)
	defer engine.Close()

	// --- Downstream engines (consumer stages) ---
	contactsCfg := contacts.DefaultConfig(provider)
	contactsCfg.ModelName = resolvedModel
	contactsCfg.Plan = strategy // contact targeting from the planner ICP (nil-safe)
	contactsEngine, err := contacts.NewEngine(contactsCfg, logger, nil)
	if err != nil {
		logger.Error("failed to init contacts engine", "error", err)
		os.Exit(1)
	}

	// People stage (deterministic, no LLM; HTTP sources immune to the LinkedIn
	// cooldown). Target roles come from the planner ICP (nil-safe).
	peopleCfg := people.DefaultConfig()
	peopleCfg.Roles = people.CompileRoles(strategy)
	peopleEngine, err := people.NewEngine(peopleCfg, logger)
	if err != nil {
		logger.Error("failed to init people engine", "error", err)
		os.Exit(1)
	}

	businessDesc, icp := businessContext(strategy, leadPlan)
	pl := pipeline.New(pipeline.Config{
		Enrichment:          enrichment.NewEnrichmentEngine(provider, 30*time.Second),
		People:              peopleEngine,
		Qualification:       qualification.New(provider),
		Contacts:            contactsEngine,
		BusinessDescription: businessDesc,
		ICP:                 icp,
		ModelName:           resolvedModel,
		OutputGraph:         graph.NewKnowledgeGraph(inputGraph.Metadata.RootURL),
		Logger:              logger,
	})

	// --- Emit sink: rising qualified-lead counter (stands in for the UI) ---
	var leadCount int64
	emit := func(lead pipeline.QualifiedLead) {
		n := atomic.AddInt64(&leadCount, 1)
		best := "-"
		if lead.BestContact != nil {
			best = lead.BestContact.Name
		}
		fmt.Printf("[%d leads ready] %-32s  overall=%3d (co=%d/ppl=%d)  people=%d  best=%q  decision=%s\n",
			n, truncate(lead.Company.Name, 32), lead.OverallScore, lead.CompanyScore, lead.PeopleScore,
			len(lead.People), truncate(best, 24), lead.Qualification.Decision)
	}

	// --- Run producer + consumer concurrently ---
	logger.Info("streaming_pipeline_starting", "provider", *providerFlag, "model", resolvedModel)
	start := time.Now()

	batchCh, errCh := engine.Stream(ctx, &leadPlan, &inputGraph, discovery.PipelineConfig{DiscoveryBatchSize: *batchSizeFlag})

	var wg sync.WaitGroup
	var outGraph *graph.KnowledgeGraph
	var consumeErr error
	wg.Add(1)
	go func() {
		defer wg.Done()
		outGraph, consumeErr = pl.Consume(ctx, batchCh, emit)
	}()

	if err := <-errCh; err != nil {
		logger.Error("discovery stream error", "error", err)
	}
	wg.Wait()
	if consumeErr != nil {
		logger.Error("pipeline consume error", "error", consumeErr)
	}

	// --- Persist final graph ---
	if outGraph != nil {
		if data, err := json.MarshalIndent(outGraph, "", "  "); err == nil {
			_ = os.WriteFile(*outputFlag, data, 0644)
		}
	}

	fmt.Printf("\n%s\nStreaming pipeline complete\n%s\n", strings.Repeat("─", 54), strings.Repeat("─", 54))
	fmt.Printf("  Qualified leads emitted: %d\n", atomic.LoadInt64(&leadCount))
	fmt.Printf("  Graph saved:             %s\n", *outputFlag)
	fmt.Printf("  Total duration:          %s\n", time.Since(start).Round(time.Millisecond))
}

// businessContext resolves the qualification inputs from the optional
// PlannerStrategy, degrading to the LeadSearchPlan goal when no strategy file is
// provided.
func businessContext(strategy *ltypes.PlannerStrategy, plan planner.LeadSearchPlan) (string, ltypes.CustomerUnderstanding) {
	if strategy != nil {
		bu := strategy.BusinessUnderstanding
		desc := strings.TrimSpace(strings.Join([]string{bu.Sells, bu.Problems, bu.WhyBuy}, " "))
		if desc != "" {
			return desc, strategy.CustomerUnderstanding
		}
	}
	desc := plan.Goal
	if desc == "" {
		desc = plan.BusinessName
	}
	return desc, ltypes.CustomerUnderstanding{}
}

func buildProvider(logger *slog.Logger, providerName, model string) (llm.Provider, string) {
	switch strings.ToLower(providerName) {
	case "gemini":
		return llm.NewGeminiProvider("", model), model
	case "deepseek", "openrouter":
		m := model
		if m == "gemini-2.5-flash" || m == "deepseek-chat" {
			m = "deepseek/deepseek-chat"
		}
		return llm.NewOpenRouterProvider("", m), m
	default:
		logger.Error("unsupported provider", "provider", providerName)
		os.Exit(1)
		return nil, ""
	}
}

func mustLoadGraph(logger *slog.Logger, path string) graph.KnowledgeGraph {
	var g graph.KnowledgeGraph
	if _, err := os.Stat(path); err != nil {
		logger.Info("no input market graph provided or found; starting with empty graph", "path", path)
		return g
	}
	data, err := os.ReadFile(path)
	if err != nil {
		logger.Error("failed to read market graph", "path", path, "error", err)
		os.Exit(1)
	}
	if err := json.Unmarshal(data, &g); err != nil {
		logger.Error("failed to parse market graph", "error", err)
		os.Exit(1)
	}
	return g
}

func mustLoadPlan(logger *slog.Logger, path string) planner.LeadSearchPlan {
	data, err := os.ReadFile(path)
	if err != nil {
		logger.Error("failed to read lead search plan", "path", path, "error", err)
		os.Exit(1)
	}
	var p planner.LeadSearchPlan
	if err := json.Unmarshal(data, &p); err != nil {
		logger.Error("failed to parse lead search plan", "error", err)
		os.Exit(1)
	}
	return p
}

func loadStrategy(logger *slog.Logger, path string) *ltypes.PlannerStrategy {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		logger.Warn("failed to read planner strategy; qualification will degrade", "path", path, "error", err)
		return nil
	}
	var s ltypes.PlannerStrategy
	if err := json.Unmarshal(data, &s); err != nil {
		logger.Warn("failed to parse planner strategy; qualification will degrade", "error", err)
		return nil
	}
	return &s
}

func launchBrowser(engine string, headless bool, chromeProfile, firefoxProfile string) (browser.Browser, error) {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case "firefox":
		return browser.NewFirefoxBrowser(headless, os.Getenv("LINKEDIN_LI_AT"), firefoxProfile)
	case "chrome", "":
		return browser.NewChromedpBrowser(headless, chromeProfile)
	default:
		return nil, fmt.Errorf("unsupported browser engine %q (use chrome | firefox)", engine)
	}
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
