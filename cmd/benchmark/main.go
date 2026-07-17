package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"os"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler"
	crawlerconfig "github.com/rakshityadav1868/ai-lead-generation/internal/crawler/config"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/storage"
)

func main() {
	loadEnv(".env")

	var (
		providerFlag = flag.String("provider", "openrouter", "LLM provider: openrouter | gemini")
		modelFlag    = flag.String("model", "deepseek/deepseek-v4-flash", "LLM model name")
	)
	flag.Parse()

	urls := []string{
		"https://bot4u.in",
		"https://stripe.com",
		"https://linear.app",
		"https://slack.com",
		"https://notion.so",
		"https://zoom.us",
		"https://figma.com",
		"https://datadoghq.com",
		"https://vercel.com",
		"https://supabase.com",
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	slog.SetDefault(logger)

	ctx := context.Background()
	store := storage.NewNoOpStore()
	c := crawler.New(store, logger)

	var provider llm.Provider
	switch strings.ToLower(*providerFlag) {
	case "gemini":
		provider = llm.NewGeminiProvider("", *modelFlag)
	default:
		provider = llm.NewOpenRouterProvider("", *modelFlag)
	}

	type RunResult struct {
		URL              string
		Duration         time.Duration
		PromptTokens     int
		CompletionTokens int
		Success          bool
		Error            string
	}

	var results []RunResult

	fmt.Println("Starting Multi-SaaS Regression Benchmark (10 targets)...")
	fmt.Println("==================================================")

	for _, url := range urls {
		fmt.Printf("Analyzing %s...\n", url)
		start := time.Now()

		session, err := c.Crawl(ctx, crawlerconfig.CrawlConfig{
			StartURL: url,
			Profile:  crawlerconfig.ProfileBusinessUnderstanding,
		})
		if err != nil {
			fmt.Printf("  Crawl failed: %v\n", err)
			results = append(results, RunResult{URL: url, Success: false, Error: fmt.Sprintf("Crawl failed: %v", err)})
			continue
		}

		cfg := business.DefaultConfig(provider)
		cfg.MinConfidence = 50
		engine := business.NewEngine(cfg)

		profile, err := engine.Analyze(ctx, session)
		dur := time.Since(start)
		if err != nil {
			fmt.Printf("  Analyze failed: %v\n", err)
			results = append(results, RunResult{URL: url, Success: false, Error: fmt.Sprintf("Analyze failed: %v", err)})
			continue
		}

		fmt.Printf("  Completed in %.2fs (Products: %d, Features: %d, Target Customers: %d)\n",
			dur.Seconds(), len(profile.Products), len(profile.Features), len(profile.TargetCustomers))

		results = append(results, RunResult{
			URL:      url,
			Duration: dur,
			Success:  true,
		})
	}

	fmt.Println("\n==================================================")
	fmt.Println("               BENCHMARK SUMMARY                  ")
	fmt.Println("==================================================")

	var totalTime time.Duration
	var minTime time.Duration = math.MaxInt64
	var maxTime time.Duration
	var successCount int

	for _, r := range results {
		if !r.Success {
			fmt.Printf("%-25s : FAILED (%s)\n", r.URL, r.Error)
			continue
		}
		successCount++
		totalTime += r.Duration
		if r.Duration < minTime {
			minTime = r.Duration
		}
		if r.Duration > maxTime {
			maxTime = r.Duration
		}
		fmt.Printf("%-25s : %.2fs\n", r.URL, r.Duration.Seconds())
	}

	if successCount > 0 {
		avgTime := totalTime / time.Duration(successCount)
		fmt.Println("--------------------------------------------------")
		fmt.Printf("Average Runtime : %.2fs\n", avgTime.Seconds())
		fmt.Printf("Slowest Runtime : %.2fs\n", maxTime.Seconds())
		fmt.Printf("Fastest Runtime : %.2fs\n", minTime.Seconds())
	} else {
		fmt.Println("No successful runs completed.")
	}
	fmt.Println("==================================================")
}

func loadEnv(path string) {
	bytes, err := os.ReadFile(path)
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
