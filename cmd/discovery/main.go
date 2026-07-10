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
	"strings"
	"syscall"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/session"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/safety"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	loadEnv(".env")

	// --- Flags ---
	var (
		inputFlag          = flag.String("graph", "", "Path to input Knowledge Graph (optional)")
		planFlag           = flag.String("plan", "lead-search-plan.json", "Path to input LeadSearchPlan JSON")
		campaignFlag       = flag.String("campaign", "campaign-config.json", "Path to CampaignConfig JSON (resolves the campaign for database persistence)")
		providerFlag       = flag.String("provider", "gemini", "LLM provider: gemini | deepseek")
		modelFlag          = flag.String("model", "gemini-2.5-flash", "LLM model name")
		outputFlag         = flag.String("output", "discovery-graph.json", "Path to write Discovery Knowledge Graph")
		maxCompFlag        = flag.Int("max-companies", 2000, "Max candidate companies to select (recall-first; Research filters for precision)")
		logLevel           = flag.String("log-level", "info", "Log level: debug | info | warn | error")
		resumeFlag         = flag.Bool("resume", false, "Resume execution from the latest checkpoint under .discovery/")
		safetyProfileFlag  = flag.String("safety-profile", "Balanced", "Safety profile: Safe | Balanced | Fast")
		safetyMaxSearchesFlag = flag.Int("safety-max-searches", 500, "Safety budget limit: max searches")
		safetyMaxProfileVisitsFlag = flag.Int("safety-max-profile-visits", 1000, "Safety budget limit: max profile visits")
		safetyRiskBudgetFlag = flag.Int("safety-risk-budget", 10000, "Safety budget limit: risk points budget")
		profileFlag        = flag.String("chrome-profile", "", "Path to Chrome profile directory (e.g. $HOME/Library/Application Support/Google/Chrome/Profile 2)")
		browserFlag        = flag.String("browser", "chrome", "Browser engine: chrome | firefox (firefox uses Firefox Developer Edition via geckodriver)")
		firefoxProfileFlag = flag.String("firefox-profile", "", "Persistent Firefox profile directory (default: ~/.ai-lead-generation/firefox-profile)")
		debugBrowserFlag   = flag.Bool("debug-browser", false, "Enable browser debugging mode dumping page HTML")
		headlessFlag       = flag.Bool("headless", false, "Run the browser in headless mode (default: false — recommended)")
		debugSessionFlag   = flag.Bool("debug-session", false, "Print browser session debug diagnostics and exit without running GTM discovery")
		workersFlag        = flag.Int("workers", 10, "Legacy worker hint (retained; tab pool now autoscales, see -min-tabs/-max-tabs)")
		collectWorkersFlag = flag.Int("collect-workers", 1, "Number of concurrent browser tabs for profile collection")

		// Browser parallelism / autoscaling flags
		minTabsFlag        = flag.Int("min-tabs", 2, "Minimum concurrent browser tabs when there is work")
		maxTabsFlag        = flag.Int("max-tabs", 4, "Maximum concurrent browser tabs (autoscaling ceiling; raise toward 64-100 for aggressive recall)")
		maxConcurrentFlag  = flag.Int("max-concurrent-requests", 100, "Hard cap on total concurrent browser tabs (rate-limit guard)")
		searchTabShareFlag = flag.Float64("search-tab-share", 0.4, "Fraction of tabs devoted to search; the rest collect (collection is the bottleneck)")
		tabsPerQueryFlag   = flag.Float64("tabs-per-query", 0.5, "Desired total tabs per pending search query (autoscaling slope)")

		// Adaptive flags
		adaptiveFlag    = flag.Bool("adaptive", true, "Enable Adaptive Discovery Engine")
		maxAdaptiveFlag = flag.Int("max-adaptive-iter", 4, "Max iterations for Adaptive Discovery")
		minNewCompFlag  = flag.Int("min-new-companies", 15, "Minimum new companies required to continue adaptive discovery")
		maxQueriesFlag  = flag.Int("max-queries", 250, "Maximum cumulative queries allowed across iterations")
		maxPagesFlag    = flag.Int("max-pages", 600, "GLOBAL page budget across all queries in a pass (primary recall lever)")
		maxRuntimeFlag  = flag.Duration("max-runtime", 20*time.Minute, "Maximum runtime allowed for adaptive discovery")

		// Better Search Coverage Engine flags
		maxDupRateFlag       = flag.Float64("max-dup-rate", 0.70, "Maximum duplicate rate allowed before stopping query search early")
		maxEmptyPagesFlag    = flag.Int("max-empty-pages", 3, "Maximum consecutive pages with zero new results allowed before stopping early")
		minCompPerPageFlag   = flag.Float64("min-comp-per-page", 1.0, "Minimum companies per page required for query efficiency threshold")
		maxPagesPerQueryFlag = flag.Int("max-pages-per-query", 10, "Maximum pages crawled per query")
		minPagesPerQueryFlag = flag.Int("min-pages-per-query", 1, "Minimum pages crawled per query")
		budgetStrategyFlag   = flag.String("budget-strategy", "coverage-first", "Budget allocation strategy: balanced | aggressive | coverage-first")

		// Incremental Discovery flags
		incrementalFlag     = flag.Bool("incremental", true, "Enable Incremental Discovery Engine")
		staleAfterFlag      = flag.Duration("stale-after", 30*24*time.Hour, "Time duration after which an unseen company is marked stale")
		fingerprintStrategy = flag.String("fingerprint-strategy", "default", "Algorithm strategy to generate company fingerprints")
		updateConfThreshold = flag.Int("update-confidence-threshold", 80, "Minimum confidence required to overwrite updated attributes")
		persistStateFlag    = flag.Bool("persist-state", true, "Whether to persist incremental discovery state to disk")
	)
	flag.Parse()

	// --- Logger ---
	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	if *debugSessionFlag {
		fmt.Println("Running Standalone Session Debug Tool...")
		// Explicitly launch the browser
		b, err := launchBrowser(*browserFlag, *headlessFlag, *profileFlag, *firefoxProfileFlag)
		if err != nil {
			fmt.Printf("Error: failed to launch browser: %v\n", err)
			os.Exit(1)
		}
		defer b.Close()

		// Get execution path
		execPath := os.Getenv("CHROME_PATH")
		if execPath == "" {
			execPath = "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
			if _, err := os.Stat(execPath); err != nil {
				execPath = "Google Chrome (auto-resolved)"
			}
		}

		var resolvedUserDataDir, resolvedProfileDir string
		if *profileFlag != "" {
			cleaned := filepath.Clean(*profileFlag)
			if strings.HasPrefix(cleaned, "~/") {
				home, _ := os.UserHomeDir()
				cleaned = filepath.Join(home, cleaned[2:])
			} else if strings.HasPrefix(cleaned, "~") {
				home, _ := os.UserHomeDir()
				cleaned = filepath.Join(home, cleaned[1:])
			}
			cleaned = filepath.Clean(cleaned)

			if strings.Contains(cleaned, "Library/Application Support/Google/Chrome") {
				resolvedUserDataDir = filepath.Dir(cleaned)
				resolvedProfileDir = filepath.Base(cleaned)
			} else {
				resolvedUserDataDir = cleaned
				resolvedProfileDir = "Default"
			}
		}

		// Navigate to feed
		_ = b.Navigate("https://www.linkedin.com/feed/")
		time.Sleep(3 * time.Second)

		currURL, _ := b.CurrentURL()
		var pageTitle string
		_ = b.Evaluate("document.title", &pageTitle)

		cookies, _ := b.Cookies()

		loggedIn := strings.Contains(currURL, "/feed") && !strings.Contains(currURL, "/login")

		fmt.Println()
		fmt.Println("========================================")
		fmt.Println("Standalone Session Debug Report:")
		fmt.Println("========================================")
		fmt.Printf("Executable Path:   %s\n", execPath)
		fmt.Printf("User Data Dir:     %s\n", resolvedUserDataDir)
		fmt.Printf("Profile Directory: %s\n", resolvedProfileDir)
		fmt.Printf("Current URL:       %s\n", currURL)
		fmt.Printf("Page Title:        %s\n", pageTitle)
		fmt.Printf("Cookies Count:     %d\n", len(cookies))
		fmt.Printf("Logged In:         %t\n", loggedIn)
		fmt.Println("========================================")
		os.Exit(0)
	}

	// --- Context + Signal Handling ---
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// --- Load Input Graph ---
	var inputGraph graph.KnowledgeGraph
	if *inputFlag != "" {
		if _, err := os.Stat(*inputFlag); err == nil {
			logger.Info("loading_market_graph", "path", *inputFlag)
			graphBytes, err := os.ReadFile(*inputFlag)
			if err == nil {
				if err := json.Unmarshal(graphBytes, &inputGraph); err != nil {
					logger.Warn("failed to parse market graph, starting with empty graph", "error", err)
				} else {
					logger.Info("market_graph_loaded",
						"nodes", len(inputGraph.Nodes),
						"relationships", len(inputGraph.Relationships),
					)
				}
			} else {
				logger.Warn("failed to read market graph, starting with empty graph", "path", *inputFlag, "error", err)
			}
		} else {
			logger.Info("no input market graph provided or found; starting with empty graph", "path", *inputFlag)
		}
	} else {
		logger.Info("starting discovery with empty graph")
	}



	// --- Load LeadSearchPlan ---
	logger.Info("loading_lead_search_plan", "path", *planFlag)
	planBytes, err := os.ReadFile(*planFlag)
	if err != nil {
		logger.Error("failed to read lead search plan", "path", *planFlag, "error", err)
		os.Exit(1)
	}

	var leadPlan planner.LeadSearchPlan
	if err := json.Unmarshal(planBytes, &leadPlan); err != nil {
		logger.Error("failed to parse lead search plan", "error", err)
		os.Exit(1)
	}
	logger.Info("lead_search_plan_loaded", "queries", len(leadPlan.SearchQueries))

	// --- Initialize Browser & Validate Session ---
	logger.Info("initializing_linkedin_browser_session", "browser", *browserFlag)
	b, err := launchBrowser(*browserFlag, *headlessFlag, *profileFlag, *firefoxProfileFlag)
	if err != nil {
		logger.Error("failed to launch browser", "browser", *browserFlag, "error", err)
		os.Exit(1)
	}
	defer b.Close()

	sm := session.NewSessionManager(*profileFlag, *debugBrowserFlag)
	// If in MOCK_LINKEDIN mode, bypass validation to avoid requiring a real account
	if strings.ToLower(os.Getenv("MOCK_LINKEDIN")) != "true" {
		if err := sm.Validate(b); err != nil {
			logger.Error("linkedin_session_validation_failed", "error", err)
			os.Exit(1)
		}
		logger.Info("linkedin_session_validated_successfully")
	} else {
		logger.Info("mock_linkedin_mode_enabled_skipping_session_validation")
	}

	// --- LLM Provider ---
	var provider llm.Provider
	resolvedModel := *modelFlag
	switch strings.ToLower(*providerFlag) {
	case "gemini":
		provider = llm.NewGeminiProvider("", *modelFlag)
	case "deepseek":
		modelName := *modelFlag
		if modelName == "gemini-2.5-flash" || modelName == "deepseek-chat" {
			modelName = "deepseek/deepseek-chat"
		}
		resolvedModel = modelName
		provider = llm.NewOpenRouterProvider("", modelName)
	case "openrouter":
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

	// --- Config ---
	cfg := discovery.DefaultConfig(provider)
	cfg.MaxCompanies = *maxCompFlag
	cfg.ModelName = resolvedModel
	cfg.DebugBrowser = *debugBrowserFlag
	cfg.WorkerCount = *workersFlag
	cfg.CollectWorkers = *collectWorkersFlag

	cfg.BrowserEngine = *browserFlag
	cfg.Headless = *headlessFlag
	cfg.ChromeProfile = *profileFlag
	cfg.FirefoxProfile = *firefoxProfileFlag

	cfg.Safety.Profile = safety.SafetyProfile(*safetyProfileFlag)
	cfg.Safety.MaxSearches = *safetyMaxSearchesFlag
	cfg.Safety.MaxProfileVisits = *safetyMaxProfileVisitsFlag
	cfg.Safety.RiskBudget = *safetyRiskBudgetFlag

	cfg.MinBrowserTabs = *minTabsFlag
	cfg.MaxBrowserTabs = *maxTabsFlag
	cfg.MaxConcurrentRequests = *maxConcurrentFlag
	cfg.SearchTabShare = *searchTabShareFlag
	cfg.TabsPerQuery = *tabsPerQueryFlag

	cfg.AdaptiveDiscoveryEnabled = *adaptiveFlag
	cfg.MaxAdaptiveIterations = *maxAdaptiveFlag
	cfg.MinimumNewCompanies = *minNewCompFlag
	cfg.MaximumQueries = *maxQueriesFlag
	cfg.MaximumPages = *maxPagesFlag
	cfg.MaximumRuntime = *maxRuntimeFlag

	cfg.MaximumDuplicateRate = *maxDupRateFlag
	cfg.MaximumEmptyPages = *maxEmptyPagesFlag
	cfg.MinimumCompaniesPerPage = *minCompPerPageFlag
	cfg.MaximumPagesPerQuery = *maxPagesPerQueryFlag
	cfg.MinimumPagesPerQuery = *minPagesPerQueryFlag
	cfg.SearchBudgetStrategy = *budgetStrategyFlag

	cfg.IncrementalDiscoveryEnabled = *incrementalFlag
	cfg.CompanyStaleAfter = *staleAfterFlag
	cfg.FingerprintStrategy = *fingerprintStrategy
	cfg.UpdateConfidenceThreshold = *updateConfThreshold
	cfg.PersistDiscoveryState = *persistStateFlag
	cfg.OutputGraphPath = *outputFlag

	// --- Run Engine ---
	logger.Info("discovery_engine_starting", "provider", *providerFlag, "model", resolvedModel)
	engine := discovery.NewEngine(cfg, b, logger, *resumeFlag)

	result, err := engine.Run(ctx, &leadPlan, &inputGraph)
	if err != nil {
		logger.Error("discovery_engine_failed", "error", err)
		os.Exit(1)
	}

	// --- Save Output Graph ---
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

	// --- Persist to PostgreSQL (single source of truth) ---
	persistCtx, cancelPersist := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelPersist()
	attempted, err := store.WithStore(persistCtx, func(st *store.Store) error {
		campaignID, err := st.EnsureCampaignFromFile(persistCtx, *campaignFlag)
		if err != nil {
			return err
		}
		n, err := st.SaveDiscoveryGraph(persistCtx, campaignID, result.Graph)
		if err != nil {
			return err
		}
		if err := st.RefreshAgentStats(persistCtx, campaignID, ""); err != nil {
			return err
		}
		logger.Info("discovery_persisted_to_database", "campaign", campaignID, "companies", n)
		return nil
	})
	if err != nil {
		logger.Error("failed to persist discovery results to database", "error", err)
	} else if !attempted {
		logger.Warn("DATABASE_URL not set — discovery results saved to JSON only")
	}

	// --- Print Summary ---
	printSummary(result, *outputFlag)
}

func printSummary(result *discovery.Result, outputPath string) {
	m := result.Metrics

	highConf := 0
	medConf := 0
	lowConf := 0

	if result.Graph != nil {
		for _, node := range result.Graph.Nodes {
			if node.Type == graph.NodeTypeCandidateCompany {
				var confScore int
				if scoreStr, ok := node.Properties["confidence_score"]; ok {
					_, _ = fmt.Sscanf(scoreStr, "%d", &confScore)
				}
				if confScore >= 85 {
					highConf++
				} else if confScore >= 60 {
					medConf++
				} else {
					lowConf++
				}
			}
		}
	}

	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n", div)
	fmt.Printf("  Discovery Summary\n")
	fmt.Printf("%s\n\n", div)

	fmt.Printf("  Planner Queries:          %d\n", m.PlannerQueries)
	fmt.Printf("  Expanded Queries:         %d\n", m.ExpandedQueries)
	fmt.Printf("  Removed Duplicates (QE):  %d\n", m.RemovedDuplicates)
	fmt.Printf("  Expansion Ratio:          %.2f\n", m.ExpansionRatio)
	fmt.Printf("  Unique Categories:        %d\n", m.UniqueDiscoveryCategories)
	fmt.Printf("  Coverage Diversity:       %.2f\n", m.CoverageDiversityScore)
	fmt.Printf("  Average Confidence:       %.1f%%\n", m.AverageConfidence)
	fmt.Printf("  LinkedIn Company Queries: %d\n", m.LinkedInCompanyQueries)
	fmt.Printf("  LinkedIn Post Queries:    %d\n", m.LinkedInPostQueries)
	fmt.Printf("  Companies Found:          %d\n", m.CompaniesFound)
	fmt.Printf("  Posts Found:              %d\n", m.PostsFound)
	fmt.Printf("  Pages Crawled:            %d\n", m.PagesCrawled)
	fmt.Printf("  Average Search Time:      %s\n", m.AverageSearchTime.Round(time.Millisecond))
	fmt.Printf("  Duplicate URLs Removed:   %d\n", m.DuplicateURLsRemoved)
	fmt.Printf("  Companies Collected:      %d\n", m.CompaniesCollected)
	fmt.Printf("  Posts Collected:          %d\n", m.PostsCollected)

	fmt.Printf("\n  Merged Companies:         %d\n", m.MergedCompanies)
	fmt.Printf("  Duplicate Companies:      %d\n", m.DuplicateCompanies)
	fmt.Printf("  Evidence Added:           %d\n", m.EvidenceAdded)
	fmt.Printf("  Average Evidence/Company: %.2f\n", m.AverageEvidencePerCompany)
	fmt.Printf("  Confidence Distribution:\n")
	fmt.Printf("    High (>=85):            %d\n", highConf)
	fmt.Printf("    Medium (60-84):         %d\n", medConf)
	fmt.Printf("    Low (<60):              %d\n", lowConf)

	if m.DiscoveryIterations > 0 {
		fmt.Printf("\n  Adaptive Discovery Summary:\n")
		fmt.Printf("    Iterations Run:         %d\n", m.DiscoveryIterations)
		fmt.Printf("    New Companies/Iter:     %v\n", m.NewCompaniesPerIteration)
		fmt.Printf("    Planner Efficiency:     %.2f (companies/query)\n", m.PlannerEfficiency)
		fmt.Printf("    Adaptive Queries Gen:   %d\n", m.AdaptiveQueriesGenerated)
		fmt.Printf("    Adaptive Companies Found: %d\n", m.AdaptiveCompaniesFound)
		fmt.Printf("    Adaptive Posts Found:    %d\n", m.AdaptivePostsFound)
	}

	fmt.Printf("\n  Search Coverage Summary:\n")
	fmt.Printf("    Queries Executed:       %d\n", m.SearchQueriesExecuted)
	fmt.Printf("    Pages Skipped:          %d\n", m.PagesSkipped)
	fmt.Printf("    Pages Saved:            %d\n", m.PagesSaved)
	fmt.Printf("    Avg Companies/Page:     %.2f\n", m.AverageCompaniesPerPage)
	fmt.Printf("    Duplicate Rate:         %.1f%%\n", m.DuplicateRate*100.0)
	fmt.Printf("    Coverage Efficiency:    %.2f new companies/page\n", m.CoverageEfficiency)
	fmt.Printf("    Search Budget Used:     %d pages\n", m.SearchBudgetUsed)
	fmt.Printf("    Search Budget Remaining: %d pages\n", m.SearchBudgetRemaining)

	fmt.Printf("\n  Incremental Discovery Summary:\n")
	fmt.Printf("    New Companies:          %d\n", m.NewCompanies)
	fmt.Printf("    Updated Companies:      %d\n", m.UpdatedCompanies)
	fmt.Printf("    Unchanged Companies:    %d\n", m.UnchangedCompanies)
	fmt.Printf("    Stale Companies:        %d\n", m.StaleCompanies)
	fmt.Printf("    Incremental Savings:    %.1f%%\n", m.IncrementalSavings*100.0)
	fmt.Printf("    Companies Skipped:      %d\n", m.CompaniesSkipped)
	fmt.Printf("    Graph Updates (Deltas): %d\n", m.GraphUpdates)
	fmt.Printf("    Discovery State Size:   %d companies cached\n", m.DiscoveryStateSize)

	fmt.Printf("\n  Graph Saved:              %s\n", outputPath)
	fmt.Printf("  Total Duration:           %s\n", m.TotalDuration.Round(time.Millisecond))
	fmt.Printf("%s\n", div)
}

// launchBrowser constructs the configured browser engine. "firefox" drives
// Firefox Developer Edition via geckodriver, authenticating with the LinkedIn
// li_at cookie from the LINKEDIN_LI_AT environment variable. "chrome" (default)
// uses the persistent Chrome profile via the DevTools Protocol.
func launchBrowser(engine string, headless bool, chromeProfile, firefoxProfile string) (browser.Browser, error) {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case "firefox":
		liAt := os.Getenv("LINKEDIN_LI_AT")
		if liAt == "" && strings.ToLower(os.Getenv("MOCK_LINKEDIN")) != "true" {
			fmt.Println("NOTE: LINKEDIN_LI_AT is not set in .env. Firefox will reuse its persistent profile;")
			fmt.Println("      if that profile is not already logged into LinkedIn, add the li_at cookie to .env.")
		}
		return browser.NewFirefoxBrowser(headless, liAt, firefoxProfile)
	case "chrome", "":
		return browser.NewChromedpBrowser(headless, chromeProfile)
	default:
		return nil, fmt.Errorf("unsupported browser engine %q (use chrome | firefox)", engine)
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
