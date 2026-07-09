package people

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"sort"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// DefaultSources builds the source set in PRD priority order:
// LinkedIn → Team page → Website → GitHub → Blog → Conference → Crunchbase.
// LinkedIn and the GitHub/blog/conference/crunchbase sources are stubs today;
// the team-page and website sources are fully functional and HTTP-only.
func DefaultSources(fetcher gather.Fetcher, maxPages int) []Source {
	return []Source{
		newLinkedInSource(),
		newTeamPageSource(fetcher, maxPages),
		newWebsiteSource(fetcher, maxPages),
		newGitHubSource(),
		newBlogAuthorSource(),
		newConferenceSource(),
		newCrunchbaseSource(),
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
	// Merge: keep the richer fields, union the sources.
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
}

// finalize assigns IDs + deterministic confidence and returns people ordered by
// confidence (desc) then name.
func (a *personAggregator) finalize(roles []string) []Person {
	out := make([]Person, 0, len(a.order))
	for _, key := range a.order {
		p := a.byKey[key]
		p.ID = personID(a.companyID, p.Name, p.LinkedIn)
		p.Confidence = computeConfidence(*p, roles)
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

// computeConfidence derives a 0-100 confidence from source authority, cross-
// source agreement, and target-role match. Fully deterministic.
func computeConfidence(p Person, roles []string) int {
	if len(p.Sources) == 0 {
		return 0
	}
	// Start from the most authoritative source that found this person.
	best := 0
	for _, s := range p.Sources {
		if b := baseConfidence(s); b > best {
			best = b
		}
	}
	score := best
	// +10 per additional agreeing source, capped at +20.
	if extra := len(p.Sources) - 1; extra > 0 {
		bonus := extra * 10
		if bonus > 20 {
			bonus = 20
		}
		score += bonus
	}
	// +15 when the title matches a target decision-maker role.
	if roleMatch(p.Title, roles) {
		score += 15
	}
	if score > 100 {
		score = 100
	}
	if score < 0 {
		score = 0
	}
	return score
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
