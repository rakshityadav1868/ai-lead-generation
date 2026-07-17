package provider

import (
	"context"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Orchestrator is the brain of the provider layer. Given one ICP it:
//
//  1. ROUTE   - asks the registry which providers serve each needed capability.
//  2. FAN-OUT - invokes them concurrently (one provider failing never blocks the
//     others; a provider is a best-effort source, never a hard dependency).
//  3. MERGE   - folds every provider's canonical output together.
//  4. DEDUPE  - collapses duplicate companies (by domain/LinkedIn/name) and
//     duplicate people (by LinkedIn/email/name+domain), unioning provenance.
//
// The result is a clean, deduplicated set of companies - each carrying the ICP-
// matched people that are the product's actual output. No company ever repeats.
type Orchestrator struct {
	reg    *Registry
	log    *slog.Logger
	// perProviderTimeout caps how long any single provider call may run so one
	// slow source can't stall the whole discovery.
	perProviderTimeout time.Duration
	// maxEmployees drops companies known to be larger than this headcount - big
	// companies don't buy from a young vendor, so surfacing them wastes budget.
	// 0 disables the filter. Companies with an unknown size are always kept.
	maxEmployees int
}

// NewOrchestrator builds an orchestrator over a populated registry.
func NewOrchestrator(reg *Registry, log *slog.Logger) *Orchestrator {
	if log == nil {
		log = slog.Default()
	}
	return &Orchestrator{reg: reg, log: log, perProviderTimeout: 90 * time.Second, maxEmployees: 1000}
}

// WithProviderTimeout overrides the per-provider call timeout.
func (o *Orchestrator) WithProviderTimeout(d time.Duration) *Orchestrator {
	if d > 0 {
		o.perProviderTimeout = d
	}
	return o
}

// WithMaxEmployees sets the headcount ceiling above which companies are dropped
// (0 disables the filter). Companies whose size is unknown are never dropped.
func (o *Orchestrator) WithMaxEmployees(n int) *Orchestrator {
	if n >= 0 {
		o.maxEmployees = n
	}
	return o
}

// Result is the orchestrator's deduplicated canonical output plus lightweight
// run metrics for observability.
type Result struct {
	Companies []Company
	People    []Person // flattened, deduped people across all companies
	Metrics   RunMetrics
}

// RunMetrics summarizes one orchestration for logging/telemetry.
type RunMetrics struct {
	ProvidersInvoked int
	ProviderErrors   int
	RawCompanies     int
	RawPeople        int
	MergedCompanies  int
	MergedPeople     int
	EstimatedCost    float64
	Duration         time.Duration
}

// capabilityPlan decides which capabilities to run for an ICP. People-first:
// the product surfaces people, so we always try SearchPeople; company search is
// additive context; enrichment capabilities run when the ICP carries seeds.
// Signal capabilities (LinkedIn/funding/hiring) are always attempted - providers
// that don't serve them simply aren't registered under them, so this is free.
func capabilityPlan(icp ICP) []Capability {
	caps := []Capability{SearchPeople, SearchCompanies}
	if len(icp.CompanyDomains) > 0 {
		caps = append(caps, FindDecisionMakers, EnrichCompany)
	}
	if len(icp.PersonURLs) > 0 || len(icp.PersonHandles) > 0 {
		caps = append(caps, EnrichPerson, FindEmails)
	}
	caps = append(caps, FindLinkedInSignals, FindFunding, FindHiringSignals)
	return caps
}

// Discover runs the full route → fan-out → merge → dedupe pipeline for one ICP.
func (o *Orchestrator) Discover(ctx context.Context, icp ICP) Result {
	start := time.Now()

	// 1. ROUTE - build the concrete (provider, capability) call set, de-duplicated
	// so we never call the same provider for the same capability twice.
	type call struct {
		p Provider
		c Capability
	}
	var calls []call
	seen := make(map[string]struct{})
	for _, c := range capabilityPlan(icp) {
		for _, p := range o.reg.Providers(c) {
			k := p.Name() + "|" + string(c)
			if _, ok := seen[k]; ok {
				continue
			}
			seen[k] = struct{}{}
			calls = append(calls, call{p: p, c: c})
		}
	}

	// 2. FAN-OUT - invoke every call concurrently, collecting results. A failing
	// provider is logged and skipped; it never aborts the run.
	var (
		mu       sync.Mutex
		rawCos   []Company
		rawPpl   []Person
		errCount int
		cost     float64
		wg       sync.WaitGroup
	)
	for _, cl := range calls {
		wg.Add(1)
		go func(p Provider, c Capability) {
			defer wg.Done()
			cctx, cancel := context.WithTimeout(ctx, o.perProviderTimeout)
			defer cancel()
			res, err := p.Fetch(cctx, FetchRequest{Capability: c, ICP: icp})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errCount++
				o.log.Debug("provider fetch failed",
					"provider", p.Name(), "capability", string(c), "error", err)
				return
			}
			// Stamp provenance so every record knows which provider produced it.
			for i := range res.Companies {
				res.Companies[i].Sources = append(res.Companies[i].Sources, p.Name())
			}
			for i := range res.People {
				res.People[i].Sources = append(res.People[i].Sources, p.Name())
			}
			rawCos = append(rawCos, res.Companies...)
			rawPpl = append(rawPpl, res.People...)
			cost += res.Cost
		}(cl.p, cl.c)
	}
	wg.Wait()

	// Fold any people returned at the top level (people-search providers) into
	// their company so companies remain the join key and no person floats free.
	rawCos = attachLooserPeople(rawCos, rawPpl)

	// 3 + 4. MERGE + DEDUPE.
	merged := mergeCompanies(rawCos)
	// 4b. Drop companies we KNOW are too big to buy (unknown-size companies stay).
	merged = o.dropOversizedCompanies(merged)
	merged = applyLimits(merged, icp)

	// Flatten deduped people for callers that want the person list directly.
	var flatPeople []Person
	for _, c := range merged {
		flatPeople = append(flatPeople, c.People...)
	}

	return Result{
		Companies: merged,
		People:    flatPeople,
		Metrics: RunMetrics{
			ProvidersInvoked: len(calls),
			ProviderErrors:   errCount,
			RawCompanies:     len(rawCos),
			RawPeople:        len(rawPpl),
			MergedCompanies:  len(merged),
			MergedPeople:     len(flatPeople),
			EstimatedCost:    cost,
			Duration:         time.Since(start),
		},
	}
}

// dropOversizedCompanies removes companies whose known headcount exceeds the
// configured ceiling. A company whose size is unknown (blank/unparseable) is
// always kept - the filter only ever removes companies we can positively confirm
// are too big, so it never silently discards the people-search's main output.
func (o *Orchestrator) dropOversizedCompanies(companies []Company) []Company {
	if o.maxEmployees <= 0 {
		return companies
	}
	out := companies[:0]
	dropped := 0
	for _, c := range companies {
		if n := lowerBoundEmployees(c.EmployeeSize); n > 0 && n > o.maxEmployees {
			dropped++
			continue
		}
		out = append(out, c)
	}
	if dropped > 0 {
		o.log.Info("dropped oversized companies", "dropped", dropped, "max_employees", o.maxEmployees)
	}
	return out
}

// lowerBoundEmployees parses the free-form EmployeeSize ("1001-5000", "5000+",
// "201-500", "12000") and returns the LOWER bound of the range, or 0 when it
// cannot be parsed. Using the lower bound means "501-1000" (lower 501) survives a
// 1000 ceiling while "1001-5000" (lower 1001) is dropped.
func lowerBoundEmployees(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	// Read the leading run of digits (with commas stripped).
	var digits []rune
	for _, r := range s {
		if r == ',' {
			continue
		}
		if r < '0' || r > '9' {
			break
		}
		digits = append(digits, r)
	}
	if len(digits) == 0 {
		return 0
	}
	n, err := strconv.Atoi(string(digits))
	if err != nil {
		return 0
	}
	return n
}

// attachLooserPeople folds top-level people (from people-search providers, which
// return a person list rather than nested-in-company) into a matching company.
// A person is matched to a company by EITHER a real domain (Apollo) OR a company
// LinkedIn URL (HarvestAPI), so the same org discovered by different providers
// converges onto one company. A company shell is created when none exists yet,
// carrying both keys so a later person on the other key still merges.
func attachLooserPeople(companies []Company, people []Person) []Company {
	if len(people) == 0 {
		return companies
	}
	// Index existing companies by every identity key they expose.
	byDomain := make(map[string]int, len(companies))
	byLinkedIn := make(map[string]int, len(companies))
	index := func(i int, c Company) {
		if d := NormalizeDomain(firstNonEmpty(c.Domain, c.Website)); d != "" {
			byDomain[d] = i
		}
		if l := canonicalLinkedIn(c.LinkedInURL); l != "" {
			byLinkedIn[l] = i
		}
	}
	for i, c := range companies {
		index(i, c)
	}

	for _, p := range people {
		dom := NormalizeDomain(p.CompanyDomain)
		li := canonicalLinkedIn(p.CompanyLinkedIn)

		// Try to attach to an already-seen company on either key.
		if dom != "" {
			if i, ok := byDomain[dom]; ok {
				companies[i].People = append(companies[i].People, p)
				// Backfill the LinkedIn key if this person supplied it.
				if li != "" && companies[i].LinkedInURL == "" {
					companies[i].LinkedInURL = p.CompanyLinkedIn
					byLinkedIn[li] = i
				}
				continue
			}
		}
		if li != "" {
			if i, ok := byLinkedIn[li]; ok {
				companies[i].People = append(companies[i].People, p)
				if dom != "" && NormalizeDomain(firstNonEmpty(companies[i].Domain, companies[i].Website)) == "" {
					companies[i].Domain = dom
					byDomain[dom] = i
				}
				continue
			}
		}

		// No match - create a shell carrying whatever keys we have.
		shell := Company{
			Name:        p.CompanyName,
			LinkedInURL: p.CompanyLinkedIn,
			People:      []Person{p},
			Sources:     p.Sources,
		}
		if dom != "" {
			shell.Domain = dom
		}
		companies = append(companies, shell)
		index(len(companies)-1, shell)
	}
	return companies
}

// applyLimits enforces the ICP's MaxCompanies / MaxPeople ceilings after dedupe,
// keeping the highest-confidence companies and people first so a free-tier
// budget surfaces the best leads, not an arbitrary slice.
func applyLimits(companies []Company, icp ICP) []Company {
	// Highest-confidence companies first.
	sort.SliceStable(companies, func(i, j int) bool {
		return companies[i].Confidence > companies[j].Confidence
	})
	if icp.MaxCompanies > 0 && len(companies) > icp.MaxCompanies {
		companies = companies[:icp.MaxCompanies]
	}
	if icp.MaxPeople > 0 {
		remaining := icp.MaxPeople
		for i := range companies {
			sort.SliceStable(companies[i].People, func(a, b int) bool {
				return companies[i].People[a].Confidence > companies[i].People[b].Confidence
			})
			if len(companies[i].People) > remaining {
				companies[i].People = companies[i].People[:max(remaining, 0)]
			}
			remaining -= len(companies[i].People)
			if remaining < 0 {
				remaining = 0
			}
		}
	}
	return companies
}
