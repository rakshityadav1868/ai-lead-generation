// Command people-enrichment runs the People Discovery + Enrichment stage
// (pipeline Phases 3 & 4) as an independent, deterministic (no-LLM) tool. It is
// decoupled from Discovery internals: it takes either a flat list of companies
// (company-inputs.json) or a Discovery/pipeline knowledge graph, and writes
// people-results.json.
//
//	go run ./cmd/people-enrichment -input company-inputs.json -output people-results.json
//	go run ./cmd/people-enrichment -graph discovery-results.json -output people-results.json
package main

import (
	"bufio"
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

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/browser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/session"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	loadEnv(".env")

	var (
		inputFlag          = flag.String("input", "", "Flat discovery-results.json ([]CompanyInput). Mutually exclusive with -graph")
		graphFlag          = flag.String("graph", "", "Discovery/pipeline knowledge graph JSON (candidate companies read from it)")
		strategyFlag       = flag.String("strategy", "", "Optional PlannerStrategy JSON (supplies target decision-maker roles)")
		outputFlag         = flag.String("output", "people-results.json", "Path to write people-results.json")
		stateDir           = flag.String("state-dir", ".people", "State/memory directory")
		workersFlag        = flag.Int("workers", 3, "Concurrent company workers")
		maxPagesFlag       = flag.Int("max-pages", 6, "Max website pages fetched per company")
		forceFlag          = flag.Bool("force", false, "Ignore memory freshness and re-discover")
		logLevel           = flag.String("log-level", "info", "Log level: debug | info | warn | error")
		browserFlag        = flag.String("browser", "chrome", "Browser engine: chrome | firefox")
		chromeProfileFlag  = flag.String("chrome-profile", "", "Chrome profile directory")
		firefoxProfileFlag = flag.String("firefox-profile", "", "Firefox profile directory")
		headlessFlag       = flag.Bool("headless", false, "Run browser headless")
		scrapeLinkedInFlag = flag.Bool("scrape-linkedin", false, "Enable browser-based LinkedIn company people scraping")
		campaignFlag       = flag.String("campaign", "campaign-config.json", "Path to CampaignConfig JSON (resolves the campaign for database persistence)")
	)
	flag.Parse()

	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	if (*inputFlag == "") == (*graphFlag == "") {
		logger.Error("exactly one of -input or -graph is required")
		os.Exit(2)
	}

	inputs, err := loadInputs(*inputFlag, *graphFlag)
	if err != nil {
		logger.Error("failed to load company inputs", "error", err)
		os.Exit(1)
	}
	if len(inputs) == 0 {
		logger.Error("no companies to process")
		os.Exit(1)
	}

	cfg := people.DefaultConfig()
	cfg.StateDir = *stateDir
	cfg.Workers = *workersFlag
	cfg.MaxPagesPerCompany = *maxPagesFlag
	cfg.Force = *forceFlag
	cfg.Roles = people.CompileRoles(loadStrategy(logger, *strategyFlag))

	// Browser initialization for LinkedIn Company People Scrape
	var b browser.Browser
	if *scrapeLinkedInFlag {
		logger.Info("launching_linkedin_browser_for_scraping", "browser", *browserFlag)
		var err error
		b, err = launchBrowser(*browserFlag, *headlessFlag, *chromeProfileFlag, *firefoxProfileFlag)
		if err != nil {
			logger.Error("failed to launch browser for scraping", "error", err)
			os.Exit(1)
		}
		defer b.Close()

		sm := session.NewSessionManager(*chromeProfileFlag, false)
		if strings.ToLower(os.Getenv("MOCK_LINKEDIN")) != "true" {
			if err := sm.Validate(b); err != nil {
				logger.Error("linkedin_session_validation_failed", "error", err)
				os.Exit(1)
			}
			logger.Info("linkedin_session_validated_successfully")
		}

		// Inject browser sources
		fetcher, err := gather.NewHTTPFetcher(cfg.FetchTimeout)
		if err != nil {
			logger.Error("failed to init fetcher", "error", err)
			os.Exit(1)
		}
		cfg.Fetcher = fetcher
		
		browserSrc := people.NewLinkedInBrowserSource(b)
		cfg.Sources = []people.Source{
			browserSrc,
		}
		// Fall back to default sources too (without searcher to avoid rate-limited yahoo searches)
		cfg.Sources = append(cfg.Sources, people.DefaultSources(cfg.Fetcher, nil, cfg.MaxPagesPerCompany)...)
	}

	engine, err := people.NewEngine(cfg, logger)
	if err != nil {
		logger.Error("failed to init people engine", "error", err)
		os.Exit(1)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	logger.Info("people_enrichment_starting", "companies", len(inputs), "roles", len(cfg.Roles))
	start := time.Now()

	result, err := engine.Run(ctx, inputs)
	if err != nil {
		logger.Error("people enrichment failed", "error", err)
		os.Exit(1)
	}
	if err := people.Save(*outputFlag, result); err != nil {
		logger.Error("failed to save people-results", "error", err)
		os.Exit(1)
	}

	// --- Persist to PostgreSQL (single source of truth) ---
	persistCtx, cancelPersist := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancelPersist()
	attempted, err := store.WithStore(persistCtx, func(st *store.Store) error {
		campaignID, err := st.EnsureCampaignFromFile(persistCtx, *campaignFlag)
		if err != nil {
			return err
		}
		n, err := st.SavePeopleResult(persistCtx, campaignID, result)
		if err != nil {
			return err
		}
		if err := st.RefreshAgentStats(persistCtx, campaignID, ""); err != nil {
			return err
		}
		logger.Info("people_persisted_to_database", "campaign", campaignID, "people", n)
		return nil
	})
	if err != nil {
		logger.Error("failed to persist people results to database", "error", err)
	} else if !attempted {
		logger.Warn("DATABASE_URL not set — people results saved to JSON only")
	}

	m := result.Metrics
	fmt.Printf("\n%s\nPeople enrichment complete\n%s\n", strings.Repeat("─", 54), strings.Repeat("─", 54))
	fmt.Printf("  Companies in:     %d (memory hits: %d)\n", m.CompaniesIn, m.MemoryHits)
	fmt.Printf("  People found:     %d (enriched: %d)\n", m.PeopleFound, m.PeopleEnriched)
	fmt.Printf("  Companies empty:  %d\n", m.CompaniesNoResult)
	fmt.Printf("  Output:           %s\n", *outputFlag)
	fmt.Printf("  Duration:         %s\n", time.Since(start).Round(time.Millisecond))
}

// loadInputs resolves company inputs from either a flat JSON list or a graph.
func loadInputs(inputPath, graphPath string) ([]people.CompanyInput, error) {
	if inputPath != "" {
		data, err := os.ReadFile(inputPath)
		if err != nil {
			return nil, err
		}
		var inputs []people.CompanyInput
		if err := json.Unmarshal(data, &inputs); err != nil {
			return nil, fmt.Errorf("parsing %s as []CompanyInput: %w", inputPath, err)
		}
		return inputs, nil
	}

	data, err := os.ReadFile(graphPath)
	if err != nil {
		return nil, err
	}
	var g graph.KnowledgeGraph
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, fmt.Errorf("parsing %s as KnowledgeGraph: %w", graphPath, err)
	}
	return people.CompaniesFromGraph(&g), nil
}

// loadStrategy reads an optional PlannerStrategy JSON; returns nil when absent.
func loadStrategy(logger *slog.Logger, path string) *ltypes.PlannerStrategy {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		logger.Warn("could not read strategy file; using default roles", "path", path, "error", err)
		return nil
	}
	var s ltypes.PlannerStrategy
	if err := json.Unmarshal(data, &s); err != nil {
		logger.Warn("could not parse strategy file; using default roles", "path", path, "error", err)
		return nil
	}
	return &s
}

// loadEnv loads KEY=VALUE lines from a .env file into the process environment,
// mirroring the other commands (never overrides an already-set variable).
func loadEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.Trim(strings.TrimSpace(val), `"'`)
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
}

// launchBrowser constructs the configured browser engine.
func launchBrowser(engine string, headless bool, chromeProfile, firefoxProfile string) (browser.Browser, error) {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case "firefox":
		liAt := os.Getenv("LINKEDIN_LI_AT")
		if liAt == "" && strings.ToLower(os.Getenv("MOCK_LINKEDIN")) != "true" {
			fmt.Println("NOTE: LINKEDIN_LI_AT is not set in .env. Firefox will reuse its persistent profile;")
			fmt.Println("      if that profile is not already logged into LinkedIn, add the li_at cookie to .env.")
		}
		return browser.NewFirefoxBrowser(headless, liAt, firefoxProfile)
	case "chrome", "google-chrome", "google chrome", "":
		return browser.NewChromedpBrowser(headless, chromeProfile)
	default:
		return nil, fmt.Errorf("unsupported browser engine %q (use chrome | firefox)", engine)
	}
}
