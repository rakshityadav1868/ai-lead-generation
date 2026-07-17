// Package provider is the unified data-source abstraction that sits between the
// Lead Planner and the concrete data sources (Apollo, HarvestAPI/LinkedIn,
// company websites, news, GitHub, and any future crawler including the legacy
// browser engine).
//
// The planner sends ONE normalized query into the layer; the layer routes it to
// whichever providers can serve it, fans the request out, and normalizes every
// provider's response into the canonical model below. Downstream engines
// (People Enrichment, AI Qualification, Outreach) consume the canonical model
// and never learn where the data came from.
//
// This package is intentionally PURE: it imports nothing from the rest of the
// codebase (only the standard library). That keeps it a genuinely replaceable
// abstraction and makes it impossible to create an import cycle with the
// discovery/pipeline packages. The mapping from canonical model to the internal
// merge.CandidateCompany / people.Person types lives in the sibling
// `providerbridge` package, not here.
package provider

import "time"

// Company is the canonical, provider-neutral representation of one organization.
// Every provider maps its raw payload into this shape. Identity is resolved on
// Domain first (the most stable key), falling back to LinkedIn URL then name.
//
// The product surfaces PEOPLE, not companies - so a Company is primarily a join
// key that carries the decision-makers found for it. Companies are deduplicated
// by the orchestrator so the same org never appears twice.
type Company struct {
	// Identity (used for dedupe, in priority order).
	Domain      string // canonical registrable domain, lowercased, no scheme/www
	LinkedInURL string // canonical company LinkedIn URL
	Name        string

	// Firmographics (best-effort; any provider may leave these blank).
	Industry     string
	EmployeeSize string // free-form range as the source reports it ("11-50")
	Headquarters string
	Location     string
	Founded      string
	Description  string
	Website      string // full URL as reported (Domain is the normalized key)

	// People discovered at this company that match the ICP. This is the payload
	// the product actually cares about.
	People []Person

	// Signals attached to the company (funding, hiring, tech, news…).
	Signals []Signal

	// Provenance: every provider that independently surfaced this company, and
	// the confidence the merge assigned. More agreeing sources ⇒ higher score.
	Sources    []string
	Confidence float64 // 0..1, orchestrator-computed from source agreement
	FirstSeen  time.Time
}

// Person is the canonical representation of one decision-maker. It is the unit
// the product ultimately shows. Identity is resolved on LinkedInURL first, then
// Email, then (FullName + CompanyDomain).
type Person struct {
	// Identity (used for dedupe, in priority order).
	LinkedInURL string
	Email       string
	FullName    string

	// Attributes.
	Title          string
	Headline       string
	CompanyDomain  string // real registrable domain when known (Apollo)
	CompanyLinkedIn string // company LinkedIn URL when known (HarvestAPI) - a
	// second join key so a person from HarvestAPI (LinkedIn only) and one from
	// Apollo (domain only) still resolve to the same Company.
	CompanyName    string
	Location       string
	Seniority      string // "c_suite", "vp", "director"… as the source reports it
	EmailStatus    string // "verified" | "inferred" | "unavailable"
	Phone          string

	Signals []Signal

	// Provenance mirrors Company.
	Sources    []string
	Confidence float64 // 0..1
}

// SignalKind buckets a signal so downstream qualification can weight it.
type SignalKind string

const (
	SignalBuying     SignalKind = "buying"
	SignalHiring     SignalKind = "hiring"
	SignalFunding    SignalKind = "funding"
	SignalTechnology SignalKind = "technology"
	SignalNews       SignalKind = "news"
	SignalPost       SignalKind = "post" // LinkedIn post / social engagement
	SignalExpansion  SignalKind = "expansion"
	// SignalJobChange marks a person who recently started a new role - a timing
	// signal (new leaders re-tool and buy in their first quarter). This is intent,
	// not just ICP fit.
	SignalJobChange SignalKind = "job_change"
)

// Signal is one provider-neutral buying/intent signal attached to a Company or
// Person, always tied back to the source that produced it.
type Signal struct {
	Kind       SignalKind
	Text       string
	URL        string
	Source     string
	ObservedAt time.Time
	Confidence float64
}
