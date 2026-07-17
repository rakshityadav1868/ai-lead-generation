package coresignal

import (
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// ── ES-DSL field names (Coresignal multi-source schema) ──────────────────────
// VERIFIED against the live cdapi v2 collect responses (see cmd/smoke probe).
// Isolated here so a schema drift is a one-line edit.
const (
	// Employee fields.
	empTitleField    = "active_experience_title"
	empLocationField = "location_country"
	// empChangeField is the timestamp Coresignal sets when it identifies a job/
	// experience change - the real "recently changed jobs" signal. Ranging on it
	// both filters to recent changers AND guarantees the field is populated.
	// (Employees have NO top-level industry field, so industry is not filtered.)
	empChangeField = "experience_change_last_identified_at"

	// Employee identity fields for enrichment lookup.
	empLinkedInField  = "linkedin_url"
	empShorthandField = "linkedin_canonical_shorthand_name"

	// Company fields.
	coIndustryField = "industry"
	coCountryField  = "hq_country"
	// Funding lives in the nested last_funding_round object. exists gates to
	// funded companies; the dotted path ranges on the announcement date.
	coFundingExistsField = "last_funding_round"
	coFundingDateField   = "last_funding_round.announced_date"
)

// buildEmployeeQuery builds an ES-DSL body for people matching the ICP who
// recently changed roles (a job change identified within windowDays). Filters are
// best-effort: every present ICP dimension narrows the search; absent ones are
// omitted so the query never over-constrains into 0 results.
func buildEmployeeQuery(icp provider.ICP, windowDays int) map[string]any {
	var filters []any
	if terms := trimAll(icp.Titles); len(terms) > 0 {
		filters = append(filters, shouldMatch(empTitleField, terms))
	}
	if terms := trimAll(icp.Locations); len(terms) > 0 {
		filters = append(filters, shouldMatch(empLocationField, terms))
	}
	// Job-change gate: a change identified within the window.
	filters = append(filters, sinceRange(empChangeField, windowDays))
	return boolFilter(filters)
}

// buildEmployeeByURLQuery matches a single employee by their LinkedIn URL /
// shorthand for enrichment.
func buildEmployeeByURLQuery(linkedinURL string) map[string]any {
	shorthand := linkedinShorthand(linkedinURL)
	return boolFilter([]any{
		map[string]any{"match": map[string]any{empShorthandField: shorthand}},
	})
}

// buildCompanyFundingQuery builds an ES-DSL body for companies matching the ICP
// that raised within windowDays. Gated by exists(last_funding_round) so only
// funded companies are collected, plus a range on the nested announcement date.
func buildCompanyFundingQuery(icp provider.ICP, windowDays int) map[string]any {
	filters := []any{
		map[string]any{"exists": map[string]any{"field": coFundingExistsField}},
		sinceRange(coFundingDateField, windowDays),
	}
	if terms := trimAll(icp.Industries); len(terms) > 0 {
		filters = append(filters, shouldMatch(coIndustryField, terms))
	}
	if terms := trimAll(icp.Locations); len(terms) > 0 {
		filters = append(filters, shouldMatch(coCountryField, terms))
	}
	return boolFilter(filters)
}

// ── ES-DSL builders ──────────────────────────────────────────────────────────

// boolFilter wraps filter clauses in the standard bool/filter envelope. An empty
// filter set becomes match_all so the caller still gets results rather than an
// error.
func boolFilter(filters []any) map[string]any {
	if len(filters) == 0 {
		return map[string]any{"query": map[string]any{"match_all": map[string]any{}}}
	}
	return map[string]any{
		"query": map[string]any{
			"bool": map[string]any{"filter": filters},
		},
	}
}

// shouldMatch builds an OR (bool/should) over match clauses for one field, so any
// of the ICP terms qualifies. minimum_should_match:1 makes the should act as a
// filter requirement.
func shouldMatch(field string, terms []string) map[string]any {
	should := make([]any, 0, len(terms))
	for _, t := range terms {
		should = append(should, map[string]any{"match": map[string]any{field: t}})
	}
	return map[string]any{
		"bool": map[string]any{
			"should":               should,
			"minimum_should_match": 1,
		},
	}
}

// sinceRange builds a range clause "field >= now - windowDays" using an ISO date.
func sinceRange(field string, windowDays int) map[string]any {
	cutoff := time.Now().AddDate(0, 0, -windowDays).Format("2006-01-02")
	return map[string]any{
		"range": map[string]any{
			field: map[string]any{"gte": cutoff},
		},
	}
}

// ── record → canonical mappers ───────────────────────────────────────────────

// mapEmployee converts one collected employee record into a canonical Person,
// attaching a SignalJobChange when the record shows a recently-identified role
// change. Field names are the verified Coresignal multi-source employee schema.
func mapEmployee(rec map[string]any) (provider.Person, bool) {
	p := provider.Person{
		FullName:    str(rec["full_name"]),
		LinkedInURL: firstStr(rec, "linkedin_url"),
		Title:       firstStr(rec, "active_experience_title", "headline"),
		Headline:    str(rec["headline"]),
		Location:    firstStr(rec, "location_full", "location_country"),
		Email:       firstStr(rec, "primary_professional_email"),
		CompanyName: firstStr(rec, "active_experience_company_shorthand_name"),
		// active_experience_company_website is a real domain → a strong company
		// join key for the merge layer.
		CompanyDomain: firstStr(rec, "active_experience_company_website"),
	}
	if p.Email != "" {
		p.EmailStatus = str(rec["primary_professional_email_status"])
		if p.EmailStatus == "" {
			p.EmailStatus = "inferred"
		}
	}
	if p.FullName == "" && p.LinkedInURL == "" {
		return provider.Person{}, false
	}

	// Job-change signal: a change identified recently, or a recently-started role.
	changed := firstStr(rec, "experience_change_last_identified_at")
	_, recentlyStarted := rec["experience_recently_started"].([]any)
	hasStarted := recentlyStarted && len(rec["experience_recently_started"].([]any)) > 0
	if changed != "" || hasStarted {
		p.Signals = append(p.Signals, provider.Signal{
			Kind:       provider.SignalJobChange,
			Text:       jobChangeText(p.Title, changed),
			Source:     "coresignal",
			ObservedAt: time.Now(),
			Confidence: 0.8,
		})
	}
	p.Confidence = 0.7
	return p, true
}

// mapCompanyFunding converts one collected company record into a canonical
// Company, attaching a SignalFunding from the nested last_funding_round object
// when its announcement date is within the window.
func mapCompanyFunding(rec map[string]any, windowDays int) (provider.Company, bool) {
	c := provider.Company{
		Name:         firstStr(rec, "company_name", "name"),
		Website:      str(rec["website"]),
		LinkedInURL:  firstStr(rec, "canonical_linkedin_url", "linkedin_url"),
		Industry:     str(rec["industry"]),
		EmployeeSize: firstStr(rec, "size_range"),
		Headquarters: firstStr(rec, "hq_location", "hq_country"),
	}
	if c.Name == "" && c.LinkedInURL == "" && c.Website == "" {
		return provider.Company{}, false
	}

	if lfr, ok := rec["last_funding_round"].(map[string]any); ok && lfr != nil {
		when := firstStr(lfr, "announced_date")
		roundType := firstStr(lfr, "type")
		amount := amountStr(lfr["amount_raised"], firstStr(lfr, "amount_raised_currency"))
		if isRecentDate(when, windowDays) {
			c.Signals = append(c.Signals, provider.Signal{
				Kind:       provider.SignalFunding,
				Text:       fundingText(roundType, amount, when),
				Source:     "coresignal",
				ObservedAt: time.Now(),
				Confidence: 0.85,
			})
		}
	}
	c.Confidence = 0.7
	return c, true
}

// amountStr renders a numeric funding amount with its currency, if present.
func amountStr(v any, currency string) string {
	if v == nil {
		return ""
	}
	var n string
	switch t := v.(type) {
	case float64:
		n = fmt.Sprintf("%.0f", t)
	case string:
		n = t
	default:
		n = fmt.Sprintf("%v", t)
	}
	if n == "" || n == "0" {
		return ""
	}
	if currency != "" {
		return currency + " " + n
	}
	return n
}

func jobChangeText(title, changedAt string) string {
	when := "recently"
	if t, ok := parseDate(changedAt); ok {
		weeks := int(time.Since(t).Hours() / 24 / 7)
		if weeks <= 0 {
			when = "this week"
		} else {
			when = fmt.Sprintf("~%dw ago", weeks)
		}
	}
	if strings.TrimSpace(title) != "" {
		return fmt.Sprintf("New in role: %s (%s)", title, when)
	}
	return fmt.Sprintf("Recently changed jobs (%s)", when)
}

func fundingText(roundType, amount, when string) string {
	parts := []string{"Recently funded"}
	if roundType != "" {
		parts = append(parts, roundType)
	}
	if amount != "" {
		parts = append(parts, amount)
	}
	label := strings.Join(parts, " ")
	if when != "" {
		label += " (" + when + ")"
	}
	return label
}

// isRecentDate reports whether an ISO/date string is within windowDays of now.
func isRecentDate(s string, windowDays int) bool {
	if strings.TrimSpace(s) == "" {
		return false
	}
	t, ok := parseDate(s)
	if !ok {
		return false
	}
	return time.Since(t) <= time.Duration(windowDays)*24*time.Hour
}

// parseDate parses the date formats Coresignal returns (ISO date, RFC3339).
func parseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	for _, layout := range []string{"2006-01-02", time.RFC3339, "2006-01-02T15:04:05", "2006/01/02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// linkedinShorthand extracts the shorthand (the /in/<slug>) from a LinkedIn URL,
// falling back to the trimmed input when it isn't a URL.
func linkedinShorthand(u string) string {
	u = strings.TrimSpace(u)
	if i := strings.Index(u, "/in/"); i >= 0 {
		rest := strings.Trim(u[i+4:], "/")
		if j := strings.IndexAny(rest, "/?"); j >= 0 {
			rest = rest[:j]
		}
		return rest
	}
	return u
}

// ── tiny typed accessors over map[string]any ─────────────────────────────────

func str(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func firstStr(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s := str(m[k]); s != "" {
			return s
		}
	}
	return ""
}

func trimAll(in []string) []string {
	out := make([]string, 0, len(in))
	for _, s := range in {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}
