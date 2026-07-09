package people

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// Engine is the People Discovery + Enrichment engine (Phases 3 & 4). It makes
// zero LLM calls.
type Engine struct {
	cfg        Config
	logger     *slog.Logger
	fetcher    gather.Fetcher
	discoverer *Discoverer
	memory     *Memory
}

// NewEngine builds a production engine. When cfg.Fetcher is nil a gather HTTP
// fetcher is created; when cfg.Sources is nil the default priority source set
// is built from that fetcher.
func NewEngine(cfg Config, logger *slog.Logger) (*Engine, error) {
	if logger == nil {
		logger = slog.Default()
	}
	if cfg.StateDir == "" {
		cfg.StateDir = ".people"
	}
	if cfg.MaxPagesPerCompany <= 0 {
		cfg.MaxPagesPerCompany = 6
	}
	fetcher := cfg.Fetcher
	if fetcher == nil {
		f, err := gather.NewHTTPFetcher(cfg.FetchTimeout)
		if err != nil {
			return nil, fmt.Errorf("people: init fetcher: %w", err)
		}
		fetcher = f
	}
	roles := cfg.Roles
	if len(roles) == 0 {
		roles = DefaultRoles
	}
	searcher := cfg.Searcher
	if searcher == nil {
		searcher = search.New(5)
	}
	sources := cfg.Sources
	if sources == nil {
		sources = DefaultSources(fetcher, searcher, cfg.MaxPagesPerCompany)
	}
	return &Engine{
		cfg:        cfg,
		logger:     logger,
		fetcher:    fetcher,
		discoverer: NewDiscoverer(sources, roles),
		memory:     LoadMemory(cfg.StateDir),
	}, nil
}

// Run discovers + enriches people for every input company, honouring the
// memory/TTL cache. It is safe to run for many companies concurrently.
func (e *Engine) Run(ctx context.Context, inputs []CompanyInput) (*PeopleResult, error) {
	start := time.Now()
	metrics := &Metrics{CompaniesIn: len(inputs)}
	now := time.Now().UTC()

	results := make([]CompanyPeople, len(inputs))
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
	e.logger.Info("people_discovery_workload",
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
				cp := e.discoverOne(ctx, in, now)
				results[idx] = cp

				if err := e.memory.Record(in, cp); err != nil {
					e.logger.Error("people_memory_record_failed", "company", in.CompanyName, "error", err)
				}

				metricsMu.Lock()
				metrics.Processed++
				metrics.PeopleFound += len(cp.People)
				for _, p := range cp.People {
					if p.Enrichment != nil {
						metrics.PeopleEnriched++
					}
				}
				if cp.Status == "error" {
					metrics.Errored++
				} else if len(cp.People) == 0 {
					metrics.CompaniesNoResult++
				}
				metricsMu.Unlock()

				e.logger.Info("company_people_finalized",
					"company", in.CompanyName, "status", cp.Status, "people", len(cp.People))
			}
		}()
	}
	for _, idx := range toProcess {
		jobs <- idx
	}
	close(jobs)
	wg.Wait()

	if err := e.memory.Save(); err != nil {
		e.logger.Error("people_memory_save_failed", "error", err)
	}

	metrics.Duration = time.Since(start)

	final := make([]CompanyPeople, 0, len(results))
	for _, cp := range results {
		if cp.CompanyID != "" {
			final = append(final, cp)
		}
	}
	return &PeopleResult{Companies: final, Metrics: metrics, GeneratedAt: now}, nil
}

// discoverOne runs discovery + deterministic enrichment for a single company.
func (e *Engine) discoverOne(ctx context.Context, in CompanyInput, now time.Time) CompanyPeople {
	cp := CompanyPeople{
		CompanyID:    in.CompanyID,
		CompanyName:  in.CompanyName,
		Website:      in.Website,
		DiscoveredAt: now,
	}
	if in.Website == "" && in.LinkedInURL == "" {
		cp.Status = "no_website"
		return cp
	}

	found, tried := e.discoverer.Discover(ctx, in)
	cp.SourcesTried = tried

	// Enrich each person deterministically, reusing the company pages once.
	pages := e.gatherCompanyPages(ctx, in.Website)
	for i := range found {
		Enrich(ctx, e.fetcher, &found[i], in.CompanyName, pages)
	}

	// §6 incremental update: merge with the prior cached people (if any) so a
	// re-discovery preserves confirmed people and only inserts the delta, rather
	// than rebuilding the company from scratch.
	if prior, ok := e.memory.LoadArtifact(in.CompanyID); ok && len(prior.People) > 0 {
		merged, ms := mergeCompanyPeople(in.CompanyID, prior.People, found, now)
		found = merged
		e.logger.Info("people_incremental_merge",
			"company", in.CompanyName,
			"refreshed", ms.Refreshed, "inserted", ms.Inserted, "carried", ms.Carried)
	}

	if len(found) == 0 {
		cp.Status = "no_people"
		return cp
	}
	cp.People = found
	cp.Status = "ok"
	return cp
}

// gatherCompanyPages fetches the homepage + about/team pages once so per-person
// enrichment can share them instead of re-fetching.
func (e *Engine) gatherCompanyPages(ctx context.Context, website string) []*gather.FetchedPage {
	if website == "" || e.fetcher == nil {
		return nil
	}
	var pages []*gather.FetchedPage
	seen := make(map[string]bool)
	add := func(p *gather.FetchedPage) {
		if p == nil {
			return
		}
		k := normURL(p.URL)
		if k == "" || seen[k] {
			return
		}
		seen[k] = true
		pages = append(pages, p)
	}
	if home, err := e.fetcher.Fetch(ctx, website); err == nil {
		add(home)
	}
	for _, p := range append(append([]string{}, teamPaths...), aboutPaths...) {
		if len(pages) >= e.cfg.MaxPagesPerCompany {
			break
		}
		if joined := joinURLPath(website, p); joined != "" {
			if page, err := e.fetcher.Fetch(ctx, joined); err == nil {
				add(page)
			}
		}
	}
	return pages
}

// CompaniesFromGraph reads candidate-company nodes (written by
// discovery.PersistCandidate) into CompanyInputs, so the people stage can run
// directly off a discovery/pipeline knowledge graph. Output is sorted for
// deterministic ordering.
func CompaniesFromGraph(g *graph.KnowledgeGraph) []CompanyInput {
	if g == nil {
		return nil
	}
	var inputs []CompanyInput
	for _, node := range g.GetNodesByType(graph.NodeTypeCandidateCompany) {
		name := node.Properties["name"]
		if name == "" {
			name = node.CanonicalName
		}
		inputs = append(inputs, CompanyInput{
			CompanyID:   node.Properties["linkedin_url"], // matches PersistCandidate's node key
			CompanyName: name,
			Website:     node.Properties["website"],
			LinkedInURL: node.Properties["linkedin_url"],
		})
	}
	sort.Slice(inputs, func(i, j int) bool { return inputs[i].CompanyID < inputs[j].CompanyID })
	return inputs
}

// Save writes the run result to a JSON artifact (people-results.json).
func Save(path string, result *PeopleResult) error {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return fmt.Errorf("people: marshaling result: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}

// Load reads a people-results.json artifact (used by the AI Qualification
// stage's standalone command).
func Load(path string) (*PeopleResult, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var result PeopleResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("people: parsing %s: %w", path, err)
	}
	return &result, nil
}
