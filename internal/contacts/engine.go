package contacts

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/qualify"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// Engine is the Contact Discovery Engine.
type Engine struct {
	cfg     Config
	logger  *slog.Logger
	fetcher gather.Fetcher
	memory  *Memory

	llmCalls atomic.Int64
}

// NewEngine creates a production engine. fetcher may be nil, in which case the
// research engine's HTTP fetcher is used.
func NewEngine(cfg Config, logger *slog.Logger, fetcher gather.Fetcher) (*Engine, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if fetcher == nil {
		f, err := gather.NewHTTPFetcher(cfg.FetchTimeout)
		if err != nil {
			return nil, fmt.Errorf("contacts: init fetcher: %w", err)
		}
		fetcher = f
	}
	return &Engine{
		cfg:     cfg,
		logger:  logger,
		fetcher: fetcher,
		memory:  LoadMemory(cfg.StateDir),
	}, nil
}

// ResolveInputs joins the qualification output with the research graph to
// produce the company records the engine works on. Only opportunities whose
// next action is contact_discovery are taken — the engine never spends budget
// on companies the pipeline has not cleared.
func ResolveInputs(opps []qualify.Opportunity, g *graph.KnowledgeGraph) []CompanyInput {
	var inputs []CompanyInput
	for _, opp := range opps {
		if opp.NextAction != qualify.ActionContactDiscovery {
			continue
		}
		in := CompanyInput{CompanyID: opp.CompanyID, CompanyName: opp.CompanyName}
		if g != nil {
			nodeID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, opp.CompanyID)
			if node := g.GetNode(nodeID); node != nil {
				in.Website = node.Properties["website"]
				in.LinkedInURL = node.Properties["linkedin_url"]
				if name := node.Properties["name"]; name != "" {
					in.CompanyName = name
				}
			}
		}
		inputs = append(inputs, in)
	}
	sort.Slice(inputs, func(i, j int) bool { return inputs[i].CompanyID < inputs[j].CompanyID })
	return inputs
}

// Run executes contact discovery over all input companies.
func (e *Engine) Run(ctx context.Context, inputs []CompanyInput) (*Result, error) {
	start := time.Now()
	metrics := &Metrics{CompaniesIn: len(inputs)}
	targets := CompileTargets(e.cfg.Plan)
	now := time.Now().UTC()

	results := make([]CompanyContacts, len(inputs))
	var toProcess []int
	for i, in := range inputs {
		if !e.cfg.Force {
			if cached, ok := e.memory.Lookup(in, e.cfg.MemoryTTL, now); ok {
				results[i] = cached
				metrics.MemoryHits++
				continue
			}
		}
		toProcess = append(toProcess, i)
	}
	e.logger.Info("contact_discovery_workload",
		"companies", len(inputs), "memory_hits", metrics.MemoryHits, "to_process", len(toProcess))

	workers := e.cfg.Workers
	if workers <= 0 {
		workers = 1
	}
	jobs := make(chan int, len(toProcess))
	var wg sync.WaitGroup
	var metricsMu sync.Mutex

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				in := inputs[idx]
				cc := e.discoverOne(ctx, in, targets, now)
				results[idx] = cc

				if err := e.memory.Record(in, cc); err != nil {
					e.logger.Error("contact_memory_record_failed", "company", in.CompanyName, "error", err)
				}

				metricsMu.Lock()
				metrics.Processed++
				metrics.PagesFetched += len(cc.PagesFetched)
				metrics.ContactsFound += len(cc.Contacts)
				metrics.ContactsRejected += len(cc.Rejected)
				if cc.Status == "error" {
					metrics.Errored++
				} else if len(cc.Contacts) == 0 {
					metrics.CompaniesNoResult++
				}
				metricsMu.Unlock()

				e.logger.Info("company_contacts_finalized",
					"company", in.CompanyName,
					"status", cc.Status,
					"contacts", len(cc.Contacts),
					"rejected", len(cc.Rejected),
				)
			}
		}()
	}
	for _, idx := range toProcess {
		jobs <- idx
	}
	close(jobs)
	wg.Wait()

	if err := e.memory.Save(); err != nil {
		e.logger.Error("contact_memory_save_failed", "error", err)
	}

	metrics.LLMCalls = int(e.llmCalls.Load())
	metrics.Duration = time.Since(start)

	final := make([]CompanyContacts, 0, len(results))
	for _, cc := range results {
		if cc.CompanyID != "" {
			final = append(final, cc)
		}
	}
	return &Result{Companies: final, Metrics: metrics, GeneratedAt: now}, nil
}

// discoverOne runs the funnel for a single company: gather Tier-1 pages →
// one LLM extraction → deterministic verification.
func (e *Engine) discoverOne(ctx context.Context, in CompanyInput, targets Targets, now time.Time) CompanyContacts {
	cc := CompanyContacts{
		CompanyID:    in.CompanyID,
		CompanyName:  in.CompanyName,
		Website:      in.Website,
		DiscoveredAt: now,
	}

	if in.Website == "" {
		cc.Status = "no_website"
		return cc
	}

	pages := gatherPages(ctx, e.fetcher, in.Website, e.cfg.MaxPagesPerCompany)
	for _, p := range pages {
		cc.PagesFetched = append(cc.PagesFetched, p.URL)
	}
	if len(pages) == 0 {
		cc.Status = "no_pages"
		return cc
	}

	if e.cfg.MaxLLMCalls > 0 && e.llmCalls.Add(1) > int64(e.cfg.MaxLLMCalls) {
		e.llmCalls.Add(-1)
		cc.Status = "llm_budget_exhausted"
		return cc
	}

	raw, _, err := extractContacts(ctx, e.cfg.LLMProvider, in.CompanyName, pages)
	if err != nil {
		e.logger.Error("contact_extraction_failed", "company", in.CompanyName, "error", err)
		cc.Status = "error"
		return cc
	}

	cc.Contacts, cc.Rejected = verifyContacts(in.CompanyID, raw, pages, targets, now)
	sortContacts(cc.Contacts)
	if len(cc.Contacts) == 0 {
		cc.Status = "no_contacts"
	} else {
		cc.Status = "ok"
	}
	return cc
}

// sortContacts orders decision makers first, then by confidence, then name —
// deterministic output for identical inputs.
func sortContacts(cs []Contact) {
	rank := map[BuyingInfluence]int{
		InfluenceDecisionMaker: 0,
		InfluenceChampion:      1,
		InfluenceInfluencer:    2,
		InfluenceEndUser:       3,
	}
	sort.Slice(cs, func(i, j int) bool {
		if rank[cs[i].Influence] != rank[cs[j].Influence] {
			return rank[cs[i].Influence] < rank[cs[j].Influence]
		}
		if cs[i].Confidence != cs[j].Confidence {
			return cs[i].Confidence > cs[j].Confidence
		}
		return cs[i].Name < cs[j].Name
	})
}

// Save persists the run result as a JSON artifact.
func Save(path string, result *Result) error {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return fmt.Errorf("contacts: marshaling result: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}
