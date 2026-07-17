package people

import (
	"context"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// Enrich fills a Person's deterministic enrichment (Phase 4). It fetches the
// page the person was found on (plus, when available, their public profile
// link) and derives fields by parsing/keyword-extraction only. It makes NO LLM
// calls - the AI Summary and fit scoring are the AI Qualification stage's job.
//
// enrichCtx carries the pages already fetched for the company so we don't re-GET
// them per person.
func Enrich(ctx context.Context, fetcher gather.Fetcher, p *Person, companyName string, pages []*gather.FetchedPage) {
	if p == nil {
		return
	}
	e := &PersonEnrichment{
		Role:           p.Title,
		Headline:       p.Title,
		CurrentCompany: companyName,
		LinkedInURL:    p.LinkedIn,
	}

	// Gather the text we can attribute to this person: the page they were found
	// on, matched by URL among the company pages.
	var text strings.Builder
	for _, page := range pages {
		if page == nil {
			continue
		}
		if p.Website != "" && normURL(page.URL) != normURL(p.Website) {
			continue
		}
		text.WriteString(page.Markdown)
		text.WriteString("\n")
	}
	// If we couldn't match a specific page, fall back to all company pages so
	// mention buckets still get signal (company-level, not person-level).
	corpus := text.String()
	if strings.TrimSpace(corpus) == "" {
		for _, page := range pages {
			if page != nil {
				corpus += page.Markdown + "\n"
			}
		}
	}

	// Location: naive "City, Region/Country" capture near the person's name.
	e.Location = extractLocation(corpus, p.Name)

	// Deterministic keyword buckets.
	e.PaymentMentions = extractMentions(corpus, paymentTerms)
	e.TechnologyMentions = extractMentions(corpus, technologyTerms)
	e.ExpansionMentions = extractMentions(corpus, expansionTerms)
	e.HiringSignals = extractMentions(corpus, hiringTerms)

	e.Confidence = enrichmentConfidence(e)
	p.Enrichment = e

	// Derive first-class signals from the deterministic mention buckets so they
	// can be overlaid as HAS_SIGNAL graph nodes (§1) and consumed by AI
	// Qualification. Merged (not replaced) so signals discovered at source time
	// survive.
	p.Signals = mergeSignals(p.Signals, buildSignals(e))
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now().UTC()
	}
}

// buildSignals projects the enrichment mention buckets into typed Signals.
func buildSignals(e *PersonEnrichment) []Signal {
	if e == nil {
		return nil
	}
	var sigs []Signal
	appendBucket := func(kind SignalKind, terms []string) {
		for _, t := range terms {
			sigs = append(sigs, Signal{Kind: kind, Label: t})
		}
	}
	appendBucket(SignalBuying, e.PaymentMentions)
	appendBucket(SignalTechnology, e.TechnologyMentions)
	appendBucket(SignalExpansion, e.ExpansionMentions)
	appendBucket(SignalHiring, e.HiringSignals)
	return sigs
}

// extractLocation looks for a "City, ST" / "City, Country" pattern on a line
// mentioning the person, else returns "".
func extractLocation(corpus, name string) string {
	if strings.TrimSpace(corpus) == "" || strings.TrimSpace(name) == "" {
		return ""
	}
	first := strings.ToLower(strings.Fields(name)[0])
	for _, line := range splitCleanLines(corpus) {
		ll := strings.ToLower(line)
		if !strings.Contains(ll, first) {
			continue
		}
		if loc := locationPattern.FindString(line); loc != "" {
			return strings.TrimSpace(loc)
		}
	}
	return ""
}

// enrichmentConfidence scores how much detail was recovered (0-100), so callers
// can weight sparse enrichments.
func enrichmentConfidence(e *PersonEnrichment) int {
	score := 20
	bump := func(present bool, n int) {
		if present {
			score += n
		}
	}
	bump(e.Role != "", 10)
	bump(e.Location != "", 10)
	bump(len(e.PaymentMentions) > 0, 20)
	bump(len(e.TechnologyMentions) > 0, 15)
	bump(len(e.ExpansionMentions) > 0, 15)
	bump(len(e.HiringSignals) > 0, 10)
	if score > 100 {
		score = 100
	}
	return score
}
