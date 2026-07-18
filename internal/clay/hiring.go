package clay

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// jobHit is one open role from Clay jobs search (or webhook).
type jobHit struct {
	CompanyName string
	JobTitle    string
	JobURL      string // proof link (LinkedIn job or careers URL)
	Location    string
}

// SearchHiringLeads finds companies hiring for ICP titles, then finds ICP people
// at those companies. Each person lead has SignalKind=hiring and SourceURL=job proof.
//
// Uses Clay Public API jobs search when available (trial/credits). Falls back to
// CLAY_HIRING_FIND_URL webhook if jobs search is unsupported on the plan.
func (c *PublicClient) SearchHiringLeads(
	ctx context.Context,
	exp *ExportRequest,
	limit int,
	seenLI map[string]bool,
) ([]PersonLead, error) {
	if c == nil || c.APIKey == "" {
		return nil, fmt.Errorf("clay: public API key empty")
	}
	if limit <= 0 {
		return nil, nil
	}
	if seenLI == nil {
		seenLI = map[string]bool{}
	}

	// Optional webhook that returns { "leads": [ PersonLead with signal_kind hiring + source_url ] }
	if u := strings.TrimSpace(os.Getenv("CLAY_HIRING_FIND_URL")); u != "" {
		env := NewEnvClient()
		env.APIKey = c.APIKey
		env.FindURL = u
		env.HTTP = c.HTTP
		hireExp := *exp
		hireExp.MaxLeads = limit
		// Only hiring query so webhook can special-case.
		hireExp.Queries = []SignalQuery{{SignalKind: signalstore.KindHiring, Titles: exp.Titles}}
		leads, err := env.findViaURL(ctx, &hireExp, limit)
		if err == nil && len(leads) > 0 {
			var out []PersonLead
			for _, l := range leads {
				l.SignalKind = signalstore.KindHiring
				key := strings.ToLower(strings.TrimSpace(l.LinkedInURL))
				if key == "" || seenLI[key] {
					continue
				}
				seenLI[key] = true
				out = append(out, l)
				if len(out) >= limit {
					break
				}
			}
			return out, nil
		}
	}

	jobs, err := c.searchOpenJobs(ctx, exp, max(limit*2, 20))
	if err != nil || len(jobs) == 0 {
		// Soft-fail: hiring slot may be empty this run; other signals still fill.
		return nil, err
	}

	// Cap companies so we don't burn all trial credits on people enrich.
	maxCompanies := limit
	if maxCompanies > 15 {
		maxCompanies = 15
	}
	if len(jobs) > maxCompanies {
		jobs = jobs[:maxCompanies]
	}

	var out []PersonLead
	for _, job := range jobs {
		if len(out) >= limit {
			break
		}
		need := limit - len(out)
		if need > 2 {
			need = 2 // at most 2 ICP people per hiring company
		}
		people, perr := c.peopleAtCompany(ctx, exp, job.CompanyName, signalstore.KindHiring, need, seenLI)
		if perr != nil {
			continue
		}
		for i := range people {
			// Proof = job/post URL when Clay returned one.
			if job.JobURL != "" {
				people[i].SourceURL = job.JobURL
			}
			people[i].SignalKind = signalstore.KindHiring
			people[i].Snippet = fmt.Sprintf("Hiring: open %q at %s", job.JobTitle, job.CompanyName)
		}
		out = append(out, people...)
	}
	return out, nil
}

// searchOpenJobs tries Clay filters-mode with source_type "jobs" (credit path).
func (c *PublicClient) searchOpenJobs(ctx context.Context, exp *ExportRequest, limit int) ([]jobHit, error) {
	titles := exp.Titles
	if len(titles) == 0 {
		titles = []string{"sales", "Account Executive", "VP Sales"}
	}
	// Keep job-title keywords tight (ICP open roles only).
	kw := expandTitleKeywords(titles)
	if len(kw) > 6 {
		kw = kw[:6]
	}

	filters := map[string]any{
		"job_title_keywords": kw,
	}
	// Location countries when we have them.
	if exp != nil {
		var countries []string
		for _, r := range exp.Regions {
			r = strings.TrimSpace(r)
			if r == "" || isVagueRegionName(strings.ToLower(r)) {
				continue
			}
			countries = append(countries, normalizeCountryName(r))
		}
		if len(countries) > 0 {
			if len(countries) > 3 {
				countries = countries[:3]
			}
			filters["location_countries_include"] = countries
		}
	}

	// Try common source_type names Clay may accept for jobs.
	var lastErr error
	for _, src := range []string{"jobs", "job", "linkedin_jobs"} {
		searchID, err := c.createSearch(ctx, src, filters)
		if err != nil {
			lastErr = err
			continue
		}
		need := limit
		if need > maxResultsPerSearch() {
			need = maxResultsPerSearch()
		}
		page, _, err := c.runSearch(ctx, searchID, need)
		if err != nil {
			lastErr = err
			continue
		}
		hits := mapJobRecords(page)
		if len(hits) > 0 {
			return hits, nil
		}
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("clay: jobs search returned 0 open roles for ICP titles")
}

func mapJobRecords(page []map[string]any) []jobHit {
	var out []jobHit
	seenCo := map[string]bool{}
	for _, raw := range page {
		// Do NOT use person "name" as job title — people-search rows mis-map as jobs.
		title := firstNonEmpty(
			strField(raw, "title"),
			strField(raw, "job_title"),
			strField(raw, "role"),
			strField(raw, "latest_experience_title"),
		)
		company := firstNonEmpty(
			strField(raw, "company_name"),
			strField(raw, "company"),
			strField(raw, "organization_name"),
			strField(raw, "latest_experience_company"),
		)
		url := firstNonEmpty(
			strField(raw, "url"),
			strField(raw, "job_url"),
			strField(raw, "linkedin_url"),
			strField(raw, "source_url"),
			strField(raw, "post_url"),
		)
		if company == "" || title == "" {
			continue
		}
		// Prefer rows with a real proof link.
		if url != "" && !strings.HasPrefix(strings.ToLower(url), "http") {
			url = ""
		}
		ck := strings.ToLower(company)
		if seenCo[ck] {
			continue
		}
		seenCo[ck] = true
		out = append(out, jobHit{
			CompanyName: company,
			JobTitle:    title,
			JobURL:      url,
			Location:    firstNonEmpty(strField(raw, "location"), strField(raw, "city")),
		})
	}
	return out
}

// peopleAtCompany finds ICP-title people currently at companyName (all ICP titles).
func (c *PublicClient) peopleAtCompany(
	ctx context.Context,
	exp *ExportRequest,
	companyName string,
	signalKind string,
	limit int,
	seenLI map[string]bool,
) ([]PersonLead, error) {
	var titles []string
	if exp != nil {
		titles = append(titles, exp.Titles...)
	}
	return c.peopleAtCompanyWithTitles(ctx, exp, companyName, signalKind, titles, limit, seenLI)
}

// peopleAtCompanyWithTitles searches one company for specific titles only
// (company-first uses a single title at a time for priority: CMO → next → …).
func (c *PublicClient) peopleAtCompanyWithTitles(
	ctx context.Context,
	exp *ExportRequest,
	companyName string,
	signalKind string,
	titles []string,
	limit int,
	seenLI map[string]bool,
) ([]PersonLead, error) {
	if limit <= 0 || strings.TrimSpace(companyName) == "" {
		return nil, nil
	}
	kind := NormalizeSignalKind(signalKind)
	if kind == "" {
		kind = signalstore.KindJobChange
	}
	base := peopleFiltersFromExport(exp)
	if kind != signalstore.KindJobChange {
		delete(base, "current_role_max_months_since_start_date")
	}
	// Scope to this company only (company-first / hiring paths).
	base["company_name_keywords"] = []string{companyName}

	// Title priority: use exact titles when provided; else full ICP batches.
	var batches [][]string
	if len(titles) > 0 {
		for _, t := range titles {
			t = strings.TrimSpace(t)
			if t == "" {
				continue
			}
			// One title per search keeps priority strict (first hit wins).
			batches = append(batches, expandTitleKeywords([]string{t}))
		}
	}
	if len(batches) == 0 {
		batches = titleKeywordBatches(base)
	}
	if len(batches) == 0 {
		batches = [][]string{{"sales"}}
	}

	var out []PersonLead
	var lastErr error
	for i := 0; i < len(batches) && len(out) < limit; i++ {
		filters := copyFilters(base)
		filters["job_title_keywords"] = batches[i]
		need := limit - len(out)
		if need > maxResultsPerSearch() {
			need = maxResultsPerSearch()
		}
		searchID, err := c.createSearch(ctx, "people", filters)
		if err != nil {
			// Retry without company filter key if API rejects it.
			if strings.Contains(err.Error(), "400") || strings.Contains(err.Error(), "filter") {
				delete(filters, "company_name_keywords")
				searchID, err = c.createSearch(ctx, "people", filters)
			}
			if err != nil {
				lastErr = err
				continue
			}
		}
		page, _, err := c.runSearch(ctx, searchID, need*3) // pull extra then filter company
		if err != nil {
			lastErr = err
			continue
		}
		for _, raw := range page {
			// Map without gate — company-first stamps desc then qualifies.
			lead, ok := mapClayPersonRecord(raw, exp, kind, false)
			if !ok {
				continue
			}
			// Always require employer match (company-first quality).
			if !companyNamesMatch(lead.CompanyName, companyName) {
				continue
			}
			idKey := LinkedInIdentityKey(lead.LinkedInURL)
			if idKey == "" {
				idKey = strings.ToLower(strings.TrimSpace(lead.LinkedInURL))
			}
			if idKey == "" || seenLI[idKey] {
				continue
			}
			seenLI[idKey] = true
			lead.SignalKind = kind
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

func companyNamesMatch(a, b string) bool {
	a = strings.ToLower(strings.TrimSpace(a))
	b = strings.ToLower(strings.TrimSpace(b))
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	return strings.Contains(a, b) || strings.Contains(b, a)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
