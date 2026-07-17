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

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler"
	crawlerconfig "github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/storage"
	gtmstore "github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	loadEnv(".env")

	// --- Flags ---
	var (
		targetURL       = flag.String("url", "", "Website URL to analyze (required)")
		providerFlag    = flag.String("provider", "gemini", "LLM provider: gemini | mock")
		modelFlag       = flag.String("model", "gemini-2.5-flash", "LLM model name")
		outputFlag      = flag.String("output", "business-profile.json", "Output JSON path for the BusinessProfile")
		logLevel        = flag.String("log-level", "info", "Log level: debug | info | warn | error")
		concurrencyFlag = flag.Int("concurrency", 8, "LLM extraction concurrency limit")
	)
	flag.Parse()

	if *targetURL == "" {
		fmt.Fprintln(os.Stderr, "error: -url is required")
		flag.Usage()
		os.Exit(1)
	}

	// --- Logger ---
	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	// --- Context with signal handling ---
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// --- Storage for Crawler ---
	// If DATABASE_URL is set, use Postgres; otherwise NoOpStore
	var store storage.Store
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL != "" {
		var err error
		store, err = storage.NewPostgresStore(ctx, dbURL)
		if err != nil {
			logger.Error("failed to connect to database", "error", err)
			os.Exit(1)
		}
		defer store.Close()
		logger.Info("database connected for crawling results persistence")
	} else {
		store = storage.NewNoOpStore()
	}

	// --- Crawler execution ---
	logger.Info("starting crawler", "url", *targetURL)
	c := crawler.New(store, logger)
	session, err := c.Crawl(ctx, crawlerconfig.CrawlConfig{
		StartURL: *targetURL,
		Profile:  crawlerconfig.ProfileBusinessUnderstanding,
	})
	if err != nil {
		logger.Error("crawl failed", "error", err)
		os.Exit(1)
	}
	logger.Info("crawl completed", "pages_visited", session.Stats.PagesVisited, "duration", session.Stats.Duration)

	// --- Initialize Provider ---
	var provider llm.Provider
	switch strings.ToLower(*providerFlag) {
	case "gemini":
		provider = llm.NewGeminiProvider("", *modelFlag)
	case "deepseek":
		modelName := *modelFlag
		if modelName == "gemini-2.5-flash" || modelName == "deepseek-v4-flash" {
			modelName = "deepseek/deepseek-v4-flash"
		}
		provider = llm.NewOpenRouterProvider("", modelName)
	case "openrouter":
		modelName := *modelFlag
		if modelName == "gemini-2.5-flash" || modelName == "deepseek-v4-flash" {
			modelName = "deepseek/deepseek-v4-flash"
		}
		provider = llm.NewOpenRouterProvider("", modelName)
	case "mock":
		mockProv := llm.NewMockProvider()
		mockProv.Model = *modelFlag
		mockProv.Responses["extracting company identity"] = `{"entities": [{"type": "company", "value": "Stripe", "confidence": 95, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Stripe", "confidence": 95}]}], "relationships": []}`
		mockProv.Responses["extracting product and service"] = `{"entities": [{"type": "product", "value": "Payments", "confidence": 90, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Payments", "confidence": 90}], "properties": {"description": "Payment gateway", "category": "API"}}], "relationships": [{"source_value": "Stripe", "source_type": "company", "target_value": "Payments", "target_type": "product", "rel_type": "OFFERS", "confidence": 90, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Stripe offers Payments", "confidence": 90}]}]}`
		mockProv.Responses["extracting product features"] = `{"entities": [{"type": "feature", "value": "Billing", "confidence": 85, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Billing features", "confidence": 85}]}], "relationships": []}`
		mockProv.Responses["extracting pricing"] = `{"entities": [{"type": "pricing", "value": "Usage-based", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Usage pricing", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["extracting business model"] = `{"entities": [{"type": "business_model", "value": "SaaS", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "SaaS business model", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["extracting customer"] = `{"entities": [{"type": "customer", "value": "Startups", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Startup customers", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["extracting buyer persona"] = `{"entities": [{"type": "buyer_persona", "value": "Developer", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "For developers", "confidence": 80}]}], "relationships": []}`
		mockProv.Responses["extracting use cases"] = `{"entities": [{"type": "use_case", "value": "Online Sales", "confidence": 80, "evidence": [{"page_url": "https://stripe.com", "page_type": "homepage", "snippet": "Online sales use case", "confidence": 80}]}], "relationships": []}`
		provider = mockProv
	default:
		logger.Error("unsupported provider", "provider", *providerFlag)
		os.Exit(1)
	}

	// --- Initialize Engine ---
	cfg := business.DefaultConfig(provider)
	cfg.Concurrency = *concurrencyFlag
	engine := business.NewEngine(cfg)

	// --- Analyze CrawlSession ---
	logger.Info("starting business engine analysis")
	analyzeStart := time.Now()
	profile, err := engine.Analyze(ctx, session)
	analyzeDuration := time.Since(analyzeStart)
	if err != nil {
		logger.Error("analysis failed", "error", err)
		os.Exit(1)
	}
	logger.Info("analysis complete")

	// --- Save BusinessProfile ---
	profileBytes, err := json.MarshalIndent(profile, "", "  ")
	if err != nil {
		logger.Error("failed to marshal business profile", "error", err)
		os.Exit(1)
	}
	if err := os.WriteFile(*outputFlag, profileBytes, 0644); err != nil {
		logger.Error("failed to save business profile", "error", err, "path", *outputFlag)
		os.Exit(1)
	}
	logger.Info("saved business profile to file", "path", *outputFlag)

	// --- Persist to PostgreSQL (single source of truth) ---
	persistCtx, cancelPersist := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelPersist()
	attempted, err := gtmstore.WithStore(persistCtx, func(st *gtmstore.Store) error {
		id, err := st.UpsertBusinessProfile(persistCtx, profile)
		if err != nil {
			return err
		}
		logger.Info("business profile persisted to database", "id", id)
		return nil
	})
	if err != nil {
		logger.Error("failed to persist business profile to database", "error", err)
	} else if !attempted {
		logger.Warn("DATABASE_URL not set - business profile saved to JSON only")
	}

	printProfileSummary(profile, session.Stats.PagesVisited, analyzeDuration)
}

// printProfileSummary renders a concise, human-readable view of the BusinessProfile.
func printProfileSummary(p *business.BusinessProfile, pagesCrawled int, dur time.Duration) {
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s\n", div)
	fmt.Printf("  Business Understanding Summary\n")
	fmt.Printf("%s\n\n", div)

	fmt.Printf("  Company\n")
	fmt.Printf("    %-20s %s\n", "Name:", orDash(p.Name))
	if p.Tagline != "" {
		fmt.Printf("    %-20s %s\n", "Tagline:", p.Tagline)
	}
	if p.Description != "" {
		fmt.Printf("    %-20s %s\n", "Description:", truncate(p.Description, 100))
	}
	fmt.Printf("    %-20s %s\n", "Website:", p.WebsiteURL)
	fmt.Println()

	fmt.Printf("  What They Sell\n")
	fmt.Printf("    %-20s %d\n", "Products:", len(p.Products))
	fmt.Printf("    %-20s %d\n", "Features:", len(p.Features))
	if p.BusinessModel != nil {
		fmt.Printf("    %-20s %s\n", "Business Model:", p.BusinessModel.Type)
	}
	fmt.Printf("    %-20s %d tiers\n", "Pricing:", len(p.Pricing))
	fmt.Println()

	fmt.Printf("  Who They Sell To\n")
	fmt.Printf("    %-20s %d\n", "Target Customers:", len(p.TargetCustomers))
	fmt.Printf("    %-20s %d\n", "Buyer Personas:", len(p.BuyerPersonas))
	printList("Industries:", p.TargetIndustries)
	printList("Company Sizes:", p.TargetCompanySizes)
	fmt.Println()

	fmt.Printf("  Value Delivered\n")
	printList("Pain Points:", p.PainPoints)
	printList("Use Cases:", p.UseCases)
	printList("Keywords:", p.Keywords)
	fmt.Println()

	fmt.Printf("  Pages Crawled: %d    Duration: %s\n", pagesCrawled, dur.Round(time.Millisecond))
	fmt.Printf("%s\n", div)
}

// printList prints a compact " · "-joined list under a label, skipping empties.
func printList(label string, values []string) {
	if len(values) == 0 {
		return
	}
	fmt.Printf("    %-20s %s\n", label, strings.Join(values, " · "))
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

func loadEnv(filename string) {
	bytes, err := os.ReadFile(filename)
	if err != nil {
		return
	}
	lines := strings.Split(string(bytes), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			key := strings.TrimSpace(parts[0])
			val := strings.TrimSpace(parts[1])
			if strings.HasPrefix(val, "\"") && strings.HasSuffix(val, "\"") {
				val = val[1 : len(val)-1]
			} else if strings.HasPrefix(val, "'") && strings.HasSuffix(val, "'") {
				val = val[1 : len(val)-1]
			}
			if os.Getenv(key) == "" {
				os.Setenv(key, val)
			}
		}
	}
}
