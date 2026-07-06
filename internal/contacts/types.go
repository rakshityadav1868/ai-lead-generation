// Package contacts implements the Contact Discovery Engine (PRD Volume 3,
// "Contact Discovery"). For every research-approved opportunity it identifies
// the people most likely to participate in the buying decision, using the
// company's own website as Tier-1 evidence. Extraction uses one budget-capped
// LLM call per company; every extracted contact must survive deterministic
// excerpt verification against the fetched pages — a contact without
// verifiable evidence is rejected, never kept (rejection philosophy).
package contacts

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// BuyingInfluence classifies a contact's likely role in the buying decision.
type BuyingInfluence string

const (
	InfluenceDecisionMaker BuyingInfluence = "decision_maker"
	InfluenceChampion      BuyingInfluence = "champion"
	InfluenceEndUser       BuyingInfluence = "end_user"
	InfluenceInfluencer    BuyingInfluence = "influencer"
)

// ContactEvidence ties a contact claim to the exact page and excerpt that
// supports it.
type ContactEvidence struct {
	URL         string    `json:"url"`
	Excerpt     string    `json:"excerpt"`
	RetrievedAt time.Time `json:"retrieved_at"`
}

// Contact is one verified person on the buying committee.
type Contact struct {
	ID        string `json:"id"`
	CompanyID string `json:"company_id"`

	Name      string          `json:"name"`
	Role      string          `json:"role"`
	Influence BuyingInfluence `json:"influence"`

	ProfileURL string `json:"profile_url,omitempty"` // public profile, only when cited
	Email      string `json:"email,omitempty"`       // only when publicly published

	Confidence int               `json:"confidence"` // Go-computed, evidence-derived
	Reasons    []string          `json:"reasons"`    // why this influence / confidence
	Evidence   []ContactEvidence `json:"evidence"`
}

// RejectedContact preserves provenance for extraction candidates that failed
// deterministic verification.
type RejectedContact struct {
	Name   string `json:"name"`
	Role   string `json:"role,omitempty"`
	Reason string `json:"reason"`
}

// CompanyContacts is the per-company output artifact.
type CompanyContacts struct {
	CompanyID   string `json:"company_id"`
	CompanyName string `json:"company_name"`
	Website     string `json:"website"`

	Status       string            `json:"status"` // ok | no_website | no_pages | no_contacts | llm_budget_exhausted | error
	Contacts     []Contact         `json:"contacts"`
	Rejected     []RejectedContact `json:"rejected,omitempty"`
	PagesFetched []string          `json:"pages_fetched"`

	DiscoveredAt time.Time `json:"discovered_at"`
	FromMemory   bool      `json:"from_memory,omitempty"`
}

// Metrics summarizes one contact discovery run.
type Metrics struct {
	CompaniesIn       int           `json:"companies_in"`
	MemoryHits        int           `json:"memory_hits"`
	Processed         int           `json:"processed"`
	PagesFetched      int           `json:"pages_fetched"`
	LLMCalls          int           `json:"llm_calls"`
	ContactsFound     int           `json:"contacts_found"`
	ContactsRejected  int           `json:"contacts_rejected"`
	CompaniesNoResult int           `json:"companies_no_result"`
	Errored           int           `json:"errored"`
	Duration          time.Duration `json:"duration"`
}

// Result is the engine output.
type Result struct {
	Companies   []CompanyContacts `json:"companies"`
	Metrics     *Metrics          `json:"metrics"`
	GeneratedAt time.Time         `json:"generated_at"`
}

// CompanyInput is what the engine needs to know about one target company —
// resolved from the qualification output and the research graph.
type CompanyInput struct {
	CompanyID   string `json:"company_id"`
	CompanyName string `json:"company_name"`
	Website     string `json:"website"`
	LinkedInURL string `json:"linkedin_url,omitempty"`
}

// Config configures the Contact Discovery Engine.
type Config struct {
	LLMProvider llm.Provider
	ModelName   string

	StateDir           string        // memory + per-company artifacts
	Workers            int           // concurrent company workers
	MaxPagesPerCompany int           // fetched website pages per company
	MaxLLMCalls        int           // hard per-run LLM ceiling
	FetchTimeout       time.Duration // per-page HTTP timeout
	MemoryTTL          time.Duration // contact freshness window
	Force              bool          // ignore memory freshness

	// Plan supplies the buying-committee targeting from the Discovery Planner
	// ICP (read-only, per PRD: the Planner is the only ICP source).
	Plan *ltypes.PlannerStrategy
}

// DefaultConfig returns production defaults mirroring the other engines.
func DefaultConfig(provider llm.Provider) Config {
	return Config{
		LLMProvider:        provider,
		StateDir:           ".contacts",
		Workers:            3,
		MaxPagesPerCompany: 5,
		MaxLLMCalls:        60,
		FetchTimeout:       20 * time.Second,
		MemoryTTL:          30 * 24 * time.Hour,
	}
}
