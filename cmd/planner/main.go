// Command planner runs the AI Planner: it reads a BusinessProfile and a
// CampaignConfig and emits a LeadSearchPlan - the single, structured input for
// the Discovery engine. The planner never searches, enriches, or scores leads.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

const (
	colorReset  = "\033[0m"
	colorBold   = "\033[1m"
	colorCyan   = "\033[36m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorDim    = "\033[2m"
)

func main() {
	loadEnv(".env")

	var (
		profilePath  = flag.String("profile", "business-profile.json", "Path to BusinessProfile JSON")
		campaignPath = flag.String("campaign", "campaign-config.json", "Path to CampaignConfig JSON")
		outputPath   = flag.String("output", "lead-search-plan.json", "Path to write the LeadSearchPlan")
		providerFlag = flag.String("provider", "gemini", "LLM provider: gemini | deepseek | openrouter | none")
		modelFlag    = flag.String("model", "gemini-2.5-flash", "LLM model name")
		maxCompanies = flag.Int("max-companies", 0, "Override company budget (0 = default)")
		maxContacts  = flag.Int("max-contacts", 0, "Override contact budget (0 = default)")
		maxQueries   = flag.Int("max-queries", 0, "Override total query cap (0 = default)")
	)
	flag.Parse()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// ── Load inputs ───────────────────────────────────────────────────────────
	profile, err := loadProfile(*profilePath)
	if err != nil {
		fatal("failed to load BusinessProfile from %s: %v", *profilePath, err)
	}
	cfg, err := campaign.LoadFromFile(*campaignPath)
	if err != nil {
		fatal("failed to load CampaignConfig from %s: %v", *campaignPath, err)
	}

	// ── LLM provider (optional) ───────────────────────────────────────────────
	var provider llm.Provider
	switch strings.ToLower(*providerFlag) {
	case "", "none", "off", "deterministic":
		provider = nil
	case "gemini":
		provider = llm.NewGeminiProvider("", *modelFlag)
	case "deepseek", "openrouter":
		modelName := *modelFlag
		if modelName == "gemini-2.5-flash" || modelName == "deepseek-v4-flash" {
			modelName = "deepseek/deepseek-v4-flash"
		}
		provider = llm.NewOpenRouterProvider("", modelName)
	default:
		fatal("unsupported provider: %s", *providerFlag)
	}

	// ── Build planner config ──────────────────────────────────────────────────
	pcfg := planner.DefaultConfig()
	pcfg.UseLLM = provider != nil
	if *maxCompanies > 0 {
		pcfg.MaxCompanies = *maxCompanies
	}
	if *maxContacts > 0 {
		pcfg.MaxContacts = *maxContacts
	}
	if *maxQueries > 0 {
		pcfg.MaxQueries = *maxQueries
	}

	// ── Run planner ───────────────────────────────────────────────────────────
	if provider != nil {
		fmt.Printf("%sGenerating GTM search strategy plan using %s (%s)...\n%s(This may take up to a minute to complete LLM synthesis)%s\n\n",
			colorCyan, *providerFlag, *modelFlag, colorDim, colorReset)
	} else {
		fmt.Printf("%sGenerating deterministic GTM search strategy plan...%s\n\n", colorCyan, colorReset)
	}

	// Apply a robust timeout to the planning context so we fail-soft and fall back
	// to deterministic query generation if the LLM provider hangs or is slow.
	planningCtx, planningCancel := context.WithTimeout(ctx, 75*time.Second)
	defer planningCancel()

	p := planner.New(provider, pcfg)
	plan, metrics, err := p.Plan(planningCtx, profile, cfg)
	if err != nil {
		fatal("planning failed: %v", err)
	}

	// ── Save plan ─────────────────────────────────────────────────────────────
	out, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		fatal("failed to marshal plan: %v", err)
	}
	if err := os.WriteFile(*outputPath, out, 0644); err != nil {
		fatal("failed to write plan to %s: %v", *outputPath, err)
	}

	// ── Persist to PostgreSQL (single source of truth) ────────────────────────
	persistCtx, cancelPersist := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancelPersist()
	attempted, err := store.WithStore(persistCtx, func(st *store.Store) error {
		profileID, err := st.LatestBusinessProfileID(persistCtx)
		if err != nil {
			return err
		}
		campaignID, err := st.UpsertCampaign(persistCtx, cfg, profileID)
		if err != nil {
			return err
		}
		planID, err := st.SaveLeadSearchPlan(persistCtx, campaignID, plan)
		if err != nil {
			return err
		}
		fmt.Printf("%sPersisted plan to database (campaign %s, plan %s)%s\n", colorDim, campaignID, planID, colorReset)
		return nil
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "%swarning: failed to persist plan to database: %v%s\n", colorYellow, err, colorReset)
	} else if !attempted {
		fmt.Printf("%sDATABASE_URL not set - plan saved to JSON only%s\n", colorDim, colorReset)
	}

	printSummary(plan, metrics, *outputPath)
}

func loadProfile(path string) (*business.BusinessProfile, error) {
	bytes, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var profile business.BusinessProfile
	if err := json.Unmarshal(bytes, &profile); err != nil {
		return nil, err
	}
	return &profile, nil
}

func printSummary(plan *planner.LeadSearchPlan, m *planner.Metrics, outputPath string) {
	div := "──────────────────────────────────────────────────────"
	fmt.Printf("\n%s%s%s\n", colorBold+colorCyan, div, colorReset)
	fmt.Printf("%s  AI Planner - Lead Search Plan%s\n", colorBold+colorCyan, colorReset)
	fmt.Printf("%s%s%s\n\n", colorBold+colorCyan, div, colorReset)

	fmt.Printf("  Business:     %s\n", plan.BusinessName)
	fmt.Printf("  Goal:         %s\n", plan.Goal)
	fmt.Printf("  Generator:    %s\n", generatorLabel(plan.Generator))
	fmt.Printf("  Plan ID:      %s\n\n", plan.PlanID)

	fmt.Printf("%s  Strategy%s\n", colorBold, colorReset)
	fmt.Printf("    %s\n\n", plan.Strategy)

	fmt.Printf("%s  Targeting%s\n", colorBold, colorReset)
	fmt.Printf("    Regions:      %s\n", orDash(strings.Join(plan.SearchRegions, ", ")))
	fmt.Printf("    Industries:   %s\n", orDash(strings.Join(plan.TargetIndustries, ", ")))
	fmt.Printf("    Sizes:        %s\n", orDash(strings.Join(plan.TargetCompanySizes, ", ")))
	fmt.Printf("    Sources:      %s\n", orDash(strings.Join(sourceStrings(plan.SearchSources), ", ")))
	fmt.Printf("    Roles:        %s\n\n", orDash(roleTitles(plan.DecisionMakerRoles)))

	fmt.Printf("%s  Buying Signals (weighted)%s\n", colorBold, colorReset)
	for _, s := range plan.BuyingSignals {
		fmt.Printf("    %s• %-28s %s%d%s\n", colorGreen, s.Label, colorDim, s.Weight, colorReset)
	}
	fmt.Println()

	fmt.Printf("%s  Search Queries (%d)%s\n", colorBold, len(plan.SearchQueries), colorReset)
	shown := plan.SearchQueries
	if len(shown) > 12 {
		shown = shown[:12]
	}
	for _, q := range shown {
		fmt.Printf("    %s[%s/%s]%s %s\n", colorDim, q.Source, q.Priority, colorReset, q.Query)
	}
	if len(plan.SearchQueries) > len(shown) {
		fmt.Printf("    %s… and %d more%s\n", colorDim, len(plan.SearchQueries)-len(shown), colorReset)
	}
	fmt.Println()

	fmt.Printf("%s  Exclusions%s\n", colorBold, colorReset)
	fmt.Printf("    Industries:   %s\n", orDash(strings.Join(plan.ExcludedIndustries, ", ")))
	fmt.Printf("    Companies:    %s\n", orDash(strings.Join(plan.ExcludedCompanies, ", ")))
	fmt.Printf("    Technologies: %s\n", orDash(strings.Join(plan.ExcludedTechnologies, ", ")))
	fmt.Printf("    Keywords:     %s\n\n", orDash(strings.Join(plan.ExcludedKeywords, ", ")))

	fmt.Printf("%s  Prioritization Rules (%d) · Qualification Hints (%d)%s\n",
		colorBold, len(plan.PrioritizationRules), len(plan.QualificationHints), colorReset)
	fmt.Printf("    Budgets:      %d companies · %d contacts\n\n", plan.MaxCompanies, plan.MaxContacts)

	if len(plan.Warnings) > 0 {
		fmt.Printf("%s  Warnings%s\n", colorYellow, colorReset)
		for _, w := range plan.Warnings {
			fmt.Printf("    %s⚠ %s%s\n", colorYellow, w, colorReset)
		}
		fmt.Println()
	}

	if m.UsedLLM {
		fmt.Printf("%s  LLM: %d in / %d out tokens · $%.6f · %s%s\n",
			colorDim, m.TokenUsage.InputTokens, m.TokenUsage.OutputTokens,
			m.TokenUsage.EstimatedCost, m.Duration.Round(1e6), colorReset)
	} else {
		fmt.Printf("%s  Deterministic · %s%s\n", colorDim, m.Duration.Round(1e6), colorReset)
	}
	fmt.Printf("\n  Output: %s\n", outputPath)
	fmt.Printf("%s\n", div)
}

func generatorLabel(g string) string {
	if g == "llm" {
		return "LLM synthesis"
	}
	return "Deterministic"
}

func sourceStrings(sources []planner.SearchSource) []string {
	out := make([]string, len(sources))
	for i, s := range sources {
		out[i] = string(s)
	}
	return out
}

func roleTitles(roles []planner.Role) string {
	titles := make([]string, len(roles))
	for i, r := range roles {
		titles[i] = r.Title
	}
	return strings.Join(titles, ", ")
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "%serror: %s%s\n", colorYellow, fmt.Sprintf(format, args...), colorReset)
	os.Exit(1)
}

// loadEnv loads KEY=VALUE pairs from a dotenv file without overriding existing
// environment variables.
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
