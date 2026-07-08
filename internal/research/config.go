package research

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
)

// Strictness controls how absence of evidence is treated at the coverage gate.
type Strictness string

const (
	// StrictnessNormal parks uncovered companies as INSUFFICIENT_EVIDENCE.
	StrictnessNormal Strictness = "normal"
	// StrictnessHigh rejects companies with uncovered required dimensions outright.
	StrictnessHigh Strictness = "high"
)

// ApprovalContract is the deterministic bar a company must clear to be APPROVED.
// Any unmet clause blocks approval — there is no override path.
type ApprovalContract struct {
	// MinCitedEvidence is the minimum number of distinct, verified evidence
	// records cited across the committee's surviving claims.
	MinCitedEvidence int
	// MinIndependentSources is the minimum number of distinct domains among cited evidence.
	MinIndependentSources int
	// MinTier1Share is the minimum fraction of cited evidence that must be Tier 1.
	MinTier1Share float64
	// MinCoverage is the minimum fraction of required dimensions with evidence.
	MinCoverage float64
}

// Config configures the Research Engine.
type Config struct {
	LLMProvider llm.Provider
	ModelName   string
	RetryConfig llm.RetryConfig

	// Input / output paths (used by cmd; the engine itself receives parsed inputs).
	DiscoveryGraphPath string
	PlannerPath        string
	BusinessGraphPath  string
	MarketGraphPath    string
	OutputGraphPath    string
	StateDir           string // default ".research"

	// Admission.
	AdmitDecisions []string // discovery decisions admitted for research

	// Funnel behaviour.
	Strictness          Strictness
	MaxTasksPerCompany  int
	MaxPagesPerCompany  int
	MaxReflectionRounds int
	Contract            ApprovalContract

	// Concurrency & budgets.
	CompanyWorkers int
	LLMConcurrency int
	SearchMinDelay time.Duration
	SearchMaxDelay time.Duration
	FetchTimeout   time.Duration
	MaxRuntime     time.Duration
	MaxLLMCalls    int

	// Memory / incremental.
	MemoryEnabled       bool
	Force               bool // ignore memory freshness, re-research everything admitted
	EvidenceTTL         time.Duration
	RevisitRejected     time.Duration
	RevisitInsufficient time.Duration
	RevisitApproved     time.Duration
	PersistState        bool
}

// DefaultConfig returns production defaults mirroring the other engines.
func DefaultConfig(provider llm.Provider) Config {
	return Config{
		LLMProvider: provider,
		ModelName:   "gemini-2.5-flash",
		RetryConfig: llm.DefaultRetryConfig(),

		DiscoveryGraphPath: "discovery-graph.json",
		PlannerPath:        ".discovery/planner.json",
		OutputGraphPath:    "research-graph.json",
		StateDir:           ".research",

		AdmitDecisions: []string{"HOT_LEAD", "QUALIFIED", "LOW_PRIORITY"},

		Strictness:          StrictnessNormal,
		MaxTasksPerCompany:  8,
		MaxPagesPerCompany:  12,
		MaxReflectionRounds: 1,
		Contract: ApprovalContract{
			MinCitedEvidence:      5,
			MinIndependentSources: 3,
			MinTier1Share:         0.4,
			MinCoverage:           0.75,
		},

		CompanyWorkers: 5,
		LLMConcurrency: 3,
		SearchMinDelay: 1 * time.Second,
		SearchMaxDelay: 3 * time.Second,
		FetchTimeout:   20 * time.Second,
		MaxRuntime:     30 * time.Minute,
		MaxLLMCalls:    300,

		MemoryEnabled:       true,
		EvidenceTTL:         7 * 24 * time.Hour,
		RevisitRejected:     30 * 24 * time.Hour,
		RevisitInsufficient: 7 * 24 * time.Hour,
		RevisitApproved:     14 * 24 * time.Hour,
		PersistState:        true,
	}
}
