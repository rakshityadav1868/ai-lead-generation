// Command lead-qualification runs the AI Qualification stage (pipeline Phase 5)
// as an independent tool. It MERGES the two upstream datasets - the rich company
// metadata from Discovery and the decision makers from People Enrichment - into
// one complete lead per company, then scores company + people fit with the LLM,
// picks the best contact, and writes qualified-leads.json.
//
// The AI always receives the FULL lead (rich company context + rich people),
// never the people dataset in isolation:
//
//	Discovery → People Enrichment → Merge → AI Qualification → qualified-leads.json
//
//	go run ./cmd/lead-qualification \
//	    -discovery discovery-results.json \
//	    -people people-results.json \
//	    -strategy strategy.json \
//	    -output qualified-leads.json
//
// -graph is an accepted alias for -discovery and -input for -people, so the
// prior invocation form keeps working.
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
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/qualification"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
	"github.com/rakshityadav1868/ai-lead-generation/internal/store"
)

func main() {
	loadEnv(".env")

	var (
		discoveryFlag = flag.String("discovery", "", "discovery-results.json (Discovery knowledge graph) with rich company metadata + evidence")
		peopleFlag    = flag.String("people", "", "people-results.json produced by cmd/people-enrichment")
		inputFlag     = flag.String("input", "people-results.json", "alias for -people (people-results.json)")
		graphFlag     = flag.String("graph", "", "alias for -discovery (knowledge graph JSON to enrich company summaries + evidence)")
		strategyFlag  = flag.String("strategy", "", "Optional PlannerStrategy JSON (business description + ICP)")
		outputFlag    = flag.String("output", "qualified-leads.json", "Path to write qualified-leads.json")
		providerFlag  = flag.String("provider", "gemini", "LLM provider: gemini | deepseek | openrouter")
		modelFlag     = flag.String("model", "gemini-2.5-flash", "LLM model name")
		logLevel      = flag.String("log-level", "info", "Log level: debug | info | warn | error")
		campaignFlag  = flag.String("campaign", "campaign-config.json", "Path to CampaignConfig JSON (resolves the campaign for database persistence)")
	)
	flag.Parse()

	// Resolve the -discovery/-graph and -people/-input aliases (explicit flag wins).
	discoveryPath := firstNonEmpty(*discoveryFlag, *graphFlag)
	peoplePath := firstNonEmpty(*peopleFlag, *inputFlag)

	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	peopleResult, err := people.Load(peoplePath)
	if err != nil {
		logger.Error("failed to load people-results", "path", peoplePath, "error", err)
		os.Exit(1)
	}

	var discoveryGraph *graph.KnowledgeGraph
	if discoveryPath != "" {
		if loaded, err := loadGraph(discoveryPath); err != nil {
			logger.Warn("failed to load discovery graph; company summaries will be minimal", "path", discoveryPath, "error", err)
		} else {
			discoveryGraph = loaded
		}
	} else {
		logger.Warn("no discovery graph provided (-discovery); company context will be limited to people-results fields")
	}

	strategy := loadStrategy(logger, *strategyFlag)
	businessDesc, icp := businessContext(strategy)

	provider, resolvedModel := buildProvider(logger, *providerFlag, *modelFlag)
	engine := qualification.New(provider)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	// Merge Discovery (rich company + evidence) with People Enrichment (decision
	// makers) into complete leads before scoring - the AI Qualification stage
	// evaluates the FULL lead, not the people dataset in isolation.
	inputs := qualification.MergeLeadInputs(businessDesc, icp, qualification.LeadDataset{
		Discovery: discoveryGraph,
		People:    peopleResult,
	})

	logger.Info("lead_qualification_starting",
		"companies", len(inputs), "provider", *providerFlag, "model", resolvedModel)
	start := time.Now()

	var leads []*qualification.LeadResult
	var dbLeads []store.QualifiedLead
	var qualifiedCount int
	for _, input := range inputs {
		if ctx.Err() != nil {
			break
		}
		res, err := engine.EvaluateLead(ctx, input)
		if err != nil {
			logger.Warn("lead qualification failed", "company", input.Company.Name, "error", err)
			continue
		}
		leads = append(leads, res)
		dbLeads = append(dbLeads, store.QualifiedLead{Company: input.Company, Result: res})
		if res.Company != nil && res.Company.ShouldResearch() {
			qualifiedCount++
		}
		logger.Info("lead_qualified",
			"company", input.Company.Name,
			"company_score", res.CompanyScore,
			"people_score", res.PeopleScore,
			"overall", res.OverallScore,
			"people", len(input.People),
			"evidence", len(input.Evidence))
	}

	if err := qualification.SaveLeads(*outputFlag, leads); err != nil {
		logger.Error("failed to save qualified-leads", "error", err)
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
		n, err := st.SaveQualifiedLeads(persistCtx, campaignID, dbLeads)
		if err != nil {
			return err
		}
		if err := st.RefreshAgentStats(persistCtx, campaignID, ""); err != nil {
			return err
		}
		logger.Info("qualifications_persisted_to_database", "campaign", campaignID, "leads", n)
		return nil
	})
	if err != nil {
		logger.Error("failed to persist qualifications to database", "error", err)
	} else if !attempted {
		logger.Warn("DATABASE_URL not set - qualified leads saved to JSON only")
	}

	fmt.Printf("\n%s\nAI Qualification complete\n%s\n", strings.Repeat("─", 54), strings.Repeat("─", 54))
	fmt.Printf("  Companies evaluated: %d\n", len(inputs))
	fmt.Printf("  Leads written:       %d (qualified: %d)\n", len(leads), qualifiedCount)
	fmt.Printf("  Output:              %s\n", *outputFlag)
	fmt.Printf("  Duration:            %s\n", time.Since(start).Round(time.Millisecond))
}

func businessContext(strategy *ltypes.PlannerStrategy) (string, ltypes.CustomerUnderstanding) {
	if strategy == nil {
		return "", ltypes.CustomerUnderstanding{}
	}
	bu := strategy.BusinessUnderstanding
	desc := strings.TrimSpace(strings.Join([]string{bu.Sells, bu.Problems, bu.WhyBuy}, " "))
	return desc, strategy.CustomerUnderstanding
}

func buildProvider(logger *slog.Logger, providerName, model string) (llm.Provider, string) {
	switch strings.ToLower(providerName) {
	case "gemini":
		return llm.NewGeminiProvider("", model), model
	case "deepseek", "openrouter":
		m := model
		if m == "gemini-2.5-flash" || m == "deepseek-v4-flash" {
			m = "deepseek/deepseek-v4-flash"
		}
		return llm.NewOpenRouterProvider("", m), m
	default:
		logger.Error("unsupported provider", "provider", providerName)
		os.Exit(1)
		return nil, ""
	}
}

func loadGraph(path string) (*graph.KnowledgeGraph, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var g graph.KnowledgeGraph
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, err
	}
	return &g, nil
}

func loadStrategy(logger *slog.Logger, path string) *ltypes.PlannerStrategy {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		logger.Warn("could not read strategy file", "path", path, "error", err)
		return nil
	}
	var s ltypes.PlannerStrategy
	if err := json.Unmarshal(data, &s); err != nil {
		logger.Warn("could not parse strategy file", "error", err)
		return nil
	}
	return &s
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func loadEnv(path string) {
	data, err := os.ReadFile(path)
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
		val := strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		if os.Getenv(key) == "" {
			os.Setenv(key, val)
		}
	}
}
