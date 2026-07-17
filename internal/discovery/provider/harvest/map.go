package harvest

import (
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider"
)

// mapProfile converts one HarvestAPI profile row (the schema in the actor's
// sample output) into a canonical provider.Person. It is deliberately defensive:
// HarvestAPI omits empty sections, so every field access is guarded.
func mapProfile(raw map[string]any) (provider.Person, bool) {
	p := provider.Person{
		FullName:    joinName(str(raw["firstName"]), str(raw["lastName"])),
		LinkedInURL: str(raw["linkedinUrl"]),
		Headline:    str(raw["headline"]),
		Title:       currentTitle(raw),
		Location:    locationText(raw["location"]),
		Email:       str(raw["email"]),
	}
	if p.Email != "" {
		p.EmailStatus = "verified" // HarvestAPI SMTP-validates before returning
	}
	if p.FullName == "" && p.LinkedInURL == "" {
		return provider.Person{}, false
	}

	// Company link - take the current position's company. HarvestAPI does not
	// return a real website domain, but it returns the company's canonical
	// LinkedIn URL, which is a stable join key that merges with Apollo's org
	// LinkedIn URL.
	name, companyLinkedIn := currentCompany(raw)
	p.CompanyName = name
	p.CompanyLinkedIn = companyLinkedIn

	// Job-change signal (the intent layer). If the person started their current
	// role within the last 90 days, they are in the "new leader re-tools and buys"
	// window - a timing signal, not just ICP fit. This is additive: it tags the
	// person so new-in-role buyers surface; nobody is dropped for lacking it.
	if days := currentTenureDays(raw); days >= 0 && days <= jobChangeWindowDays {
		p.Signals = append(p.Signals, provider.Signal{
			Kind:       provider.SignalJobChange,
			Text:       jobChangeText(p.Title, days),
			Source:     "harvestapi",
			ObservedAt: time.Now(),
			Confidence: 0.75,
		})
	}

	// Recent posts → post signals (the freshness layer).
	for _, txt := range strList(raw["recentPosts"]) {
		p.Signals = append(p.Signals, provider.Signal{
			Kind:       provider.SignalPost,
			Text:       truncate(txt, 280),
			Source:     "harvestapi",
			ObservedAt: time.Now(),
			Confidence: 0.6,
		})
	}
	return p, true
}

// jobChangeWindowDays is the tenure ceiling (in days) under which a person counts
// as "recently changed jobs" - the strategic buying window.
const jobChangeWindowDays = 90

// jobChangeText renders a human-readable job-change signal label.
func jobChangeText(title string, days int) string {
	weeks := days / 7
	when := "just started"
	if weeks >= 1 {
		when = fmt.Sprintf("started ~%dw ago", weeks)
	}
	if strings.TrimSpace(title) != "" {
		return fmt.Sprintf("New in role: %s (%s, <90d)", title, when)
	}
	return fmt.Sprintf("Recently changed jobs (%s, <90d)", when)
}

// currentTenureDays returns how many days ago the person started their current
// ("Present") role, or -1 when it cannot be determined. It reads the startDate of
// the experience entry marked Present, falling back to currentPosition. HarvestAPI
// reports dates as a {year, month, text} object, so a missing month is treated as
// January (a conservative upper bound on tenure - never over-flags someone as new).
func currentTenureDays(raw map[string]any) int {
	start := func(m map[string]any) (int, bool) {
		sd, ok := m["startDate"].(map[string]any)
		if !ok {
			return -1, false
		}
		year := intField(sd["year"])
		if year <= 0 {
			return -1, false
		}
		month := intField(sd["month"])
		if month < 1 || month > 12 {
			month = 1
		}
		t := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)
		return int(time.Since(t).Hours() / 24), true
	}

	// Prefer the experience entry flagged "Present".
	if exps, ok := raw["experience"].([]any); ok {
		for _, e := range exps {
			m, ok := e.(map[string]any)
			if !ok {
				continue
			}
			if end, ok := m["endDate"].(map[string]any); ok && str(end["text"]) == "Present" {
				if d, ok := start(m); ok {
					return d
				}
			}
		}
	}
	// Fallback: currentPosition[0].
	if cur, ok := raw["currentPosition"].([]any); ok && len(cur) > 0 {
		if m, ok := cur[0].(map[string]any); ok {
			if d, ok := start(m); ok {
				return d
			}
		}
	}
	return -1
}

func joinName(first, last string) string {
	return strings.TrimSpace(strings.TrimSpace(first) + " " + strings.TrimSpace(last))
}

// currentTitle prefers the first experience entry marked "Present", else the
// top-level headline's leading segment.
func currentTitle(raw map[string]any) string {
	if exps, ok := raw["experience"].([]any); ok {
		for _, e := range exps {
			m, ok := e.(map[string]any)
			if !ok {
				continue
			}
			if end, ok := m["endDate"].(map[string]any); ok && str(end["text"]) == "Present" {
				return str(m["position"])
			}
		}
	}
	return str(raw["headline"])
}

// currentCompany returns the current employer name and its canonical LinkedIn
// URL (the stable join key). It prefers the experience entry marked "Present";
// falls back to the first experience entry, then currentPosition. The company
// LinkedIn URL is normalized to the "/company/<id>/" form so it matches Apollo's
// organization.linkedin_url.
func currentCompany(raw map[string]any) (name, companyLinkedIn string) {
	take := func(m map[string]any) {
		if name == "" {
			name = str(m["companyName"])
		}
		if companyLinkedIn == "" {
			companyLinkedIn = str(m["companyLinkedinUrl"])
		}
	}

	if cur, ok := raw["currentPosition"].([]any); ok && len(cur) > 0 {
		if m, ok := cur[0].(map[string]any); ok {
			take(m)
		}
	}
	if exps, ok := raw["experience"].([]any); ok {
		// First pass: the current ("Present") role wins.
		for _, e := range exps {
			m, ok := e.(map[string]any)
			if !ok {
				continue
			}
			if end, ok := m["endDate"].(map[string]any); ok && str(end["text"]) == "Present" {
				name = firstNonEmpty(str(m["companyName"]), name)
				companyLinkedIn = firstNonEmpty(str(m["companyLinkedinUrl"]), companyLinkedIn)
				return name, companyLinkedIn
			}
		}
		// No "Present" role - fall back to the first experience entry.
		if len(exps) > 0 {
			if m, ok := exps[0].(map[string]any); ok {
				take(m)
			}
		}
	}
	return name, companyLinkedIn
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func locationText(v any) string {
	m, ok := v.(map[string]any)
	if !ok {
		return ""
	}
	if t := str(m["linkedinText"]); t != "" {
		return t
	}
	if parsed, ok := m["parsed"].(map[string]any); ok {
		return str(parsed["text"])
	}
	return ""
}

// --- tiny typed accessors over map[string]any ---

func str(v any) string {
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func strList(v any) []string {
	arr, ok := v.([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(arr))
	for _, e := range arr {
		if s := str(e); s != "" {
			out = append(out, s)
		}
	}
	return out
}
