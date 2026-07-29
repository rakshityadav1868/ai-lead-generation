package clay

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// CompanyHit is one firmographic row from Clay companies search.
// Description is the key quality signal for ICP company-fit.
type CompanyHit struct {
	Name         string
	Description  string
	Industry     string
	SizeLabel    string
	EmployeeCount int
	HQCountry    string
	Domain       string
	LinkedInURL  string
}

// companyFirstEnabled is the default product path: search ICP companies first
// (with description), drop bad cos, then pull ICP-title people only at survivors.
// Set CLAY_COMPANY_FIRST=0 to force legacy people-first search.
func companyFirstEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("CLAY_COMPANY_FIRST")))
	if v == "0" || v == "false" || v == "off" || v == "no" {
		return false
	}
	// Default ON — company-first saves people-search credits on rejected cos.
	return true
}

// peopleFirstFallbackEnabled is OFF by default. Title+industry people search
// flooded wrong-fit companies (~319 → gate keeps ~2). Only enable when the
// Clay companies API is unavailable on the plan.
func peopleFirstFallbackEnabled() bool {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("CLAY_PEOPLE_FIRST_FALLBACK")))
	return v == "1" || v == "true" || v == "on" || v == "yes"
}

// CompanyFirstEnabledForTest exposes companyFirstEnabled for tests / server.
func CompanyFirstEnabledForTest() bool { return companyFirstEnabled() }

// Fast Clay-only discovery (product path):
//
//	FIND COMPANIES ≈ people keep target (~35–50, hard cap one Clay page ≤50)
//	→ company-fit (Clay description + exclusions/competitors; buyers only)
//	→ ONE person per surviving company → stop once keep 40–50 filled
//
// No 300–1000 top-of-funnel walk. No scrape/Chrome. Gate stays strict.
const (
	// CompanyBatchSizeDefault is how many companies to request per Clay page.
	// Product pulls one page (≤50); batch helper stays for OnPeopleBatch hooks.
	CompanyBatchSizeDefault = 50
	MinCompanyBatch         = 20
	MaxCompanyBatch         = 50
	// MaxCompanyPull is the hard ceiling for companies in one discovery run
	// (one Clay companies page). Env may lower; product never exceeds 50.
	MaxCompanyPull = 50
	// Product keep target after strict gate (1 person per company).
	DefaultKeepLeads = 50
	MinKeepLeads     = 40
	// Back-compat names used by tests / budget helpers.
	MinCompanyPull     = MinCompanyBatch
	DefaultCompanyPull = CompanyBatchSizeDefault
)

func companyBatchSize() int {
	n := CompanyBatchSizeDefault
	if v := strings.TrimSpace(os.Getenv("CLAY_COMPANY_BATCH")); v != "" {
		if x, err := strconv.Atoi(v); err == nil && x > 0 {
			n = x
		}
	}
	if n < MinCompanyBatch {
		n = MinCompanyBatch
	}
	if n > MaxCompanyBatch {
		n = MaxCompanyBatch
	}
	// Never exceed product company ceiling.
	if n > MaxCompanyPull {
		n = MaxCompanyPull
	}
	return n
}

func companyFirstMaxCompanies() int {
	// Hard ceiling for one run (Clay free ~50/page). Not "2× leads".
	n := MaxCompanyPull
	if v := strings.TrimSpace(os.Getenv("CLAY_COMPANY_MAX")); v != "" {
		if x, err := strconv.Atoi(v); err == nil && x > 0 {
			n = x
		}
	}
	if n > MaxCompanyPull {
		n = MaxCompanyPull // product: stay within one companies search page
	}
	if n < MinCompanyPull {
		n = MinCompanyPull
	}
	return n
}

// companyFirstPeoplePerCompany is hard-locked to ONE.
func companyFirstPeoplePerCompany() int {
	_ = os.Getenv("CLAY_PEOPLE_PER_COMPANY")
	return 1
}

// companySearchBudget = how many companies to pull before fitting people.
// Want 40–50 leads → search ~40–50 companies (NOT 400). Drops happen in-stream:
// we stop as soon as we have keepLimit people — we do not pre-multiply by 2×–8×.
func companySearchBudget(keepLimit, configuredMax int) int {
	if keepLimit <= 0 {
		keepLimit = DefaultKeepLeads
	}
	// Same order as people target; slight pad only if limit is tiny.
	need := keepLimit
	if need < MinCompanyPull {
		need = MinCompanyPull
	}
	if configuredMax <= 0 {
		configuredMax = MaxCompanyPull
	}
	if need > configuredMax {
		need = configuredMax
	}
	if need > MaxCompanyPull {
		need = MaxCompanyPull
	}
	return need
}

// KeepLeadsTarget returns the product 40–50 keep window (capped at 50).
func KeepLeadsTarget(requested int) int {
	if requested <= 0 {
		return DefaultKeepLeads
	}
	if requested < MinKeepLeads {
		return DefaultKeepLeads
	}
	if requested > DefaultKeepLeads {
		return DefaultKeepLeads
	}
	return requested
}

// CompanyFirstStats is logged every discovery run (acceptance criteria).
type CompanyFirstStats struct {
	CompaniesPulled    int `json:"companies_pulled"`
	CompaniesQualified int `json:"companies_qualified"`
	CompaniesDropped   int `json:"companies_dropped"`
	CompetitorsFlagged int `json:"competitors_flagged"`
	PeoplePulled       int `json:"people_pulled"`
	BatchesRun         int `json:"batches_run"`
}

// CompanySearchBudgetForTest exposes companySearchBudget for unit tests.
func CompanySearchBudgetForTest(limit, configuredMax int) int {
	return companySearchBudget(limit, configuredMax)
}

// PeopleBatchHook is called after each micro-batch finds people (pre-final-gate).
// Used to qualify + ingest into Contacts so the UI fills while the next batch runs.
type PeopleBatchHook func(batch []PersonLead)

// CompanyFirstOpts configures account-first discovery.
type CompanyFirstOpts struct {
	SkipCompetitors CompanySkipSet
	// OnPeopleBatch fires after each 20–30 company batch yields people.
	// Safe to gate + DB-ingest here so Contacts update mid-run.
	OnPeopleBatch PeopleBatchHook
}

// SearchCompanyFirst is the product discovery path (account-first, small budget):
//
//	FIND COMPANIES (≈ keep target, ≤50)
//	stream: qualify co (Clay description + competitor/exclusion) → 1 person/co
//	stop at keep 40–50; optional OnPeopleBatch for mid-run UI
//
// Never softens the gate. Never 2+ people from one company.
func (c *PublicClient) SearchCompanyFirst(ctx context.Context, exp *ExportRequest, limit int) ([]PersonLead, error) {
	leads, _, err := c.SearchCompanyFirstWithStats(ctx, exp, limit, nil)
	return leads, err
}

// CompanySkipSet names/domains to skip for people-pull (competitors).
type CompanySkipSet map[string]bool // lowercased company name or domain

// SearchCompanyFirstWithStats is SearchCompanyFirst plus funnel counters.
func (c *PublicClient) SearchCompanyFirstWithStats(
	ctx context.Context,
	exp *ExportRequest,
	limit int,
	skipCompetitors CompanySkipSet,
) ([]PersonLead, CompanyFirstStats, error) {
	return c.SearchCompanyFirstWithOpts(ctx, exp, limit, CompanyFirstOpts{
		SkipCompetitors: skipCompetitors,
	})
}

// SearchCompanyFirstWithOpts is the full small-budget company-first path.
func (c *PublicClient) SearchCompanyFirstWithOpts(
	ctx context.Context,
	exp *ExportRequest,
	limit int,
	opts CompanyFirstOpts,
) ([]PersonLead, CompanyFirstStats, error) {
	var stats CompanyFirstStats
	if c == nil || c.APIKey == "" {
		return nil, stats, fmt.Errorf("clay: public API key empty")
	}
	limit = KeepLeadsTarget(limit)
	if exp == nil {
		return nil, stats, fmt.Errorf("clay: export request is nil")
	}

	batchSize := companyBatchSize()
	maxCos := companySearchBudget(limit, companyFirstMaxCompanies())
	_ = companyFirstPeoplePerCompany()

	base := companyFiltersFromExport(exp)
	variants := companyFilterVariants(base, exp)
	if len(variants) == 0 {
		variants = []map[string]any{sanitizeCompanyFilters(base)}
	}

	icp := CriteriaFromExport(exp)
	seenLI := map[string]bool{}
	seenCompany := map[string]bool{} // ONE person max per company
	seenCosPull := map[string]bool{} // company dedupe across batches
	var all []PersonLead
	fitPassed := 0
	fitDropped := 0
	competitorsSkipped := 0

	titles := icpTitlePriority(exp)
	if len(titles) > 5 {
		titles = titles[:5]
	}

	// Prefer icp_match for fill at known-good cos (no recency filter), then
	// job_change for boost. Hiring is optional top-up later.
	kinds := []string{signalstore.KindICPMatch, signalstore.KindJobChange}
	if exp != nil && len(exp.Queries) > 0 {
		var filtered []string
		for _, k := range signalKindsToSearch(exp) {
			if k == signalstore.KindHiring {
				continue
			}
			filtered = append(filtered, k)
		}
		// Put icp_match before job_change for company-scoped fill rate.
		var ordered []string
		for _, prefer := range []string{signalstore.KindICPMatch, signalstore.KindJobChange} {
			for _, k := range filtered {
				if k == prefer {
					ordered = append(ordered, k)
				}
			}
		}
		for _, k := range filtered {
			found := false
			for _, o := range ordered {
				if o == k {
					found = true
					break
				}
			}
			if !found {
				ordered = append(ordered, k)
			}
		}
		if len(ordered) > 0 {
			kinds = ordered
		}
	}

	slog.Info("clay company-first: small-budget pipeline start",
		"batch_size", batchSize,
		"keep_leads", limit,
		"max_companies", maxCos,
		"variants", len(variants))

	variantIdx := 0
	t0 := time.Now()

	// Stream: pull ≤ maxCos companies (usually one page) → fit → 1 person/co →
	// stop at keep target. Never walk 300–1000 firms.
	for len(all) < limit && stats.CompaniesPulled < maxCos && variantIdx < len(variants) {
		if err := ctx.Err(); err != nil {
			if len(all) > 0 {
				break
			}
			return nil, stats, fmt.Errorf("clay: company-first cancelled: %w", err)
		}

		need := batchSize
		if rem := maxCos - stats.CompaniesPulled; rem < need {
			need = rem
		}
		if need <= 0 {
			break
		}

		batchCos, nextIdx, err := c.pullNextCompanyBatch(ctx, variants, variantIdx, seenCosPull, need)
		variantIdx = nextIdx
		if err != nil && len(batchCos) == 0 {
			if len(all) > 0 {
				slog.Warn("clay company-first: batch pull error, keeping partial",
					"err", err.Error(), "people_so_far", len(all))
				break
			}
			return nil, stats, fmt.Errorf("clay: company-first search: %w", err)
		}
		if len(batchCos) == 0 {
			if variantIdx >= len(variants) {
				break
			}
			continue
		}
		stats.CompaniesPulled += len(batchCos)
		stats.BatchesRun++

		slog.Info("clay company-first: batch pulled",
			"batch", stats.BatchesRun,
			"cos_in_batch", len(batchCos),
			"companies_pulled_total", stats.CompaniesPulled,
			"people_so_far", len(all),
			"keep_target", limit)

		// Qualify first (rules only, fast) — never people-search competitors/non-fit.
		var survivors []CompanyHit
		for _, co := range batchCos {
			coKey := strings.ToLower(strings.TrimSpace(co.Name))
			if coKey == "" || seenCompany[coKey] {
				continue
			}
			if !QualifyCompany(icp, co) {
				if competitorCompanyHit(icp, co) {
					competitorsSkipped++
				}
				fitDropped++
				seenCompany[coKey] = true
				continue
			}
			if opts.SkipCompetitors != nil && (opts.SkipCompetitors[coKey] ||
				(co.Domain != "" && opts.SkipCompetitors[strings.ToLower(strings.TrimSpace(co.Domain))])) {
				competitorsSkipped++
				seenCompany[coKey] = true
				continue
			}
			fitPassed++
			survivors = append(survivors, co)
		}

		// People search survivors with bounded concurrency (fast, still 1/co).
		var batchPeople []PersonLead
		var peMu sync.Mutex
		const peopleWorkers = 6
		for _, kind := range kinds {
			if len(all)+len(batchPeople) >= limit || len(survivors) == 0 {
				break
			}
			if err := ctx.Err(); err != nil {
				break
			}
			sem := make(chan struct{}, peopleWorkers)
			var wg sync.WaitGroup
			for _, co := range survivors {
				peMu.Lock()
				done := len(all)+len(batchPeople) >= limit
				coKey := strings.ToLower(strings.TrimSpace(co.Name))
				already := seenCompany[coKey]
				peMu.Unlock()
				if done || already {
					continue
				}
				wg.Add(1)
				go func(co CompanyHit, kind string) {
					defer wg.Done()
					if ctx.Err() != nil {
						return
					}
					sem <- struct{}{}
					defer func() { <-sem }()
					// Local seenLI copy under lock so concurrent title searches dedupe.
					peMu.Lock()
					localSeen := make(map[string]bool, len(seenLI))
					for k, v := range seenLI {
						localSeen[k] = v
					}
					peMu.Unlock()
					p, found := c.bestPersonAtCompany(ctx, exp, co, kind, titles, icp, localSeen)
					if !found {
						return
					}
					peMu.Lock()
					defer peMu.Unlock()
					coKey := strings.ToLower(strings.TrimSpace(co.Name))
					if seenCompany[coKey] || len(all)+len(batchPeople) >= limit {
						return
					}
					// Merge LinkedIn URLs seen by this worker (already stamped in localSeen).
					for k, v := range localSeen {
						if v {
							seenLI[k] = true
						}
					}
					seenCompany[coKey] = true
					batchPeople = append(batchPeople, p)
				}(co, kind)
			}
			wg.Wait()
		}

		if len(batchPeople) > 0 {
			// Mid-run hook: gate+ingest so Contacts UI fills while next batch pulls.
			if opts.OnPeopleBatch != nil {
				opts.OnPeopleBatch(batchPeople)
			}
			all = append(all, batchPeople...)
			slog.Info("clay company-first: batch people ready",
				"batch", stats.BatchesRun,
				"batch_people", len(batchPeople),
				"people_total", len(all),
				"keep_target", limit,
				"elapsed_s", int(time.Since(t0).Seconds()))
		} else {
			slog.Info("clay company-first: batch yielded 0 people",
				"batch", stats.BatchesRun,
				"cos_in_batch", len(batchCos),
				"fit_so_far", fitPassed,
				"competitors_skipped", competitorsSkipped)
		}

		// Early stop: filled keep window — do not pull more company pages.
		if len(all) >= limit {
			break
		}
	}

	// Optional hiring top-up: still one person per company.
	if len(all) < limit && wantsHiringSignal(exp) {
		remaining := limit - len(all)
		hired, herr := c.SearchHiringLeads(ctx, exp, remaining, seenLI)
		if herr == nil {
			for _, p := range hired {
				coKey := strings.ToLower(strings.TrimSpace(p.CompanyName))
				if coKey != "" && seenCompany[coKey] {
					continue
				}
				dec := QualifyLead(icp, p)
				if !dec.Qualified {
					continue
				}
				if coKey != "" {
					seenCompany[coKey] = true
				}
				all = append(all, p)
				if len(all) >= limit {
					break
				}
			}
		}
	}

	stats.CompaniesQualified = fitPassed
	stats.CompaniesDropped = fitDropped
	stats.CompetitorsFlagged = competitorsSkipped
	stats.PeoplePulled = len(all)

	slog.Info("clay company-first: pipeline done",
		"batches", stats.BatchesRun,
		"companies_pulled", stats.CompaniesPulled,
		"companies_qualified", fitPassed,
		"people_pulled", len(all),
		"elapsed_s", int(time.Since(t0).Seconds()))

	if len(all) == 0 {
		return nil, stats, fmt.Errorf("clay: company-first: %d companies passed fit but 0 ICP-title people found (searched %d across %d batches)", fitPassed, stats.CompaniesPulled, stats.BatchesRun)
	}
	return CapLeads(all, limit), stats, nil
}

// pullNextCompanyBatch runs the next filter variant(s) until `need` new companies
// are collected (or variants exhausted). Advances variantIdx.
func (c *PublicClient) pullNextCompanyBatch(
	ctx context.Context,
	variants []map[string]any,
	variantIdx int,
	seen map[string]bool,
	need int,
) (hits []CompanyHit, nextIdx int, err error) {
	if need <= 0 {
		return nil, variantIdx, nil
	}
	if need > maxResultsPerSearch() {
		need = maxResultsPerSearch()
	}
	var lastErr error
	// At most a few variants per micro-batch so we return quickly.
	tries := 0
	for variantIdx < len(variants) && len(hits) < need && tries < 3 {
		tries++
		filters := sanitizeCompanyFilters(variants[variantIdx])
		variantIdx++
		searchID, serr := c.createSearch(ctx, "companies", filters)
		if serr != nil {
			lastErr = serr
			if strings.Contains(serr.Error(), "400") || strings.Contains(strings.ToLower(serr.Error()), "filter") {
				soft := copyFilters(filters)
				delete(soft, "description_keywords")
				searchID, serr = c.createSearch(ctx, "companies", soft)
				if serr != nil {
					delete(soft, "industries")
					searchID, serr = c.createSearch(ctx, "companies", soft)
				}
			}
			if serr != nil {
				lastErr = serr
				continue
			}
		}
		want := need - len(hits)
		page, _, rerr := c.runSearch(ctx, searchID, want)
		if rerr != nil {
			lastErr = rerr
			if isPlanLimitErr(rerr) {
				for _, small := range []int{10, 6, 3, 1} {
					if small >= want {
						continue
					}
					page, _, rerr = c.runSearch(ctx, searchID, small)
					if rerr == nil {
						break
					}
					lastErr = rerr
				}
			}
			if rerr != nil {
				continue
			}
		}
		for _, hit := range mapClayCompanyRecords(page) {
			key := strings.ToLower(strings.TrimSpace(hit.LinkedInURL))
			if key == "" {
				key = strings.ToLower(strings.TrimSpace(hit.Domain + "|" + hit.Name))
			}
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			hits = append(hits, hit)
			if len(hits) >= need {
				break
			}
		}
	}
	if len(hits) == 0 && lastErr != nil {
		return nil, variantIdx, lastErr
	}
	return hits, variantIdx, nil
}

// icpTitlePriority returns ICP titles in order of preference (index 0 = best).
func icpTitlePriority(exp *ExportRequest) []string {
	if exp == nil || len(exp.Titles) == 0 {
		return []string{"VP Sales", "Head of Sales", "CRO", "Founder"}
	}
	var out []string
	seen := map[string]bool{}
	for _, t := range exp.Titles {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		low := strings.ToLower(t)
		if seen[low] {
			continue
		}
		seen[low] = true
		out = append(out, t)
	}
	if len(out) == 0 {
		return []string{"VP Sales", "Head of Sales"}
	}
	return out
}

// bestPersonAtCompany returns exactly ONE person at co: highest-priority ICP
// title match among people found at that company. Never returns a second person.
func (c *PublicClient) bestPersonAtCompany(
	ctx context.Context,
	exp *ExportRequest,
	co CompanyHit,
	signalKind string,
	titles []string,
	icp ICPCriteria,
	seenLI map[string]bool,
) (PersonLead, bool) {
	if len(titles) == 0 {
		titles = icpTitlePriority(exp)
	}
	// One company-scoped people search with all ICP titles (fill rate), pick best.
	people, err := c.peopleAtCompanyWithTitles(ctx, exp, co.Name, signalKind, titles, 8, seenLI)
	if err != nil || len(people) == 0 {
		return PersonLead{}, false
	}
	// Prefer people whose title matches earlier ICP titles.
	bestScore := -1
	var best PersonLead
	for _, p := range people {
		stampCompanyHit(&p, co)
		// Company already passed QualifyCompany (industry/size/region/exclude/proxy).
		if exp != nil && len(exp.Titles) > 0 && !titleMatchesICP(p.Title, exp.Titles) {
			continue
		}
		if nt := needTriggerMatch(icp, p); !nt.OK && !nt.Skip {
			continue
		}
		if nt := needTriggerMatch(icp, p); nt.Skip &&
			(len(usableNeedTriggers(icp.NeedTriggers)) > 0 ||
				len(usableNeedTriggers(icp.ObservableProxies)) > 0) {
			// Clay About missing while triggers required — fail-closed.
			continue
		}
		score := titlePriorityScore(p.Title, titles)
		if score > bestScore {
			bestScore = score
			if strings.TrimSpace(p.Snippet) == "" || strings.HasPrefix(p.Snippet, "Clay") {
				p.Snippet = companyFirstSnippet(signalKind, p.Title, co)
			}
			best = p
		}
	}
	if bestScore < 0 {
		return PersonLead{}, false
	}
	return best, true
}

// titlePriorityScore ranks person titles against ordered ICP titles (higher = better).
// Index 0 of titles is best match.
func titlePriorityScore(personTitle string, icpTitles []string) int {
	pt := strings.ToLower(strings.TrimSpace(personTitle))
	if pt == "" || len(icpTitles) == 0 {
		return 0
	}
	n := len(icpTitles)
	for i, t := range icpTitles {
		t = strings.ToLower(strings.TrimSpace(t))
		if t == "" {
			continue
		}
		if pt == t || strings.Contains(pt, t) || strings.Contains(t, pt) {
			return n - i // earlier ICP title → higher score
		}
		// Token overlap for "VP of Finance" vs "VP Finance".
		toks := strings.Fields(t)
		hits := 0
		for _, tok := range toks {
			tok = strings.Trim(tok, ".,")
			if len(tok) < 3 || tok == "of" || tok == "and" || tok == "the" {
				continue
			}
			if strings.Contains(pt, tok) {
				hits++
			}
		}
		if hits >= 2 {
			return n - i
		}
	}
	// titleMatchesICP already passed — weak positive.
	return 1
}

func wantsHiringSignal(exp *ExportRequest) bool {
	if exp == nil {
		return false
	}
	for _, q := range exp.Queries {
		if NormalizeSignalKind(q.SignalKind) == signalstore.KindHiring {
			return true
		}
	}
	// Empty queries → product default includes hiring in people-first; company-first
	// only adds hiring when explicitly listed to avoid noisy job-search fallbacks.
	return false
}

func companyFirstSnippet(kind, title string, co CompanyHit) string {
	kind = NormalizeSignalKind(kind)
	label := signalstore.SignalLabel(kind)
	if label == "" {
		label = kind
	}
	coName := strings.TrimSpace(co.Name)
	if coName == "" {
		coName = "company"
	}
	// Keep short for UI.
	ind := strings.TrimSpace(co.Industry)
	if ind != "" {
		return fmt.Sprintf("%s · ICP company %s (%s) · %s", label, coName, ind, strings.TrimSpace(title))
	}
	return fmt.Sprintf("%s · ICP company %s · %s", label, coName, strings.TrimSpace(title))
}

func stampCompanyHit(p *PersonLead, co CompanyHit) {
	if p == nil {
		return
	}
	if strings.TrimSpace(p.CompanyName) == "" {
		p.CompanyName = co.Name
	}
	if strings.TrimSpace(co.Description) != "" {
		p.CompanyDescription = co.Description
	}
	if strings.TrimSpace(co.Industry) != "" {
		p.CompanyIndustry = co.Industry
	}
	if co.EmployeeCount > 0 {
		p.CompanyEmployeeCount = co.EmployeeCount
	}
	if strings.TrimSpace(co.SizeLabel) != "" {
		p.CompanySizeLabel = co.SizeLabel
	}
	if strings.TrimSpace(co.HQCountry) != "" {
		p.CompanyHQCountry = co.HQCountry
	}
	if strings.TrimSpace(co.Domain) != "" {
		p.CompanyDomain = co.Domain
	}
	if strings.TrimSpace(co.LinkedInURL) != "" {
		p.CompanyLinkedInURL = co.LinkedInURL
	}
}

// QualifyCompany runs company-fit only (no person title/signal).
// Used after companies search so we never spend people credits on bad cos.
// Competitors / exclusions / same-product sellers fail here (buyers only).
// When need_triggers / observable_proxies are configured, About must be present
// and match (fail-closed) — same policy as person-level needTriggerMatch.
func QualifyCompany(icp ICPCriteria, co CompanyHit) bool {
	stub := PersonLead{
		CompanyName:          co.Name,
		CompanyDomain:        co.Domain,
		CompanyIndustry:      co.Industry,
		CompanyDescription:   co.Description,
		CompanyEmployeeCount: co.EmployeeCount,
		CompanySizeLabel:     co.SizeLabel,
		CompanyHQCountry:     co.HQCountry,
		CompanyLinkedInURL:   co.LinkedInURL,
		// Dummy person fields so notExcluded still runs on company name.
		Title: "VP Sales",
		Name:  "CompanyGate",
	}
	// Hard block competitors / exclusions first (name, domain, URL).
	if !notExcluded(icp, stub).OK {
		return false
	}
	// Clay description sells the same product category as the user → competitor,
	// not a buyer (Chargebee vs Alguna-style). Rules-only, no network.
	if isCompetitorProductSeller(icp, stub) {
		return false
	}
	if !industryMatch(icp, stub).OK {
		return false
	}
	if !sizeMatch(icp, stub).OK {
		return false
	}
	if !regionMatch(icp, stub).OK {
		return false
	}
	// Account-first quality (fail-closed): when need_triggers / proxies are
	// configured, Clay About must be present AND match. Empty description is
	// NOT firmographic-OK — skip people search (saves credits + latency) and
	// never keep title-only wrong-fit cos.
	hasNeedConfig := len(usableNeedTriggers(icp.NeedTriggers)) > 0 ||
		len(usableNeedTriggers(icp.ObservableProxies)) > 0 ||
		len(usableNeedTriggers(icp.EndMarkets)) > 0
	if hasNeedConfig {
		if strings.TrimSpace(co.Description) == "" {
			return false
		}
		if nt := needTriggerMatch(icp, stub); !nt.OK {
			return false
		}
	}
	return true
}

// competitorCompanyHit is true when co is an explicit competitor/exclusion or
// a same-product seller (used for funnel competitor_flagged counters).
func competitorCompanyHit(icp ICPCriteria, co CompanyHit) bool {
	stub := PersonLead{
		CompanyName:        co.Name,
		CompanyDomain:      co.Domain,
		CompanyDescription: co.Description,
		CompanyLinkedInURL: co.LinkedInURL,
		Title:              "VP Sales",
		Name:               "CompanyGate",
	}
	if !notExcluded(icp, stub).OK {
		return true
	}
	return isCompetitorProductSeller(icp, stub)
}

// SearchCompanies pulls Clay company rows for the ICP (description included).
// Product path: one page ≤50 (order of people keep target). Not a wide funnel.
func (c *PublicClient) SearchCompanies(ctx context.Context, exp *ExportRequest, limit int) ([]CompanyHit, error) {
	if c == nil || c.APIKey == "" {
		return nil, fmt.Errorf("clay: public API key empty")
	}
	if limit <= 0 {
		limit = DefaultMaxLeads
	}
	if limit > MaxCompanyPull {
		limit = MaxCompanyPull
	}

	base := companyFiltersFromExport(exp)
	// Clay Public API filters-mode enum is only "people" | "companies" (plural).
	// Never send "company" — API returns 400 invalid enum.
	filterVariants := companyFilterVariants(base, exp)
	seen := map[string]bool{}
	var all []CompanyHit
	var lastErr error
	perSearch := maxResultsPerSearch()
	slog.Info("clay SearchCompanies",
		"limit", limit, "variants", len(filterVariants), "per_search", perSearch)

	for vi, filters := range filterVariants {
		if len(all) >= limit {
			break
		}
		// Never send people-only keys on companies search (Clay 400).
		filters = sanitizeCompanyFilters(filters)
		slog.Info("clay companies variant",
			"i", vi+1, "of", len(filterVariants), "have", len(all), "need", limit)
		searchID, err := c.createSearch(ctx, "companies", filters)
		if err != nil {
			lastErr = err
			if strings.Contains(err.Error(), "400") || strings.Contains(strings.ToLower(err.Error()), "filter") {
				// Soft-retry: drop keywords first, then industry.
				soft := copyFilters(filters)
				delete(soft, "description_keywords")
				delete(soft, "company_keywords")
				delete(soft, "company_name_keywords")
				searchID, err = c.createSearch(ctx, "companies", soft)
				if err != nil {
					delete(soft, "industries")
					delete(soft, "company_industries_include")
					delete(soft, "industries_include")
					searchID, err = c.createSearch(ctx, "companies", soft)
				}
				if err != nil {
					lastErr = err
					continue
				}
			} else {
				continue
			}
		}
		need := limit - len(all)
		if need > perSearch {
			need = perSearch
		}
		page, _, err := c.runSearch(ctx, searchID, need)
		if err != nil {
			lastErr = err
			// Free plan 14-day cap: requesting 50 when only ~6 left 400s the whole run.
			// Retry this search_id with shrinking limits so remaining quota still yields cos.
			if isPlanLimitErr(err) {
				for _, small := range []int{10, 6, 3, 1} {
					if small >= need {
						continue
					}
					page, _, err = c.runSearch(ctx, searchID, small)
					if err == nil {
						break
					}
					lastErr = err
				}
				if err != nil {
					if len(all) > 0 {
						break // keep what we already pulled
					}
					continue
				}
			} else {
				continue
			}
		}
		for _, hit := range mapClayCompanyRecords(page) {
			key := strings.ToLower(strings.TrimSpace(hit.LinkedInURL))
			if key == "" {
				key = strings.ToLower(strings.TrimSpace(hit.Domain + "|" + hit.Name))
			}
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			all = append(all, hit)
			if len(all) >= limit {
				break
			}
		}
	}
	if len(all) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, fmt.Errorf("clay: companies search returned 0 rows")
	}
	return all, nil
}

// companyFilterVariants builds several companies-search filter sets so we can
// run multiple free 50-result searches (per industry / region / proxy keyword).
// Keys must match Clay companies catalog (GET .../fields?source_type=companies):
//
//	industries, sizes, country_names, description_keywords
func companyFilterVariants(base map[string]any, exp *ExportRequest) []map[string]any {
	var out []map[string]any
	// Always try full filter first.
	out = append(out, copyFilters(base))

	// Observable-proxy keyword slices: multi-search for qualified ACCOUNTS.
	proxyKWs := proxySearchKeywords(exp)
	for _, kw := range proxyKWs {
		if strings.TrimSpace(kw) == "" {
			continue
		}
		f := copyFilters(base)
		f["description_keywords"] = []string{kw}
		out = append(out, f)
	}

	// Per-industry slices when Clay returns a packed 50 for the combined filter.
	if exp != nil && len(exp.Industries) > 1 {
		for _, ind := range exp.Industries {
			ind = strings.TrimSpace(ind)
			if ind == "" {
				continue
			}
			f := copyFilters(base)
			if mapped := mapIndustriesToClay([]string{ind}); len(mapped) > 0 {
				f["industries"] = mapped
			} else {
				f["industries"] = []string{ind}
			}
			// Pair first proxy keyword with industry for tighter account pull.
			if len(proxyKWs) > 0 {
				f["description_keywords"] = []string{proxyKWs[0]}
			}
			out = append(out, f)
		}
	}
	// Per-region slices for geo volume.
	if exp != nil && len(exp.Regions) > 1 {
		for _, r := range exp.Regions {
			r = strings.TrimSpace(r)
			if r == "" || isVagueRegionName(strings.ToLower(r)) {
				continue
			}
			f := copyFilters(base)
			f["country_names"] = []string{normalizeCountryName(r)}
			out = append(out, f)
		}
	}
	// Soft pass without industry (size+geo only) as last resort for volume.
	soft := copyFilters(base)
	delete(soft, "industries")
	delete(soft, "company_industries_include")
	delete(soft, "industries_include")
	out = append(out, soft)

	// Cap variants tightly: each variant is createSearch + runSearch (slow + quota).
	// Product budget is ≤50 companies total — 3 variants is enough for fill.
	if len(out) > 3 {
		out = out[:3]
	}
	return out
}

// proxySearchKeywords extracts short Clay-searchable keywords from observable
// proxies and need_triggers. Generator decides content; nothing product-hardcoded.
func proxySearchKeywords(exp *ExportRequest) []string {
	if exp == nil {
		return nil
	}
	var src []string
	src = append(src, exp.ObservableProxies...)
	if len(src) == 0 {
		src = append(src, exp.NeedTriggers...)
	}
	stop := map[string]bool{
		"a": true, "an": true, "the": true, "and": true, "or": true, "of": true,
		"to": true, "for": true, "in": true, "on": true, "with": true, "own": true,
		"their": true, "that": true, "this": true, "who": true, "companies": true,
		"company": true, "teams": true, "team": true, "using": true, "uses": true,
		"product": true, "products": true, "page": true, "public": true, "website": true,
		"linkedin": true, "about": true, "has": true, "shows": true, "offers": true,
	}
	var out []string
	seen := map[string]bool{}
	for _, phrase := range src {
		phrase = strings.TrimSpace(phrase)
		if phrase == "" {
			continue
		}
		// Prefer multi-word chunks as single Clay keywords when short.
		if n := len(strings.Fields(phrase)); n >= 2 && n <= 5 && len(phrase) <= 48 {
			low := strings.ToLower(phrase)
			if !seen[low] && !strings.Contains(low, "edit:") {
				seen[low] = true
				out = append(out, phrase)
			}
		}
		for _, tok := range strings.Fields(strings.ToLower(phrase)) {
			tok = strings.Trim(tok, ".,;:()[]\"'/")
			if len(tok) < 4 || stop[tok] {
				continue
			}
			if seen[tok] {
				continue
			}
			seen[tok] = true
			out = append(out, tok)
			if len(out) >= 12 {
				return out
			}
		}
	}
	return out
}

// companyFiltersFromExport maps ICP → Clay companies search filters.
// Catalog (source_type=companies) uses different keys than people:
//
//	industries (not company_industries_include)
//	sizes      (not company_sizes; values: 1,2,10,50,200,500,1000,5000,10000)
//	country_names (not location_countries_include)
//	description_keywords (not company_keywords)
func companyFiltersFromExport(exp *ExportRequest) map[string]any {
	f := map[string]any{}
	if exp == nil {
		return f
	}
	if inds := mapIndustriesToClay(exp.Industries); len(inds) > 0 {
		f["industries"] = inds
	}
	if sizes := mapCompanySizesForCompaniesSearch(exp.CompanySizes); len(sizes) > 0 {
		f["sizes"] = sizes
	}
	var countries []string
	for _, r := range exp.Regions {
		r = strings.TrimSpace(r)
		if r == "" || isVagueRegionName(strings.ToLower(r)) {
			continue
		}
		countries = append(countries, normalizeCountryName(r))
	}
	if len(countries) > 0 {
		if len(countries) > 4 {
			countries = countries[:4]
		}
		f["country_names"] = countries
	}
	// Seed primary search with up to 3 proxy keywords (Clay description match).
	if kws := proxySearchKeywords(exp); len(kws) > 0 {
		if len(kws) > 3 {
			kws = kws[:3]
		}
		f["description_keywords"] = kws
	}
	return f
}

// sanitizeCompanyFilters strips people-only keys that 400 on source_type=companies.
func sanitizeCompanyFilters(in map[string]any) map[string]any {
	if in == nil {
		return map[string]any{}
	}
	out := copyFilters(in)
	// People keys that must never hit companies search.
	for _, k := range []string{
		"company_sizes", "location_countries_include", "location_countries_exclude",
		"company_industries_include", "company_industries_exclude",
		"company_keywords", "company_name_keywords", "job_title_keywords",
		"current_role_max_months_since_start_date", "job_title_exclude_keywords",
	} {
		delete(out, k)
	}
	// Migrate if any code path still set people keys.
	if v, ok := out["company_sizes"]; ok {
		if _, has := out["sizes"]; !has {
			// Best-effort: people bands → company size thresholds.
			if bands, ok := v.([]string); ok {
				out["sizes"] = peopleBandsToCompanySizes(bands)
			}
		}
		delete(out, "company_sizes")
	}
	if v, ok := out["location_countries_include"]; ok {
		if _, has := out["country_names"]; !has {
			out["country_names"] = v
		}
		delete(out, "location_countries_include")
	}
	if v, ok := out["company_industries_include"]; ok {
		if _, has := out["industries"]; !has {
			out["industries"] = v
		}
		delete(out, "company_industries_include")
	}
	return out
}

func peopleBandsToCompanySizes(bands []string) []string {
	// Map people company_sizes labels → companies sizes thresholds.
	want := map[string]bool{}
	for _, b := range bands {
		switch strings.TrimSpace(b) {
		case "1":
			want["1"] = true
		case "2-10":
			want["2"] = true
		case "11-50":
			want["10"] = true
		case "51-200":
			want["50"] = true
		case "201-500":
			want["200"] = true
		case "501-1,000", "501-1000":
			want["500"] = true
		case "1,001-5,000", "1001-5000":
			want["1000"] = true
		case "5,001-10,000", "5001-10000":
			want["5000"] = true
		case "10,001+", "10001+":
			want["10000"] = true
		}
	}
	order := []string{"1", "2", "10", "50", "200", "500", "1000", "5000", "10000"}
	var out []string
	for _, s := range order {
		if want[s] {
			out = append(out, s)
		}
	}
	return out
}

// mapCompanySizesForCompaniesSearch maps SMB/Mid/Enterprise → Clay companies
// `sizes` enum: "1","2","10","50","200","500","1000","5000","10000".
func mapCompanySizesForCompaniesSearch(sizes []string) []string {
	// Threshold-style codes (LinkedIn headcount buckets used by Clay companies).
	var hasStartup, hasSMB, hasMid, hasEnt bool
	for _, s := range sizes {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "startup":
			hasStartup = true
		case "smb", "small", "small business":
			hasSMB = true
		case "mid market", "mid-market", "midmarket", "mid":
			hasMid = true
		case "enterprise":
			hasEnt = true
		}
	}
	want := map[string]bool{}
	switch {
	case hasMid && !hasSMB && !hasStartup && !hasEnt:
		// Mid only ~200–500
		want["200"] = true
		want["500"] = true
	case hasEnt && !hasSMB && !hasStartup && !hasMid:
		want["500"] = true
		want["1000"] = true
		want["5000"] = true
		want["10000"] = true
	case hasEnt:
		if hasSMB || hasStartup || hasMid {
			want["1"] = true
			want["2"] = true
			want["10"] = true
			want["50"] = true
			want["200"] = true
		}
		want["500"] = true
		want["1000"] = true
		want["5000"] = true
		want["10000"] = true
	case (hasSMB || hasStartup) && !hasMid:
		want["1"] = true
		want["2"] = true
		want["10"] = true
		want["50"] = true
		want["200"] = true
	case hasSMB || hasMid || hasStartup:
		// SMB + Mid → through 500
		want["1"] = true
		want["2"] = true
		want["10"] = true
		want["50"] = true
		want["200"] = true
		want["500"] = true
	default:
		// No size labels → leave empty (no size filter).
		return nil
	}
	order := []string{"1", "2", "10", "50", "200", "500", "1000", "5000", "10000"}
	var out []string
	for _, s := range order {
		if want[s] {
			out = append(out, s)
		}
	}
	return out
}

func mapClayCompanyRecords(page []map[string]any) []CompanyHit {
	var out []CompanyHit
	seen := map[string]bool{}
	for _, raw := range page {
		co, ok := mapClayCompanyRecord(raw)
		if !ok {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(co.Name))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, co)
	}
	return out
}

func mapClayCompanyRecord(raw map[string]any) (CompanyHit, bool) {
	// Flatten nested organization/company objects Clay sometimes nests under.
	flat := flattenCompanyMap(raw)
	name := firstStrField(flat,
		"name", "company_name", "organization_name", "company", "org_name")
	if name == "" {
		return CompanyHit{}, false
	}
	desc := extractCompanyAbout(flat)
	industry := firstStrField(flat,
		"primary_industry", "industry", "company_industry",
		"industries", "organization_industry", "industry_name")
	// industries can be an array — firstStrField may miss; try string join.
	if industry == "" {
		industry = firstStringFromAny(flat["industries"])
	}
	sizeLabel := firstStrField(flat,
		"size", "company_size", "employee_count_range", "organization_size", "company_sizes")
	hq := firstStrField(flat,
		"country", "hq_country", "company_hq_country", "location_country",
		"headquarters_country", "company_country")
	// Location strings like "Mountain View, California, United States"
	if hq == "" {
		loc := firstStrField(flat, "location", "headquarters", "hq_location")
		if loc != "" {
			hq = countryFromLocation(loc)
		}
	}
	li := firstStrField(flat,
		"linkedin_url", "url", "company_linkedin_url", "linkedin", "company_linkedin")
	domain := domainFromMap(flat)
	if domain == "" {
		domain = firstStrField(flat, "domain", "website", "company_domain", "primary_domain", "website_url")
	}
	emp := intField(flat, "employee_count", "employees", "company_employee_count", "organization_headcount", "headcount")
	if emp <= 0 && sizeLabel != "" {
		if n, ok := parseEmployeeCount(sizeLabel); ok {
			emp = n
		}
	}
	return CompanyHit{
		Name:          strings.TrimSpace(name),
		Description:   strings.TrimSpace(desc),
		Industry:      strings.TrimSpace(industry),
		SizeLabel:     strings.TrimSpace(sizeLabel),
		EmployeeCount: emp,
		HQCountry:     strings.TrimSpace(hq),
		Domain:        strings.TrimSpace(domain),
		LinkedInURL:   strings.TrimSpace(li),
	}, true
}

// flattenCompanyMap copies top-level keys and merges nested company/org maps.
func flattenCompanyMap(raw map[string]any) map[string]any {
	if raw == nil {
		return map[string]any{}
	}
	out := make(map[string]any, len(raw)+8)
	for k, v := range raw {
		out[k] = v
	}
	for _, nest := range []string{
		"organization", "company", "org", "firm", "data", "record", "attributes",
	} {
		nested, ok := raw[nest].(map[string]any)
		if !ok {
			continue
		}
		for k, v := range nested {
			if _, exists := out[k]; !exists || out[k] == nil || out[k] == "" {
				out[k] = v
			}
		}
	}
	return out
}

// extractCompanyAbout pulls Clay-provided company About/description fields only.
// No website scrape — these are FIND COMPANIES / Clay enrichment columns.
func extractCompanyAbout(m map[string]any) string {
	// Preferred explicit Clay / provider fields first.
	if d := firstStrField(m,
		"description", "company_description", "organization_description",
		"about", "company_about", "overview", "tagline", "summary",
		"short_description", "long_description", "company_overview",
		"organization_about", "bio", "blurb",
		// Clay provider aliases (Clearbit / LinkedIn firmographics via Clay).
		"company_linkedin_description", "linkedin_description",
		"firmographic_description", "enriched_description",
		"company_summary", "organization_summary", "full_description"); d != "" {
		return d
	}
	// Nested description objects.
	for _, nest := range []string{"description", "about", "overview"} {
		if nested, ok := m[nest].(map[string]any); ok {
			if d := firstStrField(nested, "text", "value", "body", "content"); d != "" {
				return d
			}
		}
	}
	// Longest string field that looks like prose (heuristic).
	best := ""
	for k, v := range m {
		s, ok := v.(string)
		if !ok {
			continue
		}
		s = strings.TrimSpace(s)
		if len(s) < 80 {
			continue
		}
		lowK := strings.ToLower(k)
		if strings.Contains(lowK, "url") || strings.Contains(lowK, "email") ||
			strings.Contains(lowK, "logo") || strings.Contains(lowK, "image") {
			continue
		}
		if strings.Contains(lowK, "desc") || strings.Contains(lowK, "about") ||
			strings.Contains(lowK, "overview") || strings.Contains(lowK, "summary") ||
			(strings.Contains(s, " ") && len(s) > len(best)) {
			if len(s) > len(best) {
				best = s
			}
		}
	}
	return best
}

func firstStringFromAny(v any) string {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t)
	case []any:
		var parts []string
		for _, el := range t {
			if s, ok := el.(string); ok && strings.TrimSpace(s) != "" {
				parts = append(parts, strings.TrimSpace(s))
			} else if m, ok := el.(map[string]any); ok {
				if s := firstStrField(m, "name", "value", "label"); s != "" {
					parts = append(parts, s)
				}
			}
		}
		return strings.Join(parts, ", ")
	case []string:
		return strings.Join(t, ", ")
	default:
		return ""
	}
}

func countryFromLocation(loc string) string {
	loc = strings.TrimSpace(loc)
	if loc == "" {
		return ""
	}
	// "... United States" / "... United Kingdom"
	parts := strings.Split(loc, ",")
	if len(parts) == 0 {
		return loc
	}
	return strings.TrimSpace(parts[len(parts)-1])
}
