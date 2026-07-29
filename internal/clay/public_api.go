package clay

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// Clay Public API (developers.clay.com) - real people search.
// Base: https://api.clay.com/public/v0
// Auth header: clay-api-key: <key from Settings → Account → API keys (beta)>
const publicAPIBase = "https://api.clay.com/public/v0"

// PublicClient talks to Clay's Public API (Searches primitive).
type PublicClient struct {
	APIKey string
	HTTP   *http.Client
	Base   string
}

// NewPublicClient builds a client. Key is read from CLAY_API_KEY or CLAY_PUBLIC_API_KEY.
func NewPublicClient(apiKey string) *PublicClient {
	return &PublicClient{
		APIKey: strings.TrimSpace(apiKey),
		Base:   publicAPIBase,
		HTTP:   &http.Client{Timeout: 90 * time.Second},
	}
}

// Ping validates the API key via GET /me.
func (c *PublicClient) Ping(ctx context.Context) error {
	if c == nil || c.APIKey == "" {
		return fmt.Errorf("clay: public API key is empty - create one at app.clay.com → Settings → Account → API keys (beta)")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Base+"/me", nil)
	if err != nil {
		return err
	}
	c.setHeaders(req)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("clay: /me request failed: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return fmt.Errorf("clay: authentication failed (status %d) - your key is not a valid Public API key. Create a new key at Settings → Account → API keys (beta) and set CLAY_API_KEY. Body: %s", resp.StatusCode, truncate(string(body), 200))
	}
	if resp.StatusCode >= 300 {
		return fmt.Errorf("clay: /me status %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	return nil
}

// Free / trial Clay Public API: max 50 results per search_id (see Clay billing).
// Paid plans allow far more - override with CLAY_MAX_PER_SEARCH (default 50).
func maxResultsPerSearch() int {
	n := 50
	if v := strings.TrimSpace(os.Getenv("CLAY_MAX_PER_SEARCH")); v != "" {
		if x, err := strconv.Atoi(v); err == nil && x > 0 {
			n = x
		}
	}
	if n > 500 {
		n = 500 // Clay API hard max per run request
	}
	return n
}

// SearchPeople runs Clay Public API searches for product signals:
// job_change, hiring (open roles → people + proof URL), icp_match.
// Target fill: hundreds of candidates so ~40+ survive the strict post-enrich gate.
func (c *PublicClient) SearchPeople(ctx context.Context, exp *ExportRequest, limit int) ([]PersonLead, error) {
	if c == nil || c.APIKey == "" {
		return nil, fmt.Errorf("clay: public API key empty")
	}
	if limit <= 0 {
		limit = DefaultMaxLeads
	}
	// Multi-search accumulation (title batches × signal kinds). Per search_id
	// still capped by maxResultsPerSearch (default 50 free / up to 500 paid).
	if limit > 1000 {
		limit = 1000
	}

	kinds := signalKindsToSearch(exp)
	perKind := allocatePerKindLimits(kinds, limit)
	seenLI := map[string]bool{}
	var all []PersonLead
	var softErr error

	for _, kind := range kinds {
		want := perKind[kind]
		if want <= 0 {
			continue
		}
		var got []PersonLead
		var err error
		switch kind {
		case signalstore.KindHiring:
			got, err = c.SearchHiringLeads(ctx, exp, want, seenLI)
		default:
			// job_change uses date window; icp_match does not.
			got, err = c.searchPeopleForKind(ctx, exp, kind, want, seenLI, false)
		}
		if err != nil {
			if len(all) == 0 && softErr == nil {
				softErr = err
			}
			continue
		}
		all = append(all, got...)
	}

	// Deficit fill toward min ~35–50 unique leads.
	remaining := limit - len(all)
	if remaining > 0 {
		fillOrder := []string{
			signalstore.KindJobChange,
			signalstore.KindHiring,
			signalstore.KindICPMatch,
		}
		for _, kind := range fillOrder {
			if remaining <= 0 {
				break
			}
			var got []PersonLead
			var err error
			if kind == signalstore.KindHiring {
				got, err = c.SearchHiringLeads(ctx, exp, remaining, seenLI)
			} else {
				got, err = c.searchPeopleForKind(ctx, exp, kind, remaining, seenLI, true)
			}
			if err != nil {
				if softErr == nil {
					softErr = err
				}
				continue
			}
			all = append(all, got...)
			remaining = limit - len(all)
		}
	}

	if len(all) == 0 && softErr != nil {
		return nil, softErr
	}
	return CapLeads(all, limit), nil
}

func signalKindsToSearch(exp *ExportRequest) []string {
	if exp != nil && len(exp.Queries) > 0 {
		var out []string
		seen := map[string]bool{}
		for _, q := range exp.Queries {
			k := NormalizeSignalKind(q.SignalKind)
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, k)
		}
		if len(out) > 0 {
			return out
		}
	}
	return []string{
		signalstore.KindJobChange,
		signalstore.KindHiring,
		signalstore.KindICPMatch,
	}
}

func allocatePerKindLimits(kinds []string, total int) map[string]int {
	out := make(map[string]int, len(kinds))
	if len(kinds) == 0 || total <= 0 {
		return out
	}
	// Default weights ≈ launch job_change-majority mix (23+7+5).
	weight := map[string]int{
		signalstore.KindJobChange: 23,
		signalstore.KindHiring:    7,
		signalstore.KindICPMatch:  5,
	}
	sumW := 0
	for _, k := range kinds {
		w := weight[k]
		if w <= 0 {
			w = 5
		}
		sumW += w
	}
	left := total
	for i, k := range kinds {
		w := weight[k]
		if w <= 0 {
			w = 5
		}
		n := total * w / sumW
		if n < 1 {
			n = 1
		}
		if i == len(kinds)-1 {
			n = left
		}
		if n > left {
			n = left
		}
		out[k] = n
		left -= n
	}
	return out
}

func (c *PublicClient) searchPeopleForKind(
	ctx context.Context,
	exp *ExportRequest,
	signalKind string,
	limit int,
	seenLI map[string]bool,
	broaden bool,
) ([]PersonLead, error) {
	perSearch := maxResultsPerSearch()
	if limit > perSearch {
		// Allow multi-search fill past one free 50-page when limit is higher;
		// still request ≤50 per search_id.
	}
	base := peopleFiltersForSignal(exp, signalKind)
	if broaden {
		// Broader second pass: drop industry enum only (often over-filters).
		// NEVER drop company_sizes — size is enforced at search time (SMB/Mid/Enterprise).
		delete(base, "company_industries_include")
	}
	// Defense: size filter must stay on every people search when ICP has sizes.
	if exp != nil && len(exp.CompanySizes) > 0 {
		if _, ok := base["company_sizes"]; !ok {
			if sizes := mapCompanySizesToClay(exp.CompanySizes, 0, 0); len(sizes) > 0 {
				base["company_sizes"] = sizes
			}
		}
	}
	batches := titleKeywordBatches(base)
	if len(batches) == 0 {
		// Use this campaign's ICP titles — never a hard-coded sales pool.
		if exp != nil && len(exp.Titles) > 0 {
			batches = [][]string{expandTitleKeywords(exp.Titles)}
		} else {
			return nil, fmt.Errorf("clay: no job title keywords — set ICP decision_maker_roles")
		}
	}
	// Rotate start batch so icp_match doesn't clone job_change lists.
	start := 0
	if !broaden && NormalizeSignalKind(signalKind) == signalstore.KindICPMatch && len(batches) > 1 {
		start = 1
	}
	// Walk all title batches until we fill `limit` (each batch = free search_id, ≤50).
	var out []PersonLead
	var lastErr error
	// Allow more batch walks when we need volume (broaden / larger limit).
	maxWalks := len(batches)
	if broaden && maxWalks < 8 {
		maxWalks = len(batches)
	}
	for i := 0; i < maxWalks && len(out) < limit; i++ {
		bi := (start + i) % len(batches)
		filters := copyFilters(base)
		filters["job_title_keywords"] = batches[bi]
		need := limit - len(out)
		if need > perSearch {
			need = perSearch
		}
		searchID, err := c.createSearch(ctx, "people", filters)
		if err != nil {
			lastErr = err
			continue
		}
		page, _, err := c.runSearch(ctx, searchID, need)
		if err != nil {
			lastErr = err
			if isPlanLimitErr(err) && len(out) > 0 {
				break
			}
			continue
		}
		for _, raw := range page {
			// applyGate=false: full QualifyLead (need_triggers + Clay About) runs in
			// fetchClayLeads after Clay company description is accepted.
			lead, ok := mapClayPersonRecord(raw, exp, signalKind, false)
			if !ok {
				continue
			}
			// Cheap title filter only — avoid loading celebrities into enrich queue.
			if exp != nil && len(exp.Titles) > 0 && !titleMatchesICP(lead.Title, exp.Titles) {
				continue
			}
			key := strings.ToLower(strings.TrimSpace(lead.LinkedInURL))
			if key == "" || seenLI[key] {
				continue
			}
			seenLI[key] = true
			out = append(out, lead)
			if len(out) >= limit {
				break
			}
		}
	}
	if len(out) == 0 && lastErr != nil {
		return nil, lastErr
	}
	return out, nil
}

// peopleFiltersForSignal: job_change keeps the free role-start window; other
// kinds use the same people search without that window so they aren't
// identical job-change lists. Hiring uses SearchHiringLeads (jobs → people).
func peopleFiltersForSignal(exp *ExportRequest, signalKind string) map[string]any {
	f := peopleFiltersFromExport(exp)
	if NormalizeSignalKind(signalKind) != signalstore.KindJobChange {
		delete(f, "current_role_max_months_since_start_date")
	}
	return f
}

func copyFilters(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// titleKeywordBatches splits title keywords so each Clay search stays focused
// and each gets a fresh 50-result free-plan budget.
func titleKeywordBatches(filters map[string]any) [][]string {
	raw, _ := filters["job_title_keywords"].([]string)
	if len(raw) == 0 {
		return [][]string{{"sales"}}
	}
	// 1–2 keywords per search keeps relevance high and multiplies free searches.
	const batchSize = 2
	var batches [][]string
	for i := 0; i < len(raw); i += batchSize {
		j := i + batchSize
		if j > len(raw) {
			j = len(raw)
		}
		batches = append(batches, append([]string{}, raw[i:j]...))
	}
	// Cap batches high enough to approach 500–1000 unique candidates when
	// each free search_id returns ≤50. Strict gate cuts volume later.
	if len(batches) > 24 {
		batches = batches[:24]
	}
	return batches
}

func isPlanLimitErr(err error) bool {
	if err == nil {
		return false
	}
	return IsPlanLimitNote(err.Error())
}

// IsPlanLimitNote detects Clay free-plan / 14-day result quota exhaustion in log notes.
func IsPlanLimitNote(s string) bool {
	s = strings.ToLower(s)
	return strings.Contains(s, "exceed your plan") ||
		strings.Contains(s, "limit of 50") ||
		strings.Contains(s, "already requested 50") ||
		strings.Contains(s, "14-day limit") ||
		strings.Contains(s, "results during the current period") ||
		strings.Contains(s, "upgrade to a paid plan") ||
		(strings.Contains(s, "plan's") && strings.Contains(s, "limit")) ||
		(strings.Contains(s, "limit of") && strings.Contains(s, "results"))
}

func (c *PublicClient) createSearch(ctx context.Context, sourceType string, filters map[string]any) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"source_type": sourceType,
		"filters":     filters,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Base+"/search/filters-mode", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	c.setHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("clay: create search: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return "", fmt.Errorf("clay: auth failed on create search - use Public API key from Settings → API keys (beta): %s", truncate(string(body), 200))
	}
	if resp.StatusCode >= 300 {
		return "", fmt.Errorf("clay: create search status %d: %s", resp.StatusCode, truncate(string(body), 400))
	}
	var out struct {
		SearchID string `json:"search_id"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return "", fmt.Errorf("clay: decode create search: %w", err)
	}
	if out.SearchID == "" {
		return "", fmt.Errorf("clay: empty search_id in response: %s", truncate(string(body), 200))
	}
	return out.SearchID, nil
}

func (c *PublicClient) runSearch(ctx context.Context, searchID string, limit int) ([]map[string]any, bool, error) {
	payload, _ := json.Marshal(map[string]any{"limit": limit})
	url := fmt.Sprintf("%s/search/filters-mode/%s/run", c.Base, searchID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, false, err
	}
	c.setHeaders(req)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, false, fmt.Errorf("clay: run search: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if resp.StatusCode >= 300 {
		return nil, false, fmt.Errorf("clay: run search status %d: %s", resp.StatusCode, truncate(string(body), 400))
	}
	var out struct {
		Data    []map[string]any `json:"data"`
		HasMore bool             `json:"has_more"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, false, fmt.Errorf("clay: decode run search: %w", err)
	}
	return out.Data, out.HasMore, nil
}

func (c *PublicClient) setHeaders(req *http.Request) {
	req.Header.Set("clay-api-key", c.APIKey)
	req.Header.Set("Accept", "application/json")
}

// PeopleFiltersForTest exposes peopleFiltersFromExport for unit tests.
func PeopleFiltersForTest(exp *ExportRequest) map[string]any {
	return peopleFiltersFromExport(exp)
}

// peopleFiltersFromExport maps our ICP export to Clay people search filters.
// Industries MUST match Clay's enum (company_industries_include) or the API returns 400.
func peopleFiltersFromExport(exp *ExportRequest) map[string]any {
	f := map[string]any{}
	if exp == nil {
		f["job_title_keywords"] = []string{"CTO", "Founder"}
		return f
	}
	titles := exp.Titles
	// Never invent Founder/CTO when ICP is empty — that produced a shared celebrity pool.
	kw := expandTitleKeywords(titles)
	if len(kw) == 0 {
		return f
	}
	f["job_title_keywords"] = kw
	// Exclude common false positives when hunting sales buyers.
	if isSalesHeavyICP(titles) {
		f["job_title_exclude_keywords"] = []string{
			"engineer", "engineering", "software", "talent", "recruiter",
			"intern", "student", "professor",
		}
	}

	// REAL job-change window: months since current role start.
	// 150 days ≈ 5 months; 90 days ≈ 3 months.
	months := (exp.JobChangeMaxDays + 29) / 30
	if months <= 0 {
		months = 5
	}
	if months > 12 {
		months = 12
	}
	f["current_role_max_months_since_start_date"] = months

	// Only send industries that match Clay's allowed enum values.
	if inds := mapIndustriesToClay(exp.Industries); len(inds) > 0 {
		f["company_industries_include"] = inds
	}
	// PRIMARY size gate — filter at people search (not soft-pass later).
	// Mid only → Clay "201-500" (~250–500). SMB+Mid → 1 … 201-500. Enterprise → 501+.
	if sizes := mapCompanySizesToClay(exp.CompanySizes, 0, 0); len(sizes) > 0 {
		f["company_sizes"] = sizes
	}

	var countries, cities []string
	for _, r := range exp.Regions {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		low := strings.ToLower(r)
		switch {
		case strings.Contains(low, "united states"), low == "us", low == "usa",
			strings.Contains(low, "united kingdom"), low == "uk", low == "gb",
			low == "canada", low == "germany", low == "australia", low == "france",
			low == "india", low == "netherlands", low == "singapore":
			countries = append(countries, normalizeCountryName(r))
		case isVagueRegionName(low):
			// skip Global/Worldwide
		default:
			cities = append(cities, r)
		}
	}
	if len(countries) > 0 {
		f["location_countries_include"] = countries
	} else if len(cities) > 0 {
		f["location_cities_include"] = cities
	}
	return f
}

func isVagueRegionName(low string) bool {
	switch low {
	case "global", "worldwide", "anywhere", "all", "world", "international":
		return true
	default:
		return false
	}
}

// mapIndustriesToClay converts free-form ICP industries into Clay enum labels
// used for company_industries_include (search recall).
//
// IMPORTANT: bare sector labels like "Financial Services" / "Professional Services"
// must NOT be sent to Clay as-is. Clay's "Financial Services" enum returns pure
// operators (loan servicers like Concord) AND fintech vendors. Scout is a B2B
// software buyer finder — search should pull software/tech cos; the company-fit
// gate then applies sector framing. Only explicit fintech/healthtech-style labels
// map into vertical Clay enums.
//
// Unknown labels are dropped (better than 400). Defaults to Software Development
// when the ICP clearly targets tech/SaaS but no enum matched.
func mapIndustriesToClay(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	// Keyword → Clay allowed industry enum (from Public API fields catalog).
	keywordMap := []struct {
		keys []string
		clay string
	}{
		{[]string{"software development", "software"}, "Software Development"},
		{[]string{"saas", "b2b saas"}, "Software Development"},
		{[]string{"developer tools", "devtools", "dev tools"}, "Software Development"},
		{[]string{"ai infrastructure", "mlops", "machine learning", "artificial intelligence", "ai "}, "Technology, Information and Internet"},
		{[]string{"technology", "tech", "internet"}, "Technology, Information and Internet"},
		{[]string{"information technology", "it services", "it consulting"}, "Information Technology and Services"},
		{[]string{"data infrastructure", "data analytics", "analytics"}, "Data Infrastructure and Analytics"},
		{[]string{"computer and network security", "cybersecurity", "security software"}, "Computer and Network Security"},
		// Fintech product cos only — NOT bare "financial services" / "finance"
		// (those flood loan servicers / credit admins into Scout).
		{[]string{"fintech", "insurtech", "wealthtech", "regtech"}, "Financial Services"},
		{[]string{"marketing", "martech", "advertising"}, "Advertising Services"},
		{[]string{"enterprise software"}, "Software Development"},
		{[]string{"media"}, "Technology, Information and Media"},
		{[]string{"marketplace"}, "Internet Marketplace Platforms"},
		{[]string{"computer hardware"}, "Computer Hardware"},
		{[]string{"biotech", "biotechnology"}, "Biotechnology"},
		// Healthtech software — not hospital operators.
		{[]string{"healthtech", "health tech", "digital health"}, "Technology, Information and Internet"},
		{[]string{"edtech", "ed tech"}, "Technology, Information and Internet"},
		{[]string{"ecommerce", "e-commerce"}, "Internet Marketplace Platforms"},
	}

	// Exact Clay enums we commonly use (subset; full catalog is 457 values).
	knownExact := map[string]string{}
	for _, e := range []string{
		"Software Development",
		"Technology, Information and Internet",
		"Technology, Information and Media",
		"Information Technology and Services",
		"IT Services and IT Consulting",
		"IT System Custom Software Development",
		"Data Infrastructure and Analytics",
		"Data Security Software Products",
		"Computer and Network Security",
		"Internet Marketplace Platforms",
		"Computer Hardware",
		"Financial Services",
		"Advertising Services",
		"Biotechnology",
		"Hospitals and Health Care",
		"Education",
		"Retail",
	} {
		knownExact[strings.ToLower(e)] = e
	}

	seen := map[string]bool{}
	var out []string
	add := func(v string) {
		if v == "" || seen[v] {
			return
		}
		seen[v] = true
		out = append(out, v)
	}

	// Pure operator Clay enums: never use as search filters unless the ICP
	// label was an explicit *tech* vertical (handled via keywordMap above).
	// Bare ICP "Financial Services" must not expand to Clay Financial Services.
	operatorOnlyClay := map[string]bool{
		"financial services":         true,
		"hospitals and health care":  true,
		"education":                  true,
		"retail":                     true,
		"professional services":      true,
	}
	// ICP free-text that is sector framing only (not a Clay search industry).
	skipSearchLabels := map[string]bool{
		"financial services": true, "finance": true, "banking": true,
		"professional services": true, "healthcare": true, "health care": true,
		"hospital": true, "hospitals": true, "education": true, "retail": true,
		"manufacturing": true, "real estate": true, "insurance": true,
	}

	techHint := false
	for _, raw := range in {
		s := strings.TrimSpace(raw)
		if s == "" {
			continue
		}
		low := strings.ToLower(s)
		// Sector-framing labels stay on the ICP for the qualify gate, but are
		// not sent to Clay people search (Concord-class false positives).
		if skipSearchLabels[low] {
			techHint = true // still prefer software/tech default below
			continue
		}
		if exact, ok := knownExact[low]; ok {
			if operatorOnlyClay[strings.ToLower(exact)] {
				techHint = true
				continue
			}
			add(exact)
			if strings.Contains(exact, "Software") || strings.Contains(exact, "Technology") || strings.Contains(exact, "IT ") {
				techHint = true
			}
			continue
		}
		matched := false
		for _, m := range keywordMap {
			for _, k := range m.keys {
				if low == k || strings.Contains(low, k) || strings.Contains(k, low) {
					add(m.clay)
					matched = true
					if strings.Contains(m.clay, "Software") || strings.Contains(m.clay, "Technology") || strings.Contains(m.clay, "IT ") {
						techHint = true
					}
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			// Heuristic: SaaS-ish free text without exact enum.
			if strings.Contains(low, "saas") || strings.Contains(low, "software") ||
				strings.Contains(low, "developer") || strings.Contains(low, "ai") ||
				strings.Contains(low, "mlops") || strings.Contains(low, "cloud") {
				techHint = true
			}
		}
	}
	if len(out) == 0 && techHint {
		add("Software Development")
		add("Technology, Information and Internet")
		add("Technology, Information and Internet")
	}
	// Cap to a few industries - keeps search focused + credits lower.
	if len(out) > 4 {
		out = out[:4]
	}
	return out
}

// mapCompanySizesToClay maps SMB / Mid Market / Enterprise labels → Clay company_sizes enums.
// employee_min/max are ignored (product uses market labels only).
func mapCompanySizesToClay(sizes []string, empMin, empMax int) []string {
	_ = empMin
	_ = empMax
	// Clay: "1","2-10","11-50","51-200","201-500","501-1,000","1,001-5,000","5,001-10,000","10,001+"
	clayBands := []struct {
		label string
		min   int
		max   int // inclusive; 0 = open
	}{
		{"1", 1, 1},
		{"2-10", 2, 10},
		{"11-50", 11, 50},
		{"51-200", 51, 200},
		{"201-500", 201, 500},
		{"501-1,000", 501, 1000},
		{"1,001-5,000", 1001, 5000},
		{"5,001-10,000", 5001, 10000},
		{"10,001+", 10001, 0},
	}

	want := map[string]bool{}
	// Product ladder (matches sizeBounds / productSizeBounds):
	//   SMB + Mid → 1–500 | Mid only → 250–500 | SMB only → 1–250 | Enterprise → 500+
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
		default:
			for _, b := range clayBands {
				if strings.EqualFold(b.label, strings.TrimSpace(s)) {
					want[b.label] = true
				}
			}
		}
	}
	switch {
	case hasMid && !hasSMB && !hasStartup && !hasEnt:
		// Mid only → ~250–500
		want["201-500"] = true
	case hasEnt && !hasSMB && !hasStartup && !hasMid:
		// Enterprise only → 500+ no upper
		want["501-1,000"] = true
		want["1,001-5,000"] = true
		want["5,001-10,000"] = true
		want["10,001+"] = true
	case hasEnt:
		// Enterprise + smaller: all bands from lo up (open upper)
		if hasMid && !hasSMB && !hasStartup {
			want["201-500"] = true
		} else {
			want["1"] = true
			want["2-10"] = true
			want["11-50"] = true
			want["51-200"] = true
			want["201-500"] = true
		}
		want["501-1,000"] = true
		want["1,001-5,000"] = true
		want["5,001-10,000"] = true
		want["10,001+"] = true
	case (hasSMB || hasStartup) && !hasMid:
		// SMB / startup only → ≤250
		want["1"] = true
		want["2-10"] = true
		want["11-50"] = true
		want["51-200"] = true
	case hasSMB || hasMid || hasStartup:
		// SMB + Mid → 1–500
		want["1"] = true
		want["2-10"] = true
		want["11-50"] = true
		want["51-200"] = true
		want["201-500"] = true
	}
	var out []string
	for _, b := range clayBands {
		if want[b.label] {
			out = append(out, b.label)
		}
	}
	return out
}

func normalizeCountryName(r string) string {
	switch strings.ToLower(strings.TrimSpace(r)) {
	case "us", "usa":
		return "United States"
	case "uk", "gb":
		return "United Kingdom"
	default:
		return strings.TrimSpace(r)
	}
}

// mapClayPersonRecord converts one Clay search hit into our PersonLead.
// ok=false means drop (missing identity, or optional company/person gate fail).
// applyGate=false skips QualifyLead so callers can stamp company firmographics first
// (company-first path).
func mapClayPersonRecord(raw map[string]any, exp *ExportRequest, signalKind string, applyGate bool) (PersonLead, bool) {
	kind := NormalizeSignalKind(signalKind)
	if kind == "" {
		kind = signalstore.KindJobChange
	}
	name := strField(raw, "name")
	if name == "" {
		name = strings.TrimSpace(strField(raw, "first_name") + " " + strField(raw, "last_name"))
	}
	title := strField(raw, "latest_experience_title")
	if title == "" {
		title = strField(raw, "title")
	}
	company := strField(raw, "latest_experience_company")
	if company == "" {
		company = strField(raw, "company_name")
	}
	li := strField(raw, "url")
	if li == "" {
		li = strField(raw, "linkedin_url")
	}
	email := strField(raw, "email")
	if email == "" {
		email = strField(raw, "work_email")
	}
	start := strField(raw, "latest_experience_start_date")
	if start == "" {
		start = strField(raw, "job_change_date")
	}

	name = strings.TrimSpace(name)
	title = strings.TrimSpace(title)
	company = strings.TrimSpace(company)
	li = NormalizeLinkedInProfileURL(li)
	if name == "" || company == "" {
		return PersonLead{}, false
	}
	// Never ingest contacts without a usable LinkedIn /in/ profile URL.
	if li == "" {
		return PersonLead{}, false
	}

	// Company enrichment fields when Clay / its data providers return them.
	// Description is Clay-only — never scraped by Scout.
	industry := firstStrField(raw,
		"company_industry", "industry", "latest_experience_company_industry",
		"organization_industry", "companyIndustry")
	hq := firstStrField(raw,
		"company_hq_country", "company_country", "hq_country", "headquarters_country",
		"company_location_country", "organization_country")
	desc := firstStrField(raw,
		"company_description", "organization_description", "company_about", "description",
		"company_linkedin_description", "linkedin_description", "firmographic_description",
		"enriched_description", "company_summary", "organization_summary", "full_description",
		"short_description", "long_description", "company_overview", "overview", "about")
	sizeLabel := firstStrField(raw,
		"company_size", "company_sizes", "employee_count_range", "organization_size")
	empCount := intField(raw, "company_employee_count", "employee_count", "employees", "organization_headcount")
	if empCount <= 0 && sizeLabel != "" {
		if n, ok := parseEmployeeCount(sizeLabel); ok {
			empCount = n
		}
	}
	coLI := firstStrField(raw, "company_linkedin_url", "company_url", "latest_experience_company_linkedin_url")

	lead := PersonLead{
		SignalKind:           kind,
		Name:                 name,
		Title:                title,
		CompanyName:          company,
		CompanyDomain:        domainFromMap(raw),
		LinkedInURL:          li,
		Email:                strings.TrimSpace(email),
		PhotoURL:             photoURLFromLinkedIn(li, raw),
		SourceURL:            li,
		JobChangeDate:        start,
		CompanyIndustry:      industry,
		CompanyEmployeeCount: empCount,
		CompanySizeLabel:     sizeLabel,
		CompanyHQCountry:     hq,
		CompanyDescription:   desc,
		CompanyLinkedInURL:   coLI,
	}

	window := 150
	if exp != nil && exp.JobChangeMaxDays > 0 {
		window = exp.JobChangeMaxDays
	}
	lead.Snippet = claySnippet(kind, title, company, start, window)

	// Optional early gate (people-first path). Company-first maps with
	// applyGate=false, stamps description, then QualifyLead.
	if applyGate {
		if exp != nil {
			dec := QualifyLead(CriteriaFromExport(exp), lead)
			if !dec.Qualified {
				return PersonLead{}, false
			}
		} else if kind == signalstore.KindJobChange && start != "" && !isWithinDays(start, window) {
			return PersonLead{}, false
		}
	} else if kind == signalstore.KindJobChange && start != "" && !isWithinDays(start, window) {
		// Always drop stale job_change even when gate deferred.
		return PersonLead{}, false
	}

	return lead, true
}

func firstStrField(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v := strField(m, k); strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func intField(m map[string]any, keys ...string) int {
	for _, k := range keys {
		if m == nil {
			return 0
		}
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case int:
			if t > 0 {
				return t
			}
		case int64:
			if t > 0 {
				return int(t)
			}
		case float64:
			if t > 0 {
				return int(t)
			}
		case string:
			if n, ok := parseEmployeeCount(t); ok {
				return n
			}
		}
	}
	return 0
}

func claySnippet(kind, title, company, start string, window int) string {
	switch kind {
	case signalstore.KindHiring:
		return fmt.Sprintf("Hiring for ICP role · %s at %s", title, company)
	case signalstore.KindICPMatch:
		return fmt.Sprintf("Matches your ICP · %s at %s", title, company)
	default:
		if start != "" {
			return fmt.Sprintf("Current role since %s (≤%dd) · %s at %s", start, window, title, company)
		}
		return fmt.Sprintf("Job change within %dd · %s at %s", window, title, company)
	}
}

// photoURLFromLinkedIn picks a profile image for the Contacts avatar.
// Same path for job_change, hiring, and Matches your ICP.
// 1) Clay record fields if present (flat + nested photo/image/avatar/…)
// 2) unavatar.io LinkedIn resolver for the public profile slug (free, no setup)
func photoURLFromLinkedIn(linkedinURL string, raw map[string]any) string {
	if v := firstHTTPPhoto(raw); v != "" {
		return v
	}
	// Nested objects Clay sometimes returns (profile / person / data / image).
	for _, nest := range []string{"profile", "person", "data", "image", "photo", "avatar"} {
		if nested, ok := raw[nest].(map[string]any); ok {
			if v := firstHTTPPhoto(nested); v != "" {
				return v
			}
		}
	}
	slug := linkedInPublicID(linkedinURL)
	if slug == "" {
		return ""
	}
	// Free public avatar resolver. UI cascades to ui-avatars monogram if 429.
	return "https://unavatar.io/linkedin/" + slug
}

func firstHTTPPhoto(m map[string]any) string {
	if m == nil {
		return ""
	}
	for _, k := range []string{
		"photo_url", "photo", "profile_photo", "profile_picture",
		"avatar", "avatar_url", "image", "image_url", "picture", "picture_url",
		"profilePicture", "profilePictureUrl", "profile_pic", "headshot",
		"photoUrl", "imageUrl", "pictureUrl", "avatarUrl",
		"profile_image_url", "profileImageUrl", "Profile Image URL",
	} {
		if v := strings.TrimSpace(strField(m, k)); v != "" && strings.HasPrefix(strings.ToLower(v), "http") {
			return v
		}
	}
	return ""
}

// linkedInPublicID extracts "jane-doe" from https://www.linkedin.com/in/jane-doe/...
func linkedInPublicID(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	u = strings.TrimSuffix(u, "/")
	low := strings.ToLower(u)
	// Normalize
	if i := strings.Index(low, "linkedin.com/in/"); i >= 0 {
		rest := u[i+len("linkedin.com/in/"):]
		// strip query/fragment
		if j := strings.IndexAny(rest, "?#"); j >= 0 {
			rest = rest[:j]
		}
		rest = strings.Trim(rest, "/")
		// first path segment only
		if j := strings.Index(rest, "/"); j >= 0 {
			rest = rest[:j]
		}
		// URL-decode minimal cases
		rest = strings.TrimSpace(rest)
		if rest == "" || strings.Contains(rest, " ") {
			return ""
		}
		return rest
	}
	return ""
}

// expandTitleKeywords turns ICP titles into Clay job_title_keywords.
// Prefer functional titles (finance, billing, privacy…) over bare CEO/Founder
// so Clay search does not become a global "recent job change" celebrity pool.
func expandTitleKeywords(titles []string) []string {
	seen := map[string]bool{}
	var functional, generic []string
	add := func(dst *[]string, s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}
		k := strings.ToLower(s)
		if seen[k] {
			return
		}
		seen[k] = true
		*dst = append(*dst, s)
	}
	for _, t := range titles {
		low := strings.ToLower(strings.TrimSpace(t))
		if low == "" {
			continue
		}
		if isGenericExecutiveTitle(low) {
			add(&generic, t)
			continue
		}
		add(&functional, t)
		// Tight family expansions (do NOT fan "revenue" into full sales stack —
		// that made Metaview RevOps match a billing ICP).
		switch {
		case strings.Contains(low, "billing") || strings.Contains(low, "monetization") ||
			strings.Contains(low, "quote-to-cash"):
			add(&functional, "Head of Billing")
			add(&functional, "VP Billing")
			add(&functional, "Billing")
			add(&functional, "Monetization")
		case strings.Contains(low, "finance") || strings.Contains(low, "cfo") ||
			strings.Contains(low, "controller") || strings.Contains(low, "accounting"):
			add(&functional, "CFO")
			add(&functional, "VP Finance")
			add(&functional, "Head of Finance")
			add(&functional, "Finance")
		case strings.Contains(low, "privacy") || strings.Contains(low, "compliance") ||
			strings.Contains(low, "dpo") || strings.Contains(low, "data protection"):
			add(&functional, "DPO")
			add(&functional, "Chief Privacy Officer")
			add(&functional, "Head of Compliance")
			add(&functional, "Privacy")
		case strings.Contains(low, "sales") || strings.Contains(low, "sdr") ||
			strings.Contains(low, "account executive") || low == "cro" ||
			strings.Contains(low, "chief revenue"):
			add(&functional, "sales")
			add(&functional, "Head of Sales")
			add(&functional, "VP Sales")
			add(&functional, "Director of Sales")
		case strings.Contains(low, "revenue") && !strings.Contains(low, "chief revenue"):
			// "Head of Revenue" / monetization-adjacent — keep revenue, not AE/SDR.
			add(&functional, "Head of Revenue")
			add(&functional, "Revenue")
			add(&functional, "Monetization")
		}
	}
	// Functional first so Clay batches hit the real buyer roles before CEO.
	out := append(functional, generic...)
	if len(out) == 0 {
		return nil
	}
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}

func isGenericExecutiveTitle(low string) bool {
	low = strings.TrimSpace(low)
	if low == "" {
		return false
	}
	// Exact-ish generic exec labels (not "CEO of Sales" etc.).
	generics := []string{
		"ceo", "founder", "co-founder", "cofounder", "owner", "president",
		"founder & ceo", "founder and ceo", "co-founder & ceo", "co-founder and ceo",
		"chief executive officer", "managing director",
	}
	for _, g := range generics {
		if low == g {
			return true
		}
	}
	// Bare "Founder & CEO" style without a function word.
	if (strings.Contains(low, "founder") || strings.Contains(low, "ceo") || strings.Contains(low, "chief executive")) &&
		!strings.Contains(low, "sales") && !strings.Contains(low, "finance") &&
		!strings.Contains(low, "marketing") && !strings.Contains(low, "product") &&
		!strings.Contains(low, "technology") && !strings.Contains(low, "revenue") &&
		!strings.Contains(low, "billing") && !strings.Contains(low, "privacy") &&
		!strings.Contains(low, "compliance") && !strings.Contains(low, "engineering") {
		// Multi-word pure exec
		if strings.Count(low, " ") <= 3 {
			return true
		}
	}
	return false
}

// functionalICPTitles are non-generic buyer roles (CFO, Head of Billing, DPO…).
func functionalICPTitles(titles []string) []string {
	var out []string
	for _, t := range titles {
		low := strings.ToLower(strings.TrimSpace(t))
		if low == "" || isGenericExecutiveTitle(low) {
			continue
		}
		out = append(out, t)
	}
	return out
}

// isSpecializedBuyerICP is true when functional titles target a domain other
// than generic sales/eng (finance, billing, privacy, compliance, legal…).
func isSpecializedBuyerICP(functional []string) bool {
	for _, t := range functional {
		low := strings.ToLower(t)
		if strings.Contains(low, "finance") || strings.Contains(low, "cfo") ||
			strings.Contains(low, "billing") || strings.Contains(low, "monetization") ||
			strings.Contains(low, "privacy") || strings.Contains(low, "compliance") ||
			strings.Contains(low, "dpo") || strings.Contains(low, "data protection") ||
			strings.Contains(low, "legal") || strings.Contains(low, "controller") ||
			strings.Contains(low, "accounting") || strings.Contains(low, "procurement") {
			return true
		}
	}
	return false
}

func isSalesHeavyICP(titles []string) bool {
	sales, other := 0, 0
	for _, t := range titles {
		low := strings.ToLower(t)
		if strings.Contains(low, "sales") || strings.Contains(low, "sdr") ||
			strings.Contains(low, "account executive") || strings.Contains(low, "cro") ||
			strings.Contains(low, "revenue") || strings.Contains(low, "business development") {
			sales++
		} else if strings.Contains(low, "cto") || strings.Contains(low, "engineer") ||
			strings.Contains(low, "engineering") {
			other++
		}
	}
	return sales > 0 && sales >= other
}

// TitleMatchesICPForTest exposes titleMatchesICP for unit tests.
func TitleMatchesICPForTest(personTitle string, icpTitles []string) bool {
	return titleMatchesICP(personTitle, icpTitles)
}

// LinkedInPublicIDForTest / PhotoURLFromLinkedInForTest - test hooks.
func LinkedInPublicIDForTest(u string) string { return linkedInPublicID(u) }
func PhotoURLFromLinkedInForTest(u string, raw map[string]any) string {
	return photoURLFromLinkedIn(u, raw)
}

// titleMatchesICP requires the person title to relate to at least one ICP title.
// Specialized buyer ICPs (finance/billing/privacy…) reject bare Founder/CEO so
// discovery does not reuse a celebrity job-change pool across campaigns.
func titleMatchesICP(personTitle string, icpTitles []string) bool {
	pt := strings.ToLower(strings.TrimSpace(personTitle))
	if pt == "" {
		return false
	}
	// False CTO: Chief Talent Officer
	if strings.Contains(pt, "talent") && !icpHasKeyword(icpTitles, "talent") {
		return false
	}

	functional := functionalICPTitles(icpTitles)
	// Pure Founder/CEO only fails when ICP has specialized functional roles.
	// Sales ICPs that list "Founder" as a buyer still allow Founder matches.
	if isGenericExecutiveTitle(pt) && isSpecializedBuyerICP(functional) {
		return false
	}

	matchSet := icpTitles
	if isSpecializedBuyerICP(functional) {
		// Match against functional titles first; still allow explicit generic
		// only when person is not bare-exec (already rejected above).
		matchSet = functional
	}

	// Monetization ↔ revenue/billing synonym (Alguna-style ICPs).
	if strings.Contains(pt, "monetization") &&
		(icpHasKeyword(icpTitles, "revenue") || icpHasKeyword(icpTitles, "billing") ||
			icpHasKeyword(icpTitles, "monetization") || icpHasKeyword(icpTitles, "finance")) {
		return true
	}

	salesICP := isSalesHeavyICP(icpTitles)
	if salesICP {
		// Must look sales-ish
		salesHints := []string{"sales", "revenue", "sdr", "account executive", "business development",
			"growth", "cro", "commercial", "gtm", "go-to-market", "partnerships"}
		ok := false
		for _, h := range salesHints {
			if strings.Contains(pt, h) {
				ok = true
				break
			}
		}
		// Hard reject pure eng/CTO for sales ICP
		if strings.Contains(pt, "engineer") || strings.Contains(pt, "engineering") ||
			(strings.Contains(pt, "cto") && !strings.Contains(pt, "sales")) ||
			strings.Contains(pt, "software") {
			// allow if also sales e.g. "Sales Engineer"
			if !strings.Contains(pt, "sales") {
				return false
			}
		}
		if !ok {
			// still allow exact ICP title phrase match
			for _, t := range matchSet {
				tl := strings.ToLower(strings.TrimSpace(t))
				if tl != "" && (strings.Contains(pt, tl) || strings.Contains(tl, pt)) {
					return true
				}
			}
			return false
		}
	}

	for _, t := range matchSet {
		tl := strings.ToLower(strings.TrimSpace(t))
		if tl == "" {
			continue
		}
		if strings.Contains(pt, tl) || strings.Contains(tl, pt) {
			return true
		}
		// Common abbreviations
		if titleAbbrevMatch(pt, tl) {
			return true
		}
		// Token overlap: significant words — but not single generic "head"/"vp" alone.
		if titleTokenOverlap(pt, tl) {
			return true
		}
	}
	return false
}

func titleAbbrevMatch(person, icp string) bool {
	// Map short ICP forms to phrases often used on LinkedIn.
	pairs := [][2]string{
		{"cto", "chief technology"},
		{"cto", "chief technical"},
		{"ceo", "chief executive"},
		{"cfo", "chief financial"},
		{"cmo", "chief marketing"},
		{"cro", "chief revenue"},
		{"coo", "chief operating"},
		{"vp", "vice president"},
		{"svp", "senior vice president"},
		{"evp", "executive vice president"},
	}
	for _, p := range pairs {
		if (icp == p[0] || strings.Contains(icp, p[0])) && strings.Contains(person, p[1]) {
			return true
		}
		if (person == p[0] || strings.Contains(person, p[0])) && strings.Contains(icp, p[1]) {
			return true
		}
	}
	return false
}

func icpHasKeyword(titles []string, kw string) bool {
	kw = strings.ToLower(kw)
	for _, t := range titles {
		if strings.Contains(strings.ToLower(t), kw) {
			return true
		}
	}
	return false
}

func titleTokenOverlap(person, icp string) bool {
	stop := map[string]bool{
		"of": true, "and": true, "the": true, "a": true, "&": true, "|": true,
		"at": true, "for": true, "in": true, "to": true,
	}
	ptoks := strings.FieldsFunc(person, func(r rune) bool {
		return r == ' ' || r == '/' || r == '|' || r == ',' || r == '-'
	})
	itoks := strings.FieldsFunc(icp, func(r rune) bool {
		return r == ' ' || r == '/' || r == '|' || r == ',' || r == '-'
	})
	iset := map[string]bool{}
	for _, t := range itoks {
		t = strings.ToLower(strings.TrimSpace(t))
		if len(t) < 3 || stop[t] {
			continue
		}
		iset[t] = true
	}
	if len(iset) == 0 {
		return false
	}
	hits := 0
	for _, t := range ptoks {
		t = strings.ToLower(strings.TrimSpace(t))
		if iset[t] {
			hits++
		}
	}
	// Need at least one strong function token — never pass on lone "head"/"vp"/"ceo".
	weakAlone := map[string]bool{
		"head": true, "vp": true, "svp": true, "evp": true, "chief": true,
		"director": true, "manager": true, "lead": true, "senior": true,
		"global": true, "group": true, "officer": true,
	}
	if len(iset) == 1 {
		for t := range iset {
			if weakAlone[t] {
				return false
			}
			return hits >= 1
		}
	}
	// Require 2+ content hits, or one strong family token (sales/finance/billing…).
	strong := hits >= 1 && (iset["sales"] || iset["finance"] || iset["billing"] ||
		iset["monetization"] || iset["privacy"] || iset["compliance"] ||
		iset["revenue"] || iset["cfo"] || iset["cro"] || iset["dpo"])
	return hits >= 2 || strong
}

func domainFromMap(raw map[string]any) string {
	for _, k := range []string{"company_domain", "domain", "latest_experience_company_domain"} {
		if v := strField(raw, k); v != "" {
			return v
		}
	}
	return ""
}

func strField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	switch t := v.(type) {
	case string:
		return t
	case float64:
		return fmt.Sprintf("%.0f", t)
	default:
		return strings.TrimSpace(fmt.Sprint(t))
	}
}

func isWithinDays(dateStr string, days int) bool {
	dateStr = strings.TrimSpace(dateStr)
	if dateStr == "" || days <= 0 {
		return true
	}
	// Accept YYYY-MM-DD or RFC3339 prefix.
	if len(dateStr) >= 10 {
		dateStr = dateStr[:10]
	}
	t, err := time.Parse("2006-01-02", dateStr)
	if err != nil {
		return true
	}
	return time.Since(t) <= time.Duration(days)*24*time.Hour
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
