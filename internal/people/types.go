// Package people implements the People Discovery + People Enrichment stage
// (pipeline Phases 3 & 4). For every qualified company it discovers the
// decision makers from multiple sources — LinkedIn, the company Team/About
// pages, and the company website — deduplicates them, and enriches each person
// with publicly scraped detail.
//
// This stage is STRICTLY DETERMINISTIC: it makes ZERO LLM calls. Every field is
// scraped or parsed from a fetched page. The "AI Summary", people-fit scoring,
// best-contact selection and outreach context are produced later, in the AI
// Qualification stage (internal/discovery/qualification), never here.
//
// The non-LinkedIn sources are HTTP-only (they reuse internal/research/gather's
// Fetcher), so a LinkedIn browser cooldown in the Discovery producer can never
// block people enrichment — honouring the pipeline rule that the cooldown must
// never stall downstream stages.
package people

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// Person is one discovered decision maker (Phase 3 output). Identity fields are
// filled at discovery time; Enrichment is attached in Phase 4.
type Person struct {
	ID        string `json:"id"`
	CompanyID string `json:"company_id"`

	Name     string `json:"name"`
	Title    string `json:"title"`
	LinkedIn string `json:"linkedin,omitempty"`
	Website  string `json:"website,omitempty"`

	// Sources lists every source that independently surfaced this person
	// (deduplicated + merged). More agreeing sources ⇒ higher Confidence.
	Sources    []string `json:"sources"`
	Confidence int      `json:"confidence"` // Go-computed, source/agreement-derived

	Enrichment *PersonEnrichment `json:"enrichment,omitempty"`
}

// PersonEnrichment is the deterministic, scraped detail collected in Phase 4.
// It deliberately contains NO AI-generated field — AISummary lives in the AI
// Qualification stage.
type PersonEnrichment struct {
	Headline       string `json:"headline,omitempty"`
	Role           string `json:"role,omitempty"`
	CurrentCompany string `json:"current_company,omitempty"`
	LinkedInURL    string `json:"linkedin_url,omitempty"`
	Location       string `json:"location,omitempty"`
	About          string `json:"about,omitempty"`

	Experience        []string `json:"experience,omitempty"`
	PreviousCompanies []string `json:"previous_companies,omitempty"`
	Education         []string `json:"education,omitempty"`

	RecentActivity []string `json:"recent_activity,omitempty"`
	RecentPosts    []string `json:"recent_posts,omitempty"`
	RecentNews     []string `json:"recent_news,omitempty"`

	HiringSignals      []string `json:"hiring_signals,omitempty"`
	TechnologyMentions []string `json:"technology_mentions,omitempty"`
	PaymentMentions    []string `json:"payment_mentions,omitempty"`
	ExpansionMentions  []string `json:"expansion_mentions,omitempty"`

	Confidence int `json:"confidence"` // Go-computed from how much was recovered
}

// CompanyPeople is the per-company output artifact.
type CompanyPeople struct {
	CompanyID   string `json:"company_id"`
	CompanyName string `json:"company_name"`
	Website     string `json:"website"`

	Status string   `json:"status"` // ok | no_website | no_people | error
	People []Person `json:"people"`

	SourcesTried []string  `json:"sources_tried"`
	DiscoveredAt time.Time `json:"discovered_at"`
	FromMemory   bool      `json:"from_memory,omitempty"`
}

// Metrics summarizes one people-enrichment run.
type Metrics struct {
	CompaniesIn       int           `json:"companies_in"`
	MemoryHits        int           `json:"memory_hits"`
	Processed         int           `json:"processed"`
	PeopleFound       int           `json:"people_found"`
	PeopleEnriched    int           `json:"people_enriched"`
	CompaniesNoResult int           `json:"companies_no_result"`
	Errored           int           `json:"errored"`
	Duration          time.Duration `json:"duration"`
}

// PeopleResult is the engine output, serialized to people-results.json.
type PeopleResult struct {
	Companies   []CompanyPeople `json:"companies"`
	Metrics     *Metrics        `json:"metrics"`
	GeneratedAt time.Time       `json:"generated_at"`
}

// CompanyInput is what the engine needs to know about one target company. It
// mirrors contacts.CompanyInput so the two stages share a resolver shape.
type CompanyInput struct {
	CompanyID   string `json:"company_id"`
	CompanyName string `json:"company_name"`
	Website     string `json:"website"`
	LinkedInURL string `json:"linkedin_url,omitempty"`
}

// PersonView is a compact, AI-Qualification-facing projection of a Person. The
// qualification stage imports this instead of the whole Person so it never
// depends on people internals.
type PersonView struct {
	Name           string `json:"name"`
	Title          string `json:"title"`
	LinkedIn       string `json:"linkedin,omitempty"`
	Location       string `json:"location,omitempty"`
	Headline       string `json:"headline,omitempty"`
	Role           string `json:"role,omitempty"`
	CurrentCompany string `json:"current_company,omitempty"`
	Confidence     int    `json:"confidence"`

	PreviousCompanies  []string `json:"previous_companies,omitempty"`
	TechnologyMentions []string `json:"technology_mentions,omitempty"`
	PaymentMentions    []string `json:"payment_mentions,omitempty"`
	ExpansionMentions  []string `json:"expansion_mentions,omitempty"`
	HiringSignals      []string `json:"hiring_signals,omitempty"`
}

// View projects a Person (plus its enrichment, if present) into a PersonView.
func (p Person) View() PersonView {
	v := PersonView{
		Name:       p.Name,
		Title:      p.Title,
		LinkedIn:   p.LinkedIn,
		Confidence: p.Confidence,
	}
	if e := p.Enrichment; e != nil {
		v.Location = e.Location
		v.Headline = e.Headline
		v.Role = e.Role
		v.CurrentCompany = e.CurrentCompany
		v.PreviousCompanies = e.PreviousCompanies
		v.TechnologyMentions = e.TechnologyMentions
		v.PaymentMentions = e.PaymentMentions
		v.ExpansionMentions = e.ExpansionMentions
		v.HiringSignals = e.HiringSignals
		if v.LinkedIn == "" {
			v.LinkedIn = e.LinkedInURL
		}
	}
	return v
}

// Config configures the People engine.
type Config struct {
	StateDir           string        // memory + per-company artifacts (default .people)
	Workers            int           // concurrent company workers
	MaxPagesPerCompany int           // fetched website pages per company
	FetchTimeout       time.Duration // per-page HTTP timeout
	MemoryTTL          time.Duration // people freshness window
	Force              bool          // ignore memory freshness

	// Roles are the target decision-maker roles from the onboarding ICP. When
	// empty, DefaultRoles is used.
	Roles []string

	// Sources overrides the discovery sources (priority order). When nil the
	// engine builds the default set from the fetcher (LinkedIn stub + team page
	// + website + stubbed GitHub/Crunchbase/blog/conference).
	Sources []Source

	// Fetcher is the HTTP page fetcher used by the website/team-page sources and
	// by enrichment. When nil a gather.HTTPFetcher is created.
	Fetcher gather.Fetcher
}

// DefaultConfig returns production defaults mirroring the other engines.
func DefaultConfig() Config {
	return Config{
		StateDir:           ".people",
		Workers:            3,
		MaxPagesPerCompany: 6,
		FetchTimeout:       20 * time.Second,
		MemoryTTL:          30 * 24 * time.Hour,
	}
}
