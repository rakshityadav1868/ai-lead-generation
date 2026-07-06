// Package outreach implements the Outreach Engine (PRD Volume 3, "Outreach
// Platform"). It drafts personalized outreach only for research-APPROVED
// companies, grounds every draft in cited research evidence (verified
// deterministically against the Research Report), and holds all drafts in
// pending_approval until a human approves them. The engine never sends
// anything — sending is an integration concern behind the human-approval
// boundary the PRD mandates.
package outreach

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
)

// Status is the human-approval state of a draft.
type Status string

const (
	StatusPendingApproval Status = "pending_approval"
	StatusApproved        Status = "approved"
	StatusRejected        Status = "rejected"
)

// ColdEmail is the primary outreach artifact.
type ColdEmail struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// EvidenceRef ties a draft back to the research evidence it uses.
type EvidenceRef struct {
	EvidenceID string `json:"evidence_id"`
	URL        string `json:"url"`
	Excerpt    string `json:"excerpt,omitempty"`
}

// Draft is one generated outreach package for a (company, contact) pair.
type Draft struct {
	ID          string `json:"id"`
	CompanyID   string `json:"company_id"`
	CompanyName string `json:"company_name"`
	ContactID   string `json:"contact_id"`
	ContactName string `json:"contact_name"`
	ContactRole string `json:"contact_role"`

	ColdEmail            ColdEmail `json:"cold_email"`
	LinkedInMessage      string    `json:"linkedin_message"`
	FollowUps            []string  `json:"follow_ups"`
	PersonalizationNotes []string  `json:"personalization_notes"`
	TalkingPoints        []string  `json:"talking_points"`

	// Evidence carries the verified citations grounding this draft. A draft
	// with no verified evidence is never stored.
	Evidence []EvidenceRef `json:"evidence"`

	Status      Status    `json:"status"`
	GeneratedAt time.Time `json:"generated_at"`
	Model       string    `json:"model"`

	// Approval audit trail (platform memory for outbound actions).
	ReviewedAt time.Time `json:"reviewed_at,omitempty"`
	ReviewNote string    `json:"review_note,omitempty"`
}

// Rejection preserves provenance for pairs that produced no usable draft.
type Rejection struct {
	CompanyID   string `json:"company_id"`
	ContactName string `json:"contact_name"`
	Reason      string `json:"reason"`
}

// Metrics summarizes one outreach generation run.
type Metrics struct {
	CompaniesIn     int           `json:"companies_in"`
	PairsPlanned    int           `json:"pairs_planned"`
	AlreadyDrafted  int           `json:"already_drafted"`
	LLMCalls        int           `json:"llm_calls"`
	DraftsGenerated int           `json:"drafts_generated"`
	DraftsRejected  int           `json:"drafts_rejected"`
	Errored         int           `json:"errored"`
	Duration        time.Duration `json:"duration"`
}

// Result is the engine output.
type Result struct {
	Drafts      []Draft     `json:"drafts"`
	Rejections  []Rejection `json:"rejections,omitempty"`
	Metrics     *Metrics    `json:"metrics"`
	GeneratedAt time.Time   `json:"generated_at"`
}

// Config configures the Outreach Engine.
type Config struct {
	LLMProvider llm.Provider
	ModelName   string

	StateDir           string // draft store + index
	Workers            int    // concurrent generation workers
	MaxLLMCalls        int    // hard per-run LLM ceiling
	ContactsPerCompany int    // top-N contacts drafted per company
	Force              bool   // regenerate even when a draft exists

	// VendorSummary describes the selling company (from the planner strategy,
	// read-only) so messages speak from the vendor's perspective.
	VendorSummary string
}

// DefaultConfig returns production defaults mirroring the other engines.
func DefaultConfig(provider llm.Provider) Config {
	return Config{
		LLMProvider:        provider,
		StateDir:           ".outreach",
		Workers:            3,
		MaxLLMCalls:        40,
		ContactsPerCompany: 3,
	}
}
