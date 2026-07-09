// Command lead-qualification runs the AI Qualification stage (pipeline Phase 5)
// as an independent tool. It reads people-results.json (from
// cmd/people-enrichment), optionally enriches each company from a knowledge
// graph, scores company + people fit with the LLM, picks the best contact, and
// writes qualified-leads.json.
//
//	go run ./cmd/lead-qualification -input people-results.json -graph pipeline-graph.json \
//	    -strategy strategy.json -output qualified-leads.json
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
)

func main() {
	loadEnv(".env")

	var (
		inputFlag    = flag.String("input", "people-results.json", "people-results.json produced by cmd/people-enrichment")
		graphFlag    = flag.String("graph", "", "Optional knowledge graph JSON to enrich company summaries + evidence")
		strategyFlag = flag.String("strategy", "", "Optional PlannerStrategy JSON (business description + ICP)")
		outputFlag   = flag.String("output", "qualified-leads.json", "Path to write qualified-leads.json")
		providerFlag = flag.String("provider", "gemini", "LLM provider: gemini | deepseek | openrouter")
		modelFlag    = flag.String("model", "gemini-2.5-flash", "LLM model name")
		logLevel     = flag.String("log-level", "info", "Log level: debug | info | warn | error")
	)
	flag.Parse()

	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		level = slog.LevelInfo
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: level}))
	slog.SetDefault(logger)

	peopleResult, err := people.Load(*inputFlag)
	if err != nil {
		logger.Error("failed to load people-results", "path", *inputFlag, "error", err)
		os.Exit(1)
	}

	var g *graph.KnowledgeGraph
	if *graphFlag != "" {
		if loaded, err := loadGraph(*graphFlag); err != nil {
			logger.Warn("failed to load graph; company summaries will be minimal", "error", err)
		} else {
			g = loaded
		}
	}

	strategy := loadStrategy(logger, *strategyFlag)
	businessDesc, icp := businessContext(strategy)

	provider, resolvedModel := buildProvider(logger, *providerFlag, *modelFlag)
	engine := qualification.New(provider)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	logger.Info("lead_qualification_starting",
		"companies", len(peopleResult.Companies), "provider", *providerFlag, "model", resolvedModel)
	start := time.Now()

	var leads []*qualification.LeadResult
	var qualifiedCount int
	for _, cp := range peopleResult.Companies {
		if ctx.Err() != nil {
			break
		}
		input := qualification.LeadInput{
			BusinessDescription: businessDesc,
			ICP:                 icp,
			Company:             companySummary(cp, g),
			Evidence:            companyEvidence(cp, g),
			People:              peopleViews(cp),
		}
		res, err := engine.EvaluateLead(ctx, input)
		if err != nil {
			logger.Warn("lead qualification failed", "company", cp.CompanyName, "error", err)
			continue
		}
		leads = append(leads, res)
		if res.Company != nil && res.Company.ShouldResearch() {
			qualifiedCount++
		}
		logger.Info("lead_qualified",
			"company", cp.CompanyName,
			"company_score", res.CompanyScore,
			"people_score", res.PeopleScore,
			"overall", res.OverallScore)
	}

	if err := qualification.SaveLeads(*outputFlag, leads); err != nil {
		logger.Error("failed to save qualified-leads", "error", err)
		os.Exit(1)
	}

	fmt.Printf("\n%s\nAI Qualification complete\n%s\n", strings.Repeat("─", 54), strings.Repeat("─", 54))
	fmt.Printf("  Companies evaluated: %d\n", len(peopleResult.Companies))
	fmt.Printf("  Leads written:       %d (qualified: %d)\n", len(leads), qualifiedCount)
	fmt.Printf("  Output:              %s\n", *outputFlag)
	fmt.Printf("  Duration:            %s\n", time.Since(start).Round(time.Millisecond))
}

// companySummary builds the qualification CompanySummary from the people record,
// enriched from the graph's candidate-company node when a graph is available.
func companySummary(cp people.CompanyPeople, g *graph.KnowledgeGraph) qualification.CompanySummary {
	s := qualification.CompanySummary{
		Name:        cp.CompanyName,
		Website:     cp.Website,
		LinkedInURL: cp.CompanyID, // CompanyID is the LinkedIn URL (PersistCandidate key)
	}
	if g == nil {
		return s
	}
	node := g.GetNode(graph.GenerateNodeID(graph.NodeTypeCandidateCompany, cp.CompanyID))
	if node == nil {
		return s
	}
	p := node.Properties
	s.About = p["about"]
	s.Description = p["description"]
	s.Industry = p["industry"]
	s.Employees = p["employee_count"]
	s.Location = firstNonEmpty(p["headquarters"], p["location"])
	if v := p["specialities"]; v != "" {
		s.Specialties = strings.Split(v, ",")
	}
	if s.Website == "" {
		s.Website = p["website"]
	}
	return s
}

// companyEvidence is empty in standalone mode (the discovery evidence lives in
// the streaming pipeline path). Kept as a seam so a future graph walk can supply
// it.
func companyEvidence(_ people.CompanyPeople, _ *graph.KnowledgeGraph) []qualification.Evidence {
	return nil
}

func peopleViews(cp people.CompanyPeople) []people.PersonView {
	views := make([]people.PersonView, 0, len(cp.People))
	for _, p := range cp.People {
		views = append(views, p.View())
	}
	return views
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
