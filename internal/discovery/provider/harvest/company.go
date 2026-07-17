package harvest

import (
	"context"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// backfillCompanies scrapes each unique company LinkedIn URL found on the people
// set and returns canonical Company records carrying website / industry /
// description - the firmographics profile-search omits. It also stamps
// CompanyDomain onto every person in place so people and companies later merge on
// a real registrable domain. Best-effort: any failure returns nil and leaves the
// people untouched, so we always still surface the people themselves.
func (p *Provider) backfillCompanies(ctx context.Context, people []provider.Person) []provider.Company {
	if !p.enrichCompanies || p.companyActor == "" {
		return nil
	}

	// Unique, order-stable company LinkedIn URLs (capped so one run can't blow the budget).
	seen := make(map[string]struct{})
	var urls []string
	for _, pr := range people {
		u := strings.TrimSpace(pr.CompanyLinkedIn)
		if u == "" {
			continue
		}
		key := normLinkedIn(u)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		urls = append(urls, u)
		if len(urls) >= maxCompanyEnrich {
			break
		}
	}
	if len(urls) == 0 {
		return nil
	}

	items, err := p.runActor(ctx, p.companyActor, map[string]any{"companies": urls})
	if err != nil {
		return nil // best-effort - people still surface without firmographics
	}

	// Index scraped details by normalized company LinkedIn URL.
	byURL := make(map[string]provider.Company, len(items))
	for _, it := range items {
		c, key, ok := mapCompany(it)
		if ok {
			byURL[key] = c
		}
	}
	if len(byURL) == 0 {
		return nil
	}

	// Stamp CompanyDomain onto each person from its company's scraped website.
	for i := range people {
		if people[i].CompanyDomain != "" {
			continue
		}
		if c, ok := byURL[normLinkedIn(people[i].CompanyLinkedIn)]; ok && c.Domain != "" {
			people[i].CompanyDomain = c.Domain
		}
	}

	out := make([]provider.Company, 0, len(byURL))
	for _, c := range byURL {
		out = append(out, c)
	}
	return out
}

// mapCompany converts one company-detail actor row into a canonical Company,
// returning the normalized company LinkedIn URL used as the merge/join key.
func mapCompany(raw map[string]any) (provider.Company, string, bool) {
	li := str(raw["linkedinUrl"])
	if li == "" {
		// The actor echoes the input URL back under originalQuery.search.
		if oq, ok := raw["originalQuery"].(map[string]any); ok {
			li = str(oq["search"])
		}
	}
	if li == "" {
		return provider.Company{}, "", false
	}
	website := str(raw["website"])
	c := provider.Company{
		Name:         str(raw["name"]),
		LinkedInURL:  li,
		Website:      website,
		Domain:       provider.NormalizeDomain(website),
		Description:  str(raw["description"]),
		Industry:     firstIndustry(raw["industries"]),
		EmployeeSize: employeeRange(raw),
		Headquarters: headquarters(raw["locations"]),
		Confidence:   0.6,
	}
	c.Location = c.Headquarters
	return c, normLinkedIn(li), true
}

// normLinkedIn canonicalizes a LinkedIn URL for equality: scheme/www/trailing-slash stripped, lowercased.
func normLinkedIn(u string) string {
	u = strings.ToLower(strings.TrimSpace(u))
	u = strings.TrimPrefix(u, "https://")
	u = strings.TrimPrefix(u, "http://")
	u = strings.TrimPrefix(u, "www.")
	return strings.TrimRight(u, "/")
}

// firstIndustry pulls the primary industry name from the industries array.
func firstIndustry(v any) string {
	arr, ok := v.([]any)
	if !ok || len(arr) == 0 {
		return ""
	}
	if m, ok := arr[0].(map[string]any); ok {
		return firstNonEmpty(str(m["name"]), str(m["title"]))
	}
	return ""
}

// employeeRange formats the company size ("1001-5000", "50+", or a bare count).
func employeeRange(raw map[string]any) string {
	if r, ok := raw["employeeCountRange"].(map[string]any); ok {
		s, e := intField(r["start"]), intField(r["end"])
		switch {
		case s > 0 && e > 0:
			return fmt.Sprintf("%d-%d", s, e)
		case s > 0:
			return fmt.Sprintf("%d+", s)
		}
	}
	if n := intField(raw["employeeCount"]); n > 0 {
		return fmt.Sprintf("%d", n)
	}
	return ""
}

// headquarters returns a human-readable HQ location, preferring the flagged HQ entry.
func headquarters(v any) string {
	arr, ok := v.([]any)
	if !ok {
		return ""
	}
	pick := func(m map[string]any) string {
		if pr, ok := m["parsed"].(map[string]any); ok {
			if t := str(pr["text"]); t != "" {
				return t
			}
		}
		return strings.Trim(strings.TrimSpace(str(m["city"])+", "+str(m["country"])), ", ")
	}
	for _, e := range arr {
		if m, ok := e.(map[string]any); ok {
			if hq, _ := m["headquarter"].(bool); hq {
				if s := pick(m); s != "" {
					return s
				}
			}
		}
	}
	if len(arr) > 0 {
		if m, ok := arr[0].(map[string]any); ok {
			return pick(m)
		}
	}
	return ""
}

func intField(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	}
	return 0
}

// costCompanies estimates the company-scrape spend (≈ $2 per 1k companies).
func costCompanies(n int) float64 { return float64(n) * 2.0 / 1000.0 }
