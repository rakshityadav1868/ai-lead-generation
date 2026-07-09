package people

import (
	"context"
	"strings"

	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// Source discovers decision makers for one company from a single origin
// (LinkedIn, the company team page, the website, GitHub, ...). Implementations
// return the raw people they find; the Discoverer deduplicates and scores.
type Source interface {
	// Name identifies the source (used in Person.Sources and confidence scoring).
	Name() string
	// Find returns the people this source can surface for the company, filtered
	// toward the given target roles. It must be side-effect free w.r.t. shared
	// state so sources can run per-company independently.
	Find(ctx context.Context, c CompanyInput, roles []string) ([]Person, error)
}

// Source names. Ordering below (in DefaultSources) encodes the Phase 1 priority.
const (
	SourceTeamPage          = "team_page"
	SourceLeadershipPage    = "leadership_page"
	SourceAboutPage         = "about_page"
	SourceWebsite           = "website"
	SourceLinkedInEmployees = "linkedin_employees"
	SourceLinkedInSearch    = "linkedin_search"
	SourceLinkedInBrowser   = "linkedin_browser"
	SourceGitHub            = "github"
	SourceBlog              = "blog"
	SourcePressReleases     = "press_releases"
	SourceConference        = "conference"
)

// sourceBaseConfidence is the starting confidence a person gets from being found
// by a given source alone, before agreement/role bonuses. More authoritative
// sources start higher.
var sourceBaseConfidence = map[string]int{
	SourceLinkedInBrowser:   85,
	SourceLinkedInEmployees: 75,
	SourceLinkedInSearch:    70,
	SourceTeamPage:          65,
	SourceLeadershipPage:    65,
	SourceAboutPage:         60,
	SourceGitHub:            55,
	SourcePressReleases:     50,
	SourceWebsite:           50,
	SourceBlog:              45,
	SourceConference:        45,
}

func baseConfidence(source string) int {
	if c, ok := sourceBaseConfidence[source]; ok {
		return c
	}
	return 40
}

// DefaultRoles is the fallback target-role list when the ICP supplies none.
var DefaultRoles = []string{
	"Founder",
	"Co-Founder",
	"CEO",
	"CTO",
	"COO",
	"CPO",
	"VP Engineering",
	"VP Product",
	"VP Technology",
	"Head of Engineering",
	"Head of Platform",
	"Head of Payments",
	"Engineering Manager",
	"Founding Engineer",
	"Principal Engineer",
	"Staff Engineer",
	"Payments Lead",
	"Infrastructure Lead",
	"Platform Lead",
	"Developer Relations",
	"Solutions Engineer",
	"Sales Engineer",
	"Product Manager",
	"Engineering Director",
	"Technical Lead",
	"Chief Executive Officer",
	"Chief Technology Officer",
	"Chief Operating Officer",
	"Chief Product Officer",
	"Vice President of Engineering",
	"VP of Engineering",
	"VP of Product",
	"VP of Technology",
	"Director of Engineering",
	"Tech Lead",
}

// CompileRoles resolves the target decision-maker roles from the onboarding ICP
// (the PlannerStrategy is the only ICP source, read-only). It degrades to
// DefaultRoles when the strategy is nil or names no roles.
func CompileRoles(strategy *ltypes.PlannerStrategy) []string {
	if strategy == nil {
		return DefaultRoles
	}
	var roles []string
	seen := make(map[string]bool)
	add := func(r string) {
		r = strings.TrimSpace(r)
		key := strings.ToLower(r)
		if len(r) < 2 || seen[key] {
			return
		}
		seen[key] = true
		roles = append(roles, r)
	}
	cu := strategy.CustomerUnderstanding
	for _, field := range []string{cu.DecisionMakers, cu.BuyingCommittee, cu.Champions} {
		for _, r := range splitRoles(field) {
			add(r)
		}
	}
	if len(roles) == 0 {
		return DefaultRoles
	}
	return roles
}

// splitRoles breaks a free-text role field ("Founder, CTO and VP Engineering")
// into individual role strings.
func splitRoles(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '/' || r == '|'
	})
	var out []string
	for _, f := range fields {
		// split a trailing " and " conjunction into its own role
		for _, part := range strings.Split(f, " and ") {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
	}
	return out
}

// roleMatch reports whether a person's title matches any target role. Matching
// is substring, case-insensitive, on normalized role tokens so "VP, Engineering"
// matches "VP Engineering".
func roleMatch(title string, roles []string) bool {
	t := normalizeRole(title)
	if t == "" {
		return false
	}
	for _, r := range roles {
		nr := normalizeRole(r)
		if nr == "" {
			continue
		}
		if strings.Contains(t, nr) || strings.Contains(nr, t) {
			return true
		}
	}
	return false
}

// normalizeRole lowercases and strips punctuation so titles compare loosely.
func normalizeRole(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	prevSpace := false
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			prevSpace = false
		default:
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
		}
	}
	return strings.TrimSpace(b.String())
}
