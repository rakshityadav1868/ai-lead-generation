// Package people implements the People Discovery + People Enrichment stage
// (pipeline Phases 3 & 4). For every qualified company it discovers the
// decision makers from multiple sources - LinkedIn, the company Team/About
// pages, and the company website - deduplicates them, and enriches each person
// with publicly scraped detail.
//
// This stage is STRICTLY DETERMINISTIC: it makes ZERO LLM calls. Every field is
// scraped or parsed from a fetched page. The "AI Summary", people-fit scoring,
// best-contact selection and outreach context are produced later, in the AI
// Qualification stage (internal/discovery/qualification), never here.
//
// The non-LinkedIn sources are HTTP-only (they reuse internal/research/gather's
// Fetcher), so a LinkedIn browser cooldown in the Discovery producer can never
// block people enrichment - honouring the pipeline rule that the cooldown must
// never stall downstream stages.
package people

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/search"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

// ParserVersion identifies the deterministic name/title/contact parser. It is
// stamped onto every PersonEvidence so a person's provenance records exactly
// which extraction logic produced it. Bump it whenever the parser changes.
const ParserVersion = "people-parser-v1"

// Person is one discovered decision maker (Phase 3 output). Identity fields are
// filled at discovery time; Enrichment is attached in Phase 4.
//
// Invariant: a Person is never emitted without at least one Evidence entry - its
// confidence is always explainable back to a source/URL/matched-text. The
// aggregator enforces this in finalize().
type Person struct {
	ID        string `json:"id"`
	CompanyID string `json:"company_id"`

	Name             string `json:"name"`
	Title            string `json:"title"`
	LinkedIn         string `json:"linkedin,omitempty"`
	Website          string `json:"website,omitempty"`
	ReasonDiscovered string `json:"reason_discovered,omitempty"`

	// Sources lists every source that independently surfaced this person
	// (deduplicated + merged). More agreeing sources ⇒ higher Confidence.
	Sources    []string `json:"sources"`
	Confidence int      `json:"confidence"` // Go-computed, source/agreement-derived

	// ConfidenceBreakdown explains the Confidence deterministically: the same
	// person + roles always yields the same reasons. Never nil on a finalized
	// person.
	ConfidenceBreakdown *ConfidenceBreakdown `json:"confidence_breakdown,omitempty"`

	// Evidence records, for every source that surfaced this person, the exact
	// URL + matched text + extraction confidence + parser version. Guaranteed
	// non-empty on a finalized person ("never create a person without evidence").
	Evidence []PersonEvidence `json:"evidence"`

	// Contacts are the normalized, deduplicated contact methods discovered for
	// this person (LinkedIn, email, GitHub, Twitter/X, personal site, company
	// profile). Each carries a verified/inferred/unavailable status.
	Contacts []ContactMethod `json:"contacts,omitempty"`

	// Signals are the buying/pain/expansion/technology/hiring signals attributed
	// to this person, surfaced as first-class graph nodes (HAS_SIGNAL).
	Signals []Signal `json:"signals,omitempty"`

	// CreatedAt is when this person was first discovered; UpdatedAt is the last
	// time an incremental pass refreshed them. Stable across incremental updates
	// so the cache can distinguish confirmed people from newly-inserted deltas.
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`

	Enrichment *PersonEnrichment `json:"enrichment,omitempty"`
}

// PersonEvidence ties one claim about a person back to the exact page and text
// that supports it (spec §2). Every person carries at least one.
type PersonEvidence struct {
	Source        string    `json:"source"`         // team_page | website | linkedin | github | ...
	Type          string    `json:"type"`           // human label: "Team Page", "Website", ...
	URL           string    `json:"url"`            // page the match came from
	MatchedText   string    `json:"matched_text"`   // raw line/snippet that matched
	Confidence    int       `json:"confidence"`     // extraction confidence (0-100)
	ParserVersion string    `json:"parser_version"` // which parser produced it
	ExtractedAt   time.Time `json:"extracted_at"`   // extraction timestamp
}

// EvidenceTypeLabels maps a source name to the human-facing evidence type used
// in PersonEvidence.Type and in the graph.
var EvidenceTypeLabels = map[string]string{
	SourceTeamPage:          "Team Page",
	SourceLeadershipPage:    "Leadership Page",
	SourceAboutPage:         "About Page",
	SourceWebsite:           "Website",
	SourceLinkedInEmployees: "LinkedIn Employees",
	SourceLinkedInSearch:    "LinkedIn Search",
	SourceLinkedInBrowser:   "LinkedIn Browser",
	SourceGitHub:            "GitHub",
	SourceBlog:              "Blog",
	SourcePressReleases:     "Press Releases",
	SourceConference:        "Conference",
}

// evidenceTypeLabel returns the human label for a source, defaulting to the
// source name when unknown.
func evidenceTypeLabel(source string) string {
	if l, ok := EvidenceTypeLabels[source]; ok {
		return l
	}
	return source
}

// ContactStatus classifies how a contact method was obtained.
type ContactStatus string

const (
	// ContactVerified was directly discovered in a source (published on a page).
	ContactVerified ContactStatus = "verified"
	// ContactInferred was pattern-derived (e.g. an email guessed from the name +
	// company domain), not directly observed. It scores lower.
	ContactInferred ContactStatus = "inferred"
	// ContactUnavailable is a channel we looked for but could not find or infer.
	ContactUnavailable ContactStatus = "unavailable"
)

// ContactType enumerates the supported contact channels.
type ContactType string

const (
	ContactLinkedIn        ContactType = "linkedin"
	ContactEmail           ContactType = "email"
	ContactGitHub          ContactType = "github"
	ContactTwitter         ContactType = "twitter"
	ContactPersonalWebsite ContactType = "personal_website"
	ContactCompanyProfile  ContactType = "company_profile"
)

// ContactMethod is one normalized, deduplicated way to reach a person.
type ContactMethod struct {
	Type       ContactType   `json:"type"`
	Value      string        `json:"value"`  // canonical, normalized form
	Status     ContactStatus `json:"status"` // verified | inferred | unavailable
	Confidence int           `json:"confidence"`
	Sources    []string      `json:"sources"` // which discovery sources produced it
}

// SignalKind buckets a person/company signal.
type SignalKind string

const (
	SignalBuying     SignalKind = "buying"
	SignalPain       SignalKind = "pain"
	SignalExpansion  SignalKind = "expansion"
	SignalTechnology SignalKind = "technology"
	SignalHiring     SignalKind = "hiring"
	SignalJobChange  SignalKind = "job_change"
	SignalFunding    SignalKind = "funding"
	SignalPost       SignalKind = "post"
	SignalNews       SignalKind = "news"
)

// Signal is one deterministic signal attributed to a person (surfaced as a
// HAS_SIGNAL graph node).
type Signal struct {
	Kind   SignalKind `json:"kind"`
	Label  string     `json:"label"`
	Source string     `json:"source,omitempty"`
}

// ConfidenceBreakdown is the deterministic explanation of a PersonConfidence
// (spec §4): the numeric score plus the ordered reasons that produced it.
type ConfidenceBreakdown struct {
	Score   int      `json:"score"`
	Reasons []string `json:"reasons"`
}

// PersonEnrichment is the deterministic, scraped detail collected in Phase 4.
// It deliberately contains NO AI-generated field - AISummary lives in the AI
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
	Name             string `json:"name"`
	Title            string `json:"title"`
	LinkedIn         string `json:"linkedin,omitempty"`
	Location         string `json:"location,omitempty"`
	Headline         string `json:"headline,omitempty"`
	Role             string `json:"role,omitempty"`
	CurrentCompany   string `json:"current_company,omitempty"`
	Confidence       int    `json:"confidence"`
	ReasonDiscovered string `json:"reason_discovered,omitempty"`

	// ConfidenceReasons is the deterministic explanation of Confidence, exposed so
	// AI Qualification can surface WHY a contact was selected.
	ConfidenceReasons []string `json:"confidence_reasons,omitempty"`

	// Contacts is the compact "type:status" view of the person's contact methods
	// (e.g. "linkedin:verified", "email:inferred") so qualification can weigh
	// contact completeness without importing the full struct.
	Contacts []string `json:"contacts,omitempty"`

	PreviousCompanies  []string `json:"previous_companies,omitempty"`
	TechnologyMentions []string `json:"technology_mentions,omitempty"`
	PaymentMentions    []string `json:"payment_mentions,omitempty"`
	ExpansionMentions  []string `json:"expansion_mentions,omitempty"`
	HiringSignals      []string `json:"hiring_signals,omitempty"`
}

// View projects a Person (plus its enrichment, if present) into a PersonView.
func (p Person) View() PersonView {
	v := PersonView{
		Name:             p.Name,
		Title:            p.Title,
		LinkedIn:         p.LinkedIn,
		Confidence:       p.Confidence,
		ReasonDiscovered: p.ReasonDiscovered,
	}
	if p.ConfidenceBreakdown != nil {
		v.ConfidenceReasons = p.ConfidenceBreakdown.Reasons
	}
	for _, c := range p.Contacts {
		v.Contacts = append(v.Contacts, string(c.Type)+":"+string(c.Status))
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

// CacheVersion is the schema version of the .people cache. LoadMemory discards
// any store written under a different version (cache invalidation on upgrade),
// so a parser/schema change never serves stale-shaped artifacts. Bump it
// whenever the on-disk CompanyPeople / memoryEntry shape changes.
const CacheVersion = "2"

// Config configures the People engine.
type Config struct {
	StateDir           string        // memory + per-company artifacts (default .people)
	Workers            int           // concurrent company workers
	MaxPagesPerCompany int           // fetched website pages per company
	FetchTimeout       time.Duration // per-page HTTP timeout
	MemoryTTL          time.Duration // company freshness window
	PersonTTL          time.Duration // per-person freshness window (incremental refresh)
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

	// Searcher is the search client used by search-based discovery sources.
	// When nil a default searcher is created.
	Searcher *search.Searcher
}

// DefaultConfig returns production defaults mirroring the other engines.
func DefaultConfig() Config {
	return Config{
		StateDir:           ".people",
		Workers:            3,
		MaxPagesPerCompany: 6,
		FetchTimeout:       20 * time.Second,
		MemoryTTL:          30 * 24 * time.Hour,
		PersonTTL:          14 * 24 * time.Hour,
	}
}
