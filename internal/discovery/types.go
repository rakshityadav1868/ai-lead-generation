package discovery

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type Result struct {
	Graph   *graph.KnowledgeGraph
	Metrics *PipelineMetrics
	Plan    *types.PlannerStrategy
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
