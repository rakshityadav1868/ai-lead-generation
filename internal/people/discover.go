package people

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// DefaultSources builds the source set in priority order.
func DefaultSources(fetcher gather.Fetcher, searcher *search.Searcher, maxPages int) []Source {
	return []Source{
		newTeamPageSource(fetcher, maxPages),
		newLeadershipPageSource(fetcher, maxPages),
		newAboutPageSource(fetcher, maxPages),
		newWebsiteSource(fetcher, maxPages),
		newLinkedInEmployeesSource(searcher),
		newLinkedInSearchSource(searcher),
		newGitHubSource(searcher, fetcher),
		newBlogAuthorSource(searcher, fetcher),
		newPressReleasesSource(searcher, fetcher),
		newConferenceSource(searcher, fetcher),
	}
}

// Discoverer runs the configured sources for one company, deduplicates the
// people they return, merges provenance, and computes each person's confidence
// deterministically. It performs NO LLM calls.
type Discoverer struct {
	sources []Source
	roles   []string
}

// NewDiscoverer builds a Discoverer over an explicit source list.
func NewDiscoverer(sources []Source, roles []string) *Discoverer {
	if len(roles) == 0 {
		roles = DefaultRoles
	}
	return &Discoverer{sources: sources, roles: roles}
}

// Discover runs every source in priority order and returns the deduplicated,
// confidence-scored people plus the names of the sources that were tried.
func (d *Discoverer) Discover(ctx context.Context, c CompanyInput) ([]Person, []string) {
	agg := newPersonAggregator(c.CompanyID)
	var tried []string
	for _, src := range d.sources {
		if ctx.Err() != nil {
			break
		}
		tried = append(tried, src.Name())
		found, err := src.Find(ctx, c, d.roles)
		if err != nil {
			continue
		}
		for _, p := range found {
			agg.add(p)
		}
	}
	return agg.finalize(d.roles), tried
}

// personAggregator collapses the same person seen across multiple sources into
// one Person, merging their Sources.
type personAggregator struct {
	companyID string
	byKey     map[string]*Person
	order     []string // stable output order = first-seen order
}

func newPersonAggregator(companyID string) *personAggregator {
	return &personAggregator{companyID: companyID, byKey: make(map[string]*Person)}
}

// personKey identifies a person for dedup: normalized LinkedIn URL when present
// (most reliable), else normalized name scoped to the company.
func personKey(p Person, companyID string) string {
	if li := normURL(p.LinkedIn); li != "" {
		return "li:" + li
	}
	name := normalizeRole(p.Name) // reuse the lowercase/punctuation stripper
	return "nm:" + companyID + ":" + name
}

func (a *personAggregator) add(p Person) {
	if strings.TrimSpace(p.Name) == "" {
		return
	}
	p.CompanyID = a.companyID
	key := personKey(p, a.companyID)
	existing, ok := a.byKey[key]
	if !ok {
		cp := p
		a.byKey[key] = &cp
		a.order = append(a.order, key)
		return
	}
	// Merge: keep the richer fields, union the sources, accumulate evidence +
	// contacts + signals across every source that surfaced this person.
	existing.Sources = unionStrings(existing.Sources, p.Sources)
	if existing.Title == "" {
		existing.Title = p.Title
	}
	if existing.LinkedIn == "" {
		existing.LinkedIn = p.LinkedIn
	}
	if existing.Website == "" {
		existing.Website = p.Website
	}
	existing.Evidence = mergeEvidence(existing.Evidence, p.Evidence)
	existing.Contacts = mergeContacts(existing.Contacts, p.Contacts)
	existing.Signals = mergeSignals(existing.Signals, p.Signals)
}

// mergeEvidence unions two evidence lists, deduplicating on (source|url).
func mergeEvidence(a, b []PersonEvidence) []PersonEvidence {
	seen := make(map[string]bool, len(a)+len(b))
	var out []PersonEvidence
	for _, e := range append(append([]PersonEvidence{}, a...), b...) {
		key := e.Source + "|" + normURL(e.URL)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, e)
	}
	return out
}

// mergeSignals unions two signal lists, deduplicating on (kind|label).
func mergeSignals(a, b []Signal) []Signal {
	seen := make(map[string]bool, len(a)+len(b))
	var out []Signal
	for _, s := range append(append([]Signal{}, a...), b...) {
		key := string(s.Kind) + "|" + strings.ToLower(s.Label)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, s)
	}
	return out
}

// finalize assigns IDs, guarantees every person has evidence, computes the
// deterministic confidence + explanation, and returns people ordered by
// confidence (desc) then name.
func (a *personAggregator) finalize(roles []string) []Person {
	out := make([]Person, 0, len(a.order))
	for _, key := range a.order {
		p := a.byKey[key]
		p.ID = personID(a.companyID, p.Name, p.LinkedIn)

		// §2 invariant: never emit a person without evidence. Sources always
		// attach evidence; this synthesizes a minimal entry if a programmatic
		// source didn't, so the invariant always holds.
		if len(p.Evidence) == 0 {
			p.Evidence = synthesizeEvidence(*p)
		}
		if p.CreatedAt.IsZero() {
			p.CreatedAt = evidenceTime(p.Evidence)
		}
		if p.UpdatedAt.IsZero() {
			p.UpdatedAt = p.CreatedAt
		}

		// Synthesize a descriptive ReasonDiscovered.
		var srcLabels []string
		for _, s := range p.Sources {
			srcLabels = append(srcLabels, evidenceTypeLabel(s))
		}
		roleText := p.Title
		if roleText == "" {
			roleText = "Contact"
		}
		p.ReasonDiscovered = fmt.Sprintf("Discovered as %s via %s", roleText, strings.Join(srcLabels, " & "))

		// Ensure all 6 contact types exist with appropriate status (Phase 5).
		p.Contacts = EnsureAllContactTypes(p.Contacts, p.Name, p.Website, p.LinkedIn)

		breakdown := scoreConfidence(*p, roles)
		p.Confidence = breakdown.Score
		p.ConfidenceBreakdown = &breakdown
		out = append(out, *p)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Confidence != out[j].Confidence {
			return out[i].Confidence > out[j].Confidence
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// synthesizeEvidence builds a minimal evidence record from a person's sources so
// the "every person has evidence" invariant always holds even when a source
// omitted explicit evidence.
func synthesizeEvidence(p Person) []PersonEvidence {
	now := time.Now().UTC()
	var out []PersonEvidence
	for _, s := range p.Sources {
		out = append(out, PersonEvidence{
			Source:        s,
			Type:          evidenceTypeLabel(s),
			URL:           p.Website,
			MatchedText:   strings.TrimSpace(p.Name + " - " + p.Title),
			Confidence:    baseConfidence(s),
			ParserVersion: ParserVersion,
			ExtractedAt:   now,
		})
	}
	if len(out) == 0 {
		out = append(out, PersonEvidence{
			Source:        "unknown",
			Type:          "Unknown",
			MatchedText:   strings.TrimSpace(p.Name + " - " + p.Title),
			Confidence:    baseConfidence(""),
			ParserVersion: ParserVersion,
			ExtractedAt:   now,
		})
	}
	return out
}

// evidenceTime returns the earliest evidence extraction time (person creation),
// or now when none is set.
func evidenceTime(ev []PersonEvidence) time.Time {
	earliest := time.Time{}
	for _, e := range ev {
		if e.ExtractedAt.IsZero() {
			continue
		}
		if earliest.IsZero() || e.ExtractedAt.Before(earliest) {
			earliest = e.ExtractedAt
		}
	}
	if earliest.IsZero() {
		return time.Now().UTC()
	}
	return earliest
}

func personID(companyID, name, linkedin string) string {
	seed := companyID + "|" + strings.ToLower(strings.TrimSpace(name)) + "|" + normURL(linkedin)
	h := sha1.Sum([]byte(seed))
	return "person_" + hex.EncodeToString(h[:8])
}

func unionStrings(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	var out []string
	for _, s := range append(append([]string{}, a...), b...) {
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}
