package clay

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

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

func companyFirstMaxCompanies() int {
	// Multi-search accumulation (≤50 per free search_id). Wide top-of-funnel
	// so ~40+ people survive the strict post-enrich gate.
	n := DefaultMaxLeads
	if v := strings.TrimSpace(os.Getenv("CLAY_COMPANY_MAX")); v != "" {
		if x, err := strconv.Atoi(v); err == nil && x > 0 {
			n = x
		}
	}
	if n > 1000 {
		n = 1000
	}
	return n
}

func companyFirstPeoplePerCompany() int {
	// Product default: ONE contact per company (top ICP title only).
	n := 1
	if v := strings.TrimSpace(os.Getenv("CLAY_PEOPLE_PER_COMPANY")); v != "" {
		if x, err := strconv.Atoi(v); err == nil && x > 0 {
			n = x
		}
	}
	if n > 3 {
		n = 3
	}
	return n
}

// companySearchBudget = how many companies to pull before fitting people.
// Wide top-of-funnel: pad ~1.5× so company-fit + title gates still leave ≥40 people.
func companySearchBudget(limit, configuredMax int) int {
	if limit <= 0 {
		limit = DefaultMaxLeads
	}
	need := limit + limit/2 // ~1.5× pad for gate drop
	if need < 40 {
		need = 40
	}
	if configuredMax <= 0 {
		configuredMax = DefaultMaxLeads
	}
	if need > configuredMax {
		need = configuredMax
	}
	return need
}

// CompanySearchBudgetForTest exposes companySearchBudget for unit tests.
func CompanySearchBudgetForTest(limit, configuredMax int) int {
	return companySearchBudget(limit, configuredMax)
}

// SearchCompanyFirst is the product discovery path:
//  1. Clay companies search by ICP size / geo / software-tech industries
//  2. Company-fit gate using description + industry + size + exclusions
//  3. ONE person per surviving company — highest-priority ICP title first
//     (e.g. CMO, else next title in ICP list)
//
// Contacts still show people; rejected companies never spend people-search credits.
func (c *PublicClient) SearchCompanyFirst(ctx context.Context, exp *ExportRequest, limit int) ([]PersonLead, error) {
	if c == nil || c.APIKey == "" {
		return nil, fmt.Errorf("clay: public API key empty")
	}
	if limit <= 0 {
		limit = DefaultMaxLeads
	}
	// Wide top-of-funnel: pull many companies/people; strict gate keeps ~40+.
	if limit > 1000 {
		limit = 1000
	}
	if exp == nil {
		return nil, fmt.Errorf("clay: export request is nil")
	}

	// Pull ≈ people target. Stop early once `limit` people filled.
	maxCos := companySearchBudget(limit, companyFirstMaxCompanies())
	_ = companyFirstPeoplePerCompany() // default 1; bestPersonAtCompany always returns one

	rawCos, err := c.SearchCompanies(ctx, exp, maxCos)
	if err != nil {
		return nil, fmt.Errorf("clay: company-first search: %w", err)
	}
	if len(rawCos) == 0 {
		return nil, fmt.Errorf("clay: company-first: 0 companies for ICP filters")
	}

	icp := CriteriaFromExport(exp)
	seenLI := map[string]bool{}
	seenCompany := map[string]bool{} // one UI contact per company
	var all []PersonLead
	fitPassed := 0
	fitDropped := 0

	// Prefer job_change people first, then icp_match fill for companies still empty.
	kinds := []string{signalstore.KindJobChange, signalstore.KindICPMatch}
	if exp != nil && len(exp.Queries) > 0 {
		kinds = signalKindsToSearch(exp)
		var filtered []string
		for _, k := range kinds {
			if k == signalstore.KindHiring {
				continue
			}
			filtered = append(filtered, k)
		}
		if len(filtered) > 0 {
			kinds = filtered
		}
	}

	titles := icpTitlePriority(exp)

	// Stream: for each company → ICP fit? → one top-title person → stop at limit.
	// Do NOT pre-filter all companies then over-fetch people; stop when we have enough leads.
	for _, kind := range kinds {
		if len(all) >= limit {
			break
		}
		for _, co := range rawCos {
			if len(all) >= limit {
				break // e.g. first 35 good leads under 50 — done
			}
			coKey := strings.ToLower(strings.TrimSpace(co.Name))
			if coKey == "" || seenCompany[coKey] {
				continue
			}
			if !QualifyCompany(icp, co) {
				fitDropped++
				continue // drop bad co — never search people there
			}
			fitPassed++

			// ONE person: walk ICP titles in order (CMO → VP Sales → …).
			p, found := c.bestPersonAtCompany(ctx, exp, co, kind, titles, icp, seenLI)
			if !found {
				continue
			}
			seenCompany[coKey] = true
			all = append(all, p)
		}
	}

	// Optional hiring top-up only when the export explicitly asks for hiring.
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

	if len(all) == 0 {
		return nil, fmt.Errorf("clay: company-first: %d companies passed fit but 0 ICP-title people found (searched %d)", fitPassed, len(rawCos))
	}
	return CapLeads(all, limit), nil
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

// bestPersonAtCompany tries ICP titles in priority order until one qualifies.
// Example: CMO first; if none, Sales Manager; stop at first hit (1 per company).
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
	for _, title := range titles {
		people, err := c.peopleAtCompanyWithTitles(ctx, exp, co.Name, signalKind, []string{title}, 1, seenLI)
		if err != nil || len(people) == 0 {
			continue
		}
		for _, p := range people {
			stampCompanyHit(&p, co)
			// Company already passed QualifyCompany (industry/size/region/exclude).
			// Only re-check person title + need_trigger when triggers are configured
			// (empty triggers = fail-closed at people-first, but here company already
			// survived the ICP company gate).
			if exp != nil && len(exp.Titles) > 0 && !titleMatchesICP(p.Title, exp.Titles) {
				continue
			}
			if nt := needTriggerMatch(icp, p); !nt.OK && !nt.Skip {
				// Hard fail on about present but wrong product need.
				continue
			}
			if nt := needTriggerMatch(icp, p); nt.Skip && len(usableNeedTriggers(icp.NeedTriggers)) > 0 {
				// About missing while triggers required — do not invent fit.
				continue
			}
			if strings.TrimSpace(p.Snippet) == "" || strings.HasPrefix(p.Snippet, "Clay") {
				p.Snippet = companyFirstSnippet(signalKind, p.Title, co)
			}
			return p, true
		}
	}
	return PersonLead{}, false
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
	if !industryMatch(icp, stub).OK {
		return false
	}
	if !sizeMatch(icp, stub).OK {
		return false
	}
	if !regionMatch(icp, stub).OK {
		return false
	}
	if !notExcluded(icp, stub).OK {
		return false
	}
	return true
}

// SearchCompanies pulls Clay company rows for the ICP (description included).
// Free plan: ≤50 per search_id — we multi-search across industry slices to
// accumulate up to `limit` (500–1000) for a wide top-of-funnel.
func (c *PublicClient) SearchCompanies(ctx context.Context, exp *ExportRequest, limit int) ([]CompanyHit, error) {
	if c == nil || c.APIKey == "" {
		return nil, fmt.Errorf("clay: public API key empty")
	}
	if limit <= 0 {
		limit = DefaultMaxLeads
	}
	if limit > 1000 {
		limit = 1000
	}

	base := companyFiltersFromExport(exp)
	// Clay Public API filters-mode enum is only "people" | "companies" (plural).
	// Never send "company" — API returns 400 invalid enum.
	filterVariants := companyFilterVariants(base, exp)
	seen := map[string]bool{}
	var all []CompanyHit
	var lastErr error
	perSearch := maxResultsPerSearch()

	for _, filters := range filterVariants {
		if len(all) >= limit {
			break
		}
		searchID, err := c.createSearch(ctx, "companies", filters)
		if err != nil {
			lastErr = err
			if strings.Contains(err.Error(), "400") || strings.Contains(strings.ToLower(err.Error()), "filter") {
				soft := copyFilters(filters)
				delete(soft, "company_industries_include")
				delete(soft, "industries_include")
				searchID, err = c.createSearch(ctx, "companies", soft)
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
			if isPlanLimitErr(err) && len(all) > 0 {
				break
			}
			continue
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
// run multiple free 50-result searches (per industry / region slice).
func companyFilterVariants(base map[string]any, exp *ExportRequest) []map[string]any {
	var out []map[string]any
	// Always try full filter first.
	out = append(out, copyFilters(base))

	// Per-industry slices when Clay returns a packed 50 for the combined filter.
	if exp != nil && len(exp.Industries) > 1 {
		for _, ind := range exp.Industries {
			ind = strings.TrimSpace(ind)
			if ind == "" {
				continue
			}
			f := copyFilters(base)
			if mapped := mapIndustriesToClay([]string{ind}); len(mapped) > 0 {
				f["company_industries_include"] = mapped
			} else {
				// Keep label as-is if mapper returns nothing useful.
				f["company_industries_include"] = []string{ind}
			}
			out = append(out, f)
		}
	}
	// Per-region slices for geo volume (same key as companyFiltersFromExport).
	if exp != nil && len(exp.Regions) > 1 {
		for _, r := range exp.Regions {
			r = strings.TrimSpace(r)
			if r == "" || isVagueRegionName(strings.ToLower(r)) {
				continue
			}
			f := copyFilters(base)
			f["location_countries_include"] = []string{normalizeCountryName(r)}
			out = append(out, f)
		}
	}
	// Soft pass without industry (size+geo only) as last resort for volume.
	soft := copyFilters(base)
	delete(soft, "company_industries_include")
	delete(soft, "industries_include")
	out = append(out, soft)

	// Cap variants so we don't burn unlimited credits on one run.
	if len(out) > 16 {
		out = out[:16]
	}
	return out
}

// companyFiltersFromExport maps ICP → Clay companies search filters.
// Uses software/tech industry enums (not bare Financial Services) + size + geo.
func companyFiltersFromExport(exp *ExportRequest) map[string]any {
	f := map[string]any{}
	if exp == nil {
		return f
	}
	if inds := mapIndustriesToClay(exp.Industries); len(inds) > 0 {
		f["company_industries_include"] = inds
	}
	if sizes := mapCompanySizesToClay(exp.CompanySizes, 0, 0); len(sizes) > 0 {
		f["company_sizes"] = sizes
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
		f["location_countries_include"] = countries
	}
	return f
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

// extractCompanyAbout pulls LinkedIn/Clay About-style text from many field shapes.
func extractCompanyAbout(m map[string]any) string {
	// Preferred explicit fields first.
	if d := firstStrField(m,
		"description", "company_description", "organization_description",
		"about", "company_about", "overview", "tagline", "summary",
		"short_description", "long_description", "company_overview",
		"organization_about", "bio", "blurb"); d != "" {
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
