package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/storage"
)

func main() {
	loadEnv(".env")

	// --- Flags ---
	var (
		targetURL   = flag.String("url", "", "Website URL to crawl (required)")
		profileFlag = flag.String("profile", "business_understanding",
			"Crawl profile: business_understanding | company_research")
		databaseURL = flag.String("db", os.Getenv("DATABASE_URL"),
			"PostgreSQL connection string (or set DATABASE_URL env var)")
		logLevel    = flag.String("log-level", "info", "Log level: debug | info | warn | error")
		cookiesFlag = flag.String("cookies", "", "Session cookies to attach (e.g. \"token=123; user=john\")")
		headersFlag = flag.String("headers", "", "Headers to attach, separated by '|' (e.g. \"Authorization: Bearer xyz | X-Custom: value\")")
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

	// --- Profile ---
	var profile config.CrawlProfile
	switch *profileFlag {
	case "company_research":
		profile = config.ProfileCompanyResearch
	default:
		profile = config.ProfileBusinessUnderstanding
	}

	// --- Context with signal handling ---
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// --- Storage ---
	if *databaseURL == "" {
		logger.Warn("no database URL provided - results will not be persisted")
	}

	var store storage.Store
	if *databaseURL != "" {
		var err error
		store, err = storage.NewPostgresStore(ctx, *databaseURL)
		if err != nil {
			logger.Error("failed to connect to database", "error", err)
			os.Exit(1)
		}
		defer store.Close()
		logger.Info("database connected", "dsn_hint", maskDSN(*databaseURL))
	} else {
		store = storage.NewNoOpStore()
	}

	// --- Parse Credentials ---
	authCookies := parseCookies(*cookiesFlag)
	authHeaders := parseHeaders(*headersFlag)

	if len(authCookies) > 0 {
		logger.Info("auth_cookies_configured", "count", len(authCookies))
	}
	if len(authHeaders) > 0 {
		logger.Info("auth_headers_configured", "count", len(authHeaders))
	}

	// --- Crawl ---
	c := crawler.New(store, logger)
	session, err := c.Crawl(ctx, config.CrawlConfig{
		StartURL:    *targetURL,
		Profile:     profile,
		AuthCookies: authCookies,
		AuthHeaders: authHeaders,
	})
	if err != nil {
		logger.Error("crawl failed", "error", err)
		os.Exit(1)
	}

	// --- Summary ---
	fmt.Printf("\n=== Crawl Complete ===\n")
	fmt.Printf("Session ID:     %s\n", session.SessionID)
	fmt.Printf("Root URL:       %s\n", session.StartURL)
	fmt.Printf("Profile:        %s\n", session.Profile)
	fmt.Printf("Pages crawled:  %d\n", session.Stats.PagesVisited)
	fmt.Printf("Pages failed:   %d\n", session.Stats.PagesFailed)
	fmt.Printf("Duration:       %s\n", session.Stats.Duration)
	fmt.Printf("\nCoverage:\n")
	fmt.Printf("  Has Pricing:      %v\n", session.Manifest.HasPricingPage)
	fmt.Printf("  Has Features:     %v\n", session.Manifest.HasFeaturesPage)
	fmt.Printf("  Has About:        %v\n", session.Manifest.HasAboutPage)
	fmt.Printf("  Has Customers:    %v\n", session.Manifest.HasCustomersPage)
	fmt.Printf("  Has Integrations: %v\n", session.Manifest.HasIntegrations)
	fmt.Printf("  Has Docs:         %v\n", session.Manifest.HasDocumentation)
	fmt.Printf("  Has Blog:         %v\n", session.Manifest.HasBlogPage)
	fmt.Printf("  Has Careers:      %v\n", session.Manifest.HasCareersPage)

	if len(session.Manifest.TopPagesByImportance) > 0 {
		fmt.Printf("\nTop Pages:\n")
		for i, p := range session.Manifest.TopPagesByImportance {
			fmt.Printf("  %d. [%s] %s (score=%d, words=%d)\n",
				i+1, p.PageType, p.URL, p.ImportanceScore, p.WordCount)
		}
	}
}

// maskDSN replaces the password in a PostgreSQL DSN with asterisks for safe logging.
func maskDSN(dsn string) string {
	if len(dsn) > 20 {
		return dsn[:15] + "***"
	}
	return "***"
}

// parseCookies parses a cookie string of the form "name1=value1; name2=value2" into a map.
func parseCookies(cookieStr string) map[string]string {
	out := make(map[string]string)
	if cookieStr == "" {
		return out
	}
	parts := strings.Split(cookieStr, ";")
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		kv := strings.SplitN(p, "=", 2)
		if len(kv) == 2 {
			out[kv[0]] = kv[1]
		}
	}
	return out
}

// parseHeaders parses a header string of the form "Header1: val1 | Header2: val2" into a map.
func parseHeaders(headerStr string) map[string]string {
	out := make(map[string]string)
	if headerStr == "" {
		return out
	}
	parts := strings.Split(headerStr, "|")
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		kv := strings.SplitN(p, ":", 2)
		if len(kv) == 2 {
			out[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
		}
	}
	return out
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
