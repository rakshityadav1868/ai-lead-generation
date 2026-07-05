// Package research implements the Research Engine: a precision-first lead
// rejection engine. It consumes the Discovery Graph and the Planner-generated
// ICP (read-only), plans typed research tasks per company, gathers tiered
// evidence, and produces an Evidence Graph, a Research Report, and a verdict.
//
// Core reframe: evidence is the asset; the verdict is disposable and
// re-derivable from (evidence, ICP).
package research

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/market/evidence"
)

// Tier classifies evidence quality. Confidence derives from tier, not count.
type Tier int

const (
	// Tier1 is the candidate's own website (incl. docs/pricing/careers) and LinkedIn.
	Tier1 Tier = 1
	// Tier2 is GitHub, blogs, and press releases.
	Tier2 Tier = 2
	// Tier3 is investor DBs, news, Reddit, review sites, and everything else.
	Tier3 Tier = 3
)

// Weight returns the confidence weight of the tier (quality over quantity).
func (t Tier) Weight() float64 {
	switch t {
	case Tier1:
		return 1.0
	case Tier2:
		return 0.7
	default:
		return 0.4
	}
}

// Dimension is an ICP-validation axis a piece of evidence can speak to.
type Dimension string

const (
	DimIdentity      Dimension = "identity"
	DimScale         Dimension = "scale"
	DimGeography     Dimension = "geography"
	DimIndustry      Dimension = "industry"
	DimBusinessModel Dimension = "business_model"
	DimTechnology    Dimension = "technology"
	DimPain          Dimension = "pain"
	DimBuyingSignal  Dimension = "buying_signal"
)

// Polarity says whether a finding supports or refutes ICP alignment.
type Polarity string

const (
	PolaritySupports Polarity = "supports"
	PolarityRefutes  Polarity = "refutes"
	PolarityNeutral  Polarity = "neutral"
)

// VerdictType is the research outcome. REJECTED is the zero state: a company
// must survive every stage to change it.
type VerdictType string

const (
	VerdictRejected     VerdictType = "REJECTED"
	VerdictInsufficient VerdictType = "INSUFFICIENT_EVIDENCE"
	VerdictApproved     VerdictType = "APPROVED"
	// VerdictErrored marks companies whose research failed mid-flight; never approved.
	VerdictErrored VerdictType = "ERRORED"
)

// TaskType identifies a planned research action. The engine never searches
// outside a planned task.
type TaskType string

const (
	TaskProbeWebsite      TaskType = "probe_website"
	TaskFetchWebsitePages TaskType = "fetch_website_pages"
	TaskSearchPricing     TaskType = "search_pricing"
	TaskSearchHiring      TaskType = "search_hiring"
	TaskSearchFounder     TaskType = "search_founder"
	TaskSearchCustomers   TaskType = "search_customers"
	TaskSearchFunding     TaskType = "search_funding"
	TaskSearchTech        TaskType = "search_tech"
)

// ResearchTask is a single planned research action with an explicit objective.
type ResearchTask struct {
	ID         string      `json:"id"`
	Type       TaskType    `json:"type"`
	Objectives []Dimension `json:"objectives"`
	Query      string      `json:"query,omitempty"` // for search tasks
	URL        string      `json:"url,omitempty"`   // for fetch tasks
	Reason     string      `json:"reason"`          // why the planner emitted it
}

// CompanyDossier is the typed intake view of a discovered candidate company.
type CompanyDossier struct {
	ID              string `json:"id"` // merge.ResolveStableID — same identity space as Discovery
	CandidateNodeID string `json:"candidate_node_id"`

	Name          string   `json:"name"`
	Website       string   `json:"website"`
	WebsiteDomain string   `json:"website_domain"`
	LinkedInURL   string   `json:"linkedin_url"`
	About         string   `json:"about"`
	Description   string   `json:"description"`
	Industry      string   `json:"industry"`
	EmployeeCount string   `json:"employee_count"`
	Location      string   `json:"location"`
	Founded       string   `json:"founded"`
	CompanyType   string   `json:"company_type"`
	Specialities  []string `json:"specialities"`
	Signals       []string `json:"signals"`

	DiscoveryDecision    string `json:"discovery_decision"` // HOT_LEAD | QUALIFIED | ...
	DiscoveryConfidence  int    `json:"discovery_confidence"`
	DiscoveryFingerprint string `json:"discovery_fingerprint,omitempty"`

	// DiscoveryEvidence adapts LinkedIn posts/evidence already present in the
	// Discovery Graph — zero-cost Tier-1 evidence.
	DiscoveryEvidence []EvidenceRecord `json:"discovery_evidence,omitempty"`
}

// EvidenceRecord is a single gathered evidence item, aligned with
// market/evidence.Evidence and extended with tier + task provenance.
type EvidenceRecord struct {
	ID          string              `json:"id"`
	URL         string              `json:"url"`
	Domain      string              `json:"domain"`
	Title       string              `json:"title,omitempty"`
	Snippet     string              `json:"snippet,omitempty"`
	Markdown    string              `json:"markdown,omitempty"`
	SourceType  evidence.SourceType `json:"source_type"`
	Tier        Tier                `json:"tier"`
	TaskID      string              `json:"task_id,omitempty"`
	RetrievedAt time.Time           `json:"retrieved_at"`
	ContentHash string              `json:"content_hash"`
}

// Finding is a deterministic analyzer conclusion bound to evidence.
type Finding struct {
	ID          string    `json:"id"`
	Analyzer    string    `json:"analyzer"`
	Dimension   Dimension `json:"dimension"`
	Polarity    Polarity  `json:"polarity"`
	Statement   string    `json:"statement"`
	EvidenceIDs []string  `json:"evidence_ids"`
}

// Reason is a machine-readable explanation for a gate or verdict decision.
type Reason struct {
	Code        string   `json:"code"`
	Statement   string   `json:"statement"`
	ICPField    string   `json:"icp_field,omitempty"` // planner field the rule derives from
	EvidenceIDs []string `json:"evidence_ids,omitempty"`
}

// CitedStatement is a claim bound to the evidence that supports it.
type CitedStatement struct {
	Statement   string   `json:"statement"`
	EvidenceIDs []string `json:"evidence_ids"`
}

// DimensionAssessment is the per-dimension ICP-match evaluation.
type DimensionAssessment struct {
	Assessment  string   `json:"assessment"` // aligned | misaligned | unknown
	Claim       string   `json:"claim,omitempty"`
	EvidenceIDs []string `json:"evidence_ids,omitempty"`
}

// ResearchVerdict is the derived, disposable outcome for one company.
type ResearchVerdict struct {
	CompanyID    string               `json:"company_id"`
	Verdict      VerdictType          `json:"verdict"`
	DecidedBy    string               `json:"decided_by"` // stage/gate that decided
	Confidence   int                  `json:"confidence"` // Go-computed, tier-weighted
	Reasons      []Reason             `json:"reasons"`
	Dimensions   map[Dimension]string `json:"dimensions"` // aligned | misaligned | unknown
	ICPHash      string               `json:"icp_hash"`
	ResearchedAt time.Time            `json:"researched_at"`
}

// ResearchReport is the primary artifact of the engine. It powers the
// dashboard, outreach, and Ask-AI. The verdict is its last, disposable section.
type ResearchReport struct {
	CompanyID   string `json:"company_id"`
	CompanyName string `json:"company_name"`

	ExecutiveSummary string                            `json:"executive_summary"`
	ICPMatch         map[Dimension]DimensionAssessment `json:"icp_match"`
	Evidence         []EvidenceRecord                  `json:"evidence"`
	Findings         []Finding                         `json:"findings"`
	BuyingSignals    []CitedStatement                  `json:"buying_signals"`
	NegativeSignals  []CitedStatement                  `json:"negative_signals"`
	Risks            []string                          `json:"risks"`
	OpenQuestions    []string                          `json:"open_questions"`
	Coverage         map[Dimension]float64             `json:"coverage"`

	Verdict ResearchVerdict `json:"verdict"`
}
