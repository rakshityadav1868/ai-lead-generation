package provider

import "context"

// Capability is a discrete thing a provider can do. The planner and orchestrator
// route by capability — they ask "who can EnrichEmail?" rather than naming a
// vendor. Adding a new provider is therefore a matter of declaring which
// capabilities it serves; no caller changes.
type Capability string

// The vocabulary is deliberately about WHAT is needed, never WHO provides it.
// The planner emits an ICP; the orchestrator asks the registry which providers
// satisfy each capability. Adding Common Room / Clearbit / PDL / Crunchbase /
// BuiltWith later means declaring the capabilities they serve — the planner
// never learns their names.
const (
	// SearchCompanies finds companies matching the ICP (firmographic search).
	SearchCompanies Capability = "search_companies"
	// SearchPeople finds people matching the ICP directly. The product's primary
	// need (it surfaces people, not companies).
	SearchPeople Capability = "search_people"
	// FindDecisionMakers lists the decision-makers at a known/target company.
	FindDecisionMakers Capability = "find_decision_makers"
	// FindEmails resolves + verifies email addresses for known people.
	FindEmails Capability = "find_emails"
	// FindLinkedInSignals pulls live LinkedIn activity (posts, engagement) a
	// static database cannot provide — the freshness layer.
	FindLinkedInSignals Capability = "find_linkedin_signals"
	// FindFunding surfaces funding events (Crunchbase, news).
	FindFunding Capability = "find_funding"
	// FindHiringSignals surfaces hiring intent (job posts, GitHub activity).
	FindHiringSignals Capability = "find_hiring_signals"
	// EnrichCompany fills firmographic detail for a known company (website, tech).
	EnrichCompany Capability = "enrich_company"
	// EnrichPerson fills detail for a known person (URL/identifier → full profile).
	EnrichPerson Capability = "enrich_person"
)

// ICP is the normalized query the planner sends into the layer. It is a superset
// of every provider's filter vocabulary; each adapter maps the subset it
// supports and ignores the rest. One ICP fans out to many providers.
type ICP struct {
	// Firmographic targeting.
	Industries   []string
	Keywords     []string // free-text intent / pain-point phrases ("can't find leads")
	CompanySizes []string // ranges as strings ("1-10", "11-50", "51-200")
	Locations    []string // countries / regions / cities
	Technologies []string

	// Intent-signal seeds. CompetitorURLs are the competitor LinkedIn company
	// pages whose post engagers are high-intent leads; Keywords double as the
	// pain-point phrases whose public posters are high-intent leads. Both feed the
	// FindLinkedInSignals capability (the LinkedIn posts provider).
	CompetitorURLs []string

	// People targeting.
	Titles      []string // exact/である target titles ("VP Sales")
	Seniorities []string // "c_suite", "vp", "director", "manager"
	Roles       []string // human role labels from onboarding ("CEO", "CTO")

	// Known seeds for enrichment-style capabilities (URLs/identifiers/domains).
	PersonURLs     []string
	PersonHandles  []string
	CompanyDomains []string

	// Limits. MaxPeople is the hard ceiling the product wants surfaced; providers
	// must respect it so a free-tier budget is never blown in one call.
	MaxPeople    int
	MaxCompanies int
}

// FetchRequest is one capability invocation against one provider. The
// orchestrator constructs these from the ICP + the provider's declared
// capabilities.
type FetchRequest struct {
	Capability Capability
	ICP        ICP
}

// FetchResult is a provider's normalized response. A provider returns whatever
// slice its capability produces; the orchestrator merges across providers.
type FetchResult struct {
	Companies []Company
	People    []Person
	// Cost is the estimated spend this call incurred (USD), when the provider can
	// report it — used for budgeting and cheapest-first routing.
	Cost float64
}

// Provider is one data source. Every source — Coresignal, Apollo, HarvestAPI, the
// LinkedIn posts source, a website crawler — implements this identical interface.
type Provider interface {
	// Name is a stable identifier used in provenance (Company.Sources) and logs.
	Name() string
	// Capabilities lists what this provider can serve. The registry indexes by it.
	Capabilities() []Capability
	// Fetch runs one capability. It must be safe to call concurrently and must
	// honour ctx cancellation/timeout. Providers that cannot serve req.Capability
	// return ErrUnsupported.
	Fetch(ctx context.Context, req FetchRequest) (FetchResult, error)
}

// Has reports whether p declares capability c.
func Has(p Provider, c Capability) bool {
	for _, got := range p.Capabilities() {
		if got == c {
			return true
		}
	}
	return false
}
