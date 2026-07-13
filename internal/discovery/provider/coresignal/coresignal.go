// Package coresignal adapts Coresignal's Company Data API (cdapi v2) to the
// provider interface. Coresignal runs its own data-collection infrastructure and
// exposes it as a plain REST API, so — like the harvest/hiring providers — there
// is no LinkedIn account or cookie involved and zero ban risk on our side. Auth
// is a single API key (CORESIGNAL_API_KEY) sent in the `apikey` header.
//
// Every capability is a TWO-STEP call, which is how cdapi v2 works:
//
//  1. SEARCH   POST .../{dataset}/search/es_dsl   — an Elasticsearch DSL body →
//     returns a bare JSON array of record IDs.
//  2. COLLECT  GET  .../{dataset}/collect/{id}     — one call per ID → the full
//     record. Each collect spends a credit, so the number of collects is hard-
//     capped by the ICP's MaxPeople / MaxCompanies to protect the budget.
//
// Capabilities served:
//   - SearchPeople         → employee_multi_source, tagged SignalJobChange
//   - FindFunding          → company_multi_source, tagged SignalFunding
//   - EnrichPerson/Emails  → collect known people (ICP.PersonURLs) for email/phone
//
// NOTE ON FIELD NAMES: the ES-DSL field names below are Coresignal's documented
// multi-source schema, but if a query returns `match_none`/0 results, the field
// names are the first thing to check against the live schema ("View schema" in
// the API playground). They are isolated as consts so a schema drift is a one-
// line change, never a rewrite.
package coresignal

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

const (
	defaultBase = "https://api.coresignal.com/cdapi/v2"

	// Datasets (the {dataset} path segment).
	employeeDataset = "employee_multi_source"
	companyDataset  = "company_multi_source"

	// jobChangeWindowDays bounds "recently changed jobs" — the buying window a new
	// leader re-tools in. Matches the harvest provider's 90-day window.
	jobChangeWindowDays = 90

	// fundingWindowDays bounds "recently funded" — fresh capital = fresh budget.
	fundingWindowDays = 180

	// maxCollectHardCap is an absolute ceiling on collect calls per Fetch, a final
	// backstop under the ICP limits so a misconfigured MaxPeople can't drain credits.
	maxCollectHardCap = 100
)

// Provider is the Coresignal cdapi v2 adapter.
type Provider struct {
	apiKey  string
	baseURL string
	http    *http.Client

	// Dataset slugs are overridable so a rename is config, not a redeploy.
	employeeDataset string
	companyDataset  string

	// creditGuard caps collect calls per Fetch regardless of ICP (0 = only the ICP
	// limits + hard cap apply).
	maxCollect int
}

// Option configures the provider.
type Option func(*Provider)

// WithBaseURL overrides the API base (tests).
func WithBaseURL(u string) Option { return func(p *Provider) { p.baseURL = u } }

// WithHTTPClient injects a client (tests / custom timeouts).
func WithHTTPClient(c *http.Client) Option { return func(p *Provider) { p.http = c } }

// WithEmployeeDataset / WithCompanyDataset override the dataset slugs.
func WithEmployeeDataset(s string) Option {
	return func(p *Provider) {
		if strings.TrimSpace(s) != "" {
			p.employeeDataset = s
		}
	}
}
func WithCompanyDataset(s string) Option {
	return func(p *Provider) {
		if strings.TrimSpace(s) != "" {
			p.companyDataset = s
		}
	}
}

// WithMaxCollect caps collect calls per Fetch (budget guard).
func WithMaxCollect(n int) Option {
	return func(p *Provider) {
		if n > 0 {
			p.maxCollect = n
		}
	}
}

// New builds a Coresignal provider. apiKey is CORESIGNAL_API_KEY.
func New(apiKey string, opts ...Option) *Provider {
	p := &Provider{
		apiKey:          strings.TrimSpace(apiKey),
		baseURL:         defaultBase,
		http:            &http.Client{Timeout: 120 * time.Second},
		employeeDataset: employeeDataset,
		companyDataset:  companyDataset,
	}
	for _, o := range opts {
		o(p)
	}
	return p
}

func (p *Provider) Name() string { return "coresignal" }

// Capabilities: Coresignal is kept ONLY for job-change people while a cheaper
// replacement for that one signal is built. FindFunding is dropped — the free
// `news` RSS provider already covers funding — and EnrichPerson/FindEmails move
// to the `emailfinder` waterfall (see internal/discovery/provider/emailfinder),
// which costs a fraction of a Coresignal collect credit per email.
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.SearchPeople,
	}
}

// Fetch dispatches to the right dataset for the requested capability.
func (p *Provider) Fetch(ctx context.Context, req provider.FetchRequest) (provider.FetchResult, error) {
	if p.apiKey == "" {
		return provider.FetchResult{}, fmt.Errorf("coresignal: CORESIGNAL_API_KEY not set")
	}
	switch req.Capability {
	case provider.SearchPeople:
		return p.searchPeople(ctx, req.ICP)
	case provider.FindFunding:
		return p.findFunding(ctx, req.ICP)
	case provider.EnrichPerson, provider.FindEmails:
		return p.enrichPeople(ctx, req.ICP)
	default:
		return provider.FetchResult{}, provider.ErrUnsupported
	}
}

// searchPeople finds employees matching the ICP who recently changed roles,
// tagging each with SignalJobChange. It searches employee_multi_source, then
// collects up to the ICP's people budget.
func (p *Provider) searchPeople(ctx context.Context, icp provider.ICP) (provider.FetchResult, error) {
	body := buildEmployeeQuery(icp, jobChangeWindowDays)
	ids, err := p.search(ctx, p.employeeDataset, body)
	if err != nil {
		return provider.FetchResult{}, err
	}
	limit := p.collectLimit(icp.MaxPeople)
	people := make([]provider.Person, 0, min(len(ids), limit))
	collected := 0
	for _, id := range ids {
		if collected >= limit {
			break
		}
		rec, err := p.collect(ctx, p.employeeDataset, id)
		if err != nil {
			continue // best-effort: one bad record never aborts the batch
		}
		if person, ok := mapEmployee(rec); ok {
			people = append(people, person)
			collected++
		}
	}
	return provider.FetchResult{People: people, Cost: costCollect(collected)}, nil
}

// findFunding finds companies matching the ICP that recently raised, tagging each
// with SignalFunding. It searches company_multi_source, then collects up to the
// ICP's company budget.
func (p *Provider) findFunding(ctx context.Context, icp provider.ICP) (provider.FetchResult, error) {
	body := buildCompanyFundingQuery(icp, fundingWindowDays)
	ids, err := p.search(ctx, p.companyDataset, body)
	if err != nil {
		return provider.FetchResult{}, err
	}
	limit := p.collectLimit(icp.MaxCompanies)
	companies := make([]provider.Company, 0, min(len(ids), limit))
	collected := 0
	for _, id := range ids {
		if collected >= limit {
			break
		}
		rec, err := p.collect(ctx, p.companyDataset, id)
		if err != nil {
			continue
		}
		if company, ok := mapCompanyFunding(rec, fundingWindowDays); ok {
			companies = append(companies, company)
			collected++
		}
	}
	return provider.FetchResult{Companies: companies, Cost: costCollect(collected)}, nil
}

// enrichPeople collects known people (ICP.PersonURLs → LinkedIn shorthand) to fill
// email/phone. Coresignal's employee collect returns professional contact info.
func (p *Provider) enrichPeople(ctx context.Context, icp provider.ICP) (provider.FetchResult, error) {
	seeds := icp.PersonURLs
	if len(seeds) == 0 {
		return provider.FetchResult{}, nil
	}
	limit := p.collectLimit(len(seeds))
	people := make([]provider.Person, 0, min(len(seeds), limit))
	collected := 0
	for _, seed := range seeds {
		if collected >= limit {
			break
		}
		// Resolve the LinkedIn URL to a record ID via a shorthand-name search, then
		// collect it. One search + one collect per seed.
		ids, err := p.search(ctx, p.employeeDataset, buildEmployeeByURLQuery(seed))
		if err != nil || len(ids) == 0 {
			continue
		}
		rec, err := p.collect(ctx, p.employeeDataset, ids[0])
		if err != nil {
			continue
		}
		if person, ok := mapEmployee(rec); ok {
			people = append(people, person)
			collected++
		}
	}
	return provider.FetchResult{People: people, Cost: costCollect(collected)}, nil
}

// collectLimit resolves how many collect calls this Fetch may make: the ICP limit,
// clamped by any WithMaxCollect override and the absolute hard cap.
func (p *Provider) collectLimit(icpLimit int) int {
	limit := icpLimit
	if limit <= 0 {
		limit = maxCollectHardCap
	}
	if p.maxCollect > 0 && p.maxCollect < limit {
		limit = p.maxCollect
	}
	if limit > maxCollectHardCap {
		limit = maxCollectHardCap
	}
	return limit
}

// search POSTs an ES-DSL body to a dataset's search endpoint and returns the
// record IDs. cdapi v2 returns a bare JSON array of integer IDs.
func (p *Provider) search(ctx context.Context, dataset string, body map[string]any) ([]int64, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("coresignal: marshal search: %w", err)
	}
	url := fmt.Sprintf("%s/%s/search/es_dsl", p.baseURL, dataset)
	resp, err := p.do(ctx, http.MethodPost, url, raw)
	if err != nil {
		return nil, err
	}
	var ids []int64
	if err := json.Unmarshal(resp, &ids); err != nil {
		return nil, fmt.Errorf("coresignal: decode search ids: %w", err)
	}
	return ids, nil
}

// collect GETs one record by ID from a dataset's collect endpoint.
func (p *Provider) collect(ctx context.Context, dataset string, id int64) (map[string]any, error) {
	url := fmt.Sprintf("%s/%s/collect/%d", p.baseURL, dataset, id)
	resp, err := p.do(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	var rec map[string]any
	if err := json.Unmarshal(resp, &rec); err != nil {
		return nil, fmt.Errorf("coresignal: decode record: %w", err)
	}
	return rec, nil
}

// do performs one authenticated HTTP call and returns the response body, mapping
// non-2xx into an error with a truncated body for diagnosis.
func (p *Provider) do(ctx context.Context, method, url string, body []byte) ([]byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return nil, fmt.Errorf("coresignal: build request: %w", err)
	}
	req.Header.Set("apikey", p.apiKey)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := p.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("coresignal: call: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20)) // 32MB cap
	if err != nil {
		return nil, fmt.Errorf("coresignal: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("coresignal: status %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}
	return raw, nil
}

// costCollect estimates spend: 1 credit per collected record. Reported so the
// orchestrator can budget and log cheapest-first.
func costCollect(n int) float64 { return float64(n) }

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
