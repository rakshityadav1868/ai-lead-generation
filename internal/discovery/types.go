package discovery

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/planner"
)

type Result struct {
	Graph   *graph.KnowledgeGraph
	Metrics *PipelineMetrics
	Plan    *planner.LeadSearchPlan
}

// DiscoveryCandidate is one discovered company together with the provenance that
// produced it. Keeping provenance per-company (rather than per-batch) means a
// single batch can safely mix companies originating from different planner
// queries without losing the query/signals/evidence attribution for any of them.
type DiscoveryCandidate struct {
	Company       merge.CandidateCompany   // the discovered + merged company
	PlannerQuery  string                   // the planner query that surfaced this company
	BuyingSignals []planner.WeightedSignal // buying signals the plan associated with it
	Evidence      []types.PostEvidence     // discovery evidence (e.g. resolved post evidence)
}

// DiscoveryBatch is the unit the streaming Discovery producer emits downstream.
// It is intentionally minimal: Discovery only produces companies + provenance;
// enrichment, qualification, contact discovery and persistence all happen in the
// downstream consumer, never here.
type DiscoveryBatch struct {
	BatchID    string
	Candidates []DiscoveryCandidate
}

// PipelineConfig carries the shared streaming configuration. It lives in the
// discovery package (a leaf that internal/pipeline imports) so the streaming
// Stream API can consume it without creating an import cycle with the
// orchestrator. The batch size is configuration, never a hardcoded constant.
type PipelineConfig struct {
	// DiscoveryBatchSize is how many companies accumulate before a batch is
	// emitted. Values <= 0 fall back to DefaultDiscoveryBatchSize.
	DiscoveryBatchSize int
}

// DefaultDiscoveryBatchSize is the batch size used when PipelineConfig leaves it
// unset.
const DefaultDiscoveryBatchSize = 10

// batchSize returns the effective batch size, applying the default.
func (c PipelineConfig) batchSize() int {
	if c.DiscoveryBatchSize <= 0 {
		return DefaultDiscoveryBatchSize
	}
	return c.DiscoveryBatchSize
}

type PipelineMetrics struct {
	TotalDuration                  time.Duration
	PlannerQueries                 int
	ExpandedQueries                int
	RemovedDuplicates              int
	ExpansionRatio                 float64
	UniqueDiscoveryCategories      int
	CoverageDiversityScore         float64
	AverageConfidence              float64
	LinkedInCompanyQueries         int
	LinkedInPostQueries            int
	CompaniesFound                 int
	PostsFound                     int
	DuplicateURLsRemoved           int
	PostsCollected                 int
	CompaniesCollected             int
	MergedCompanies                int
	DuplicateCompanies             int
	EvidenceAdded                  int
	AverageEvidencePerCompany      float64
	SearchQueriesExecuted          int
	PagesSkipped                   int
	PagesSaved                     int
	SearchBudgetUsed               int
	SearchBudgetRemaining          int
	AverageCompaniesPerPage        float64
	CoverageEfficiency             float64
	DuplicateRate                  float64
	DanglingRelationshipsRepaired  int
	DuplicateRelationshipsRepaired int
	GraphViolations                int
	InvalidCompanies               int
	NewCompanies                   int
	UpdatedCompanies               int
	UnchangedCompanies             int
	StaleCompanies                 int
	CompaniesSkipped               int
	IncrementalSavings             float64
	DiscoveryStateSize             int
	GraphUpdates                   int

	// Compatibility fields
	PagesCrawled             int
	AverageSearchTime        time.Duration
	DiscoveryIterations      int
	NewCompaniesPerIteration []int
	AdaptiveQueriesGenerated int
	AdaptiveCompaniesFound   int
	AdaptivePostsFound       int
	PlannerEfficiency        float64
}

// DiscoveryState represents the explicit operational status of the discovery engine.
type DiscoveryState string

const (
	StateRunning         DiscoveryState = "Running"
	StatePaused          DiscoveryState = "Paused"
	StateWaitingForLogin DiscoveryState = "WaitingForLogin"
	StateRateLimited     DiscoveryState = "RateLimited"
	StateRecovering      DiscoveryState = "Recovering"
	StateCompleted       DiscoveryState = "Completed"
	StateFailed          DiscoveryState = "Failed"
)

// CompanyLifecycle represents the granular processing stage of an individual company URL.
type CompanyLifecycle string

const (
	CompanyDiscovered   CompanyLifecycle = "Discovered"
	CompanyCollecting   CompanyLifecycle = "Collecting"
	CompanyCollected    CompanyLifecycle = "Collected"
	CompanyRetryPending CompanyLifecycle = "RetryPending"
	CompanyRetrying     CompanyLifecycle = "Retrying"
	CompanyFailed       CompanyLifecycle = "Failed"
	CompanyCompleted    CompanyLifecycle = "Completed"
)

// RetryItem tracks retry metadata and exponential backoff timing for a single URL.
type RetryItem struct {
	URL       string    `json:"url"`
	Query     string    `json:"query"`
	Attempts  int       `json:"attempts"`
	NextRetry time.Time `json:"next_retry"`
	LastErr   string    `json:"last_err"`
}

