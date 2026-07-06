// Package qualify implements the post-research Qualification Engine (PRD
// Volume 3, "Qualification"). It ranks companies that survived the Research
// Engine and assigns each a priority, a next action, reasoning, and a
// confidence — all computed deterministically in Go from the research
// artifacts. The engine makes zero LLM calls: every input it needs (ICP match,
// evidence tiers, cited buying signals, coverage, verdict confidence) was
// already produced and citation-verified upstream.
package qualify

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// PriorityTier buckets opportunities for the pipeline view.
type PriorityTier string

const (
	TierP1 PriorityTier = "P1" // engage now
	TierP2 PriorityTier = "P2" // engage this cycle
	TierP3 PriorityTier = "P3" // keep warm / human review
)

// NextAction is the deterministic recommendation attached to every outcome.
type NextAction string

const (
	ActionContactDiscovery NextAction = "contact_discovery"
	ActionHumanReview      NextAction = "human_review"
	ActionReResearch       NextAction = "re_research"
)

// Breakdown holds the sub-scores (each 0..1) behind a priority score, so the
// ranking is fully explainable and reproducible.
type Breakdown struct {
	ICPFit            float64 `json:"icp_fit"`
	EvidenceQuality   float64 `json:"evidence_quality"`
	BuyingIntent      float64 `json:"buying_intent"`
	Coverage          float64 `json:"coverage"`
	VerdictConfidence float64 `json:"verdict_confidence"`
}

// Opportunity is one ranked, research-approved company.
type Opportunity struct {
	CompanyID   string `json:"company_id"`
	CompanyName string `json:"company_name"`

	Priority   int          `json:"priority"` // 0..100, deterministic
	Tier       PriorityTier `json:"tier"`
	NextAction NextAction   `json:"next_action"`
	Confidence int          `json:"confidence"` // verdict confidence, carried through
	Reasoning  []string     `json:"reasoning"`  // deterministic, numbers included

	Breakdown Breakdown `json:"breakdown"`

	EvidenceCount   int       `json:"evidence_count"`
	BuyingSignals   int       `json:"buying_signals"`
	NegativeSignals int       `json:"negative_signals"`
	ICPHash         string    `json:"icp_hash"`
	ResearchedAt    time.Time `json:"researched_at"`
}

// ReResearchItem is a company whose research ended INSUFFICIENT_EVIDENCE; it
// enters the re-research queue with its coverage gaps instead of being ranked.
type ReResearchItem struct {
	CompanyID   string               `json:"company_id"`
	CompanyName string               `json:"company_name"`
	NextAction  NextAction           `json:"next_action"` // always re_research
	Gaps        []research.Dimension `json:"gaps"`        // dimensions with weak coverage
	Reasoning   []string             `json:"reasoning"`
	ICPHash     string               `json:"icp_hash"`
}

// Metrics summarizes one qualification run.
type Metrics struct {
	ReportsLoaded int           `json:"reports_loaded"`
	Approved      int           `json:"approved"`
	Insufficient  int           `json:"insufficient"`
	Rejected      int           `json:"rejected"`
	Errored       int           `json:"errored"`
	Opportunities int           `json:"opportunities"`
	P1            int           `json:"p1"`
	P2            int           `json:"p2"`
	P3            int           `json:"p3"`
	ReResearch    int           `json:"re_research"`
	Duration      time.Duration `json:"duration"`
}

// Result is the engine output: the ranked opportunity list, the re-research
// queue, and run metrics.
type Result struct {
	Opportunities []Opportunity    `json:"opportunities"`
	ReResearch    []ReResearchItem `json:"re_research"`
	Metrics       *Metrics         `json:"metrics"`
	GeneratedAt   time.Time        `json:"generated_at"`
}

// Weights control the blend of sub-scores. They must sum to 1.0.
type Weights struct {
	ICPFit            float64
	EvidenceQuality   float64
	BuyingIntent      float64
	Coverage          float64
	VerdictConfidence float64
}

// DefaultWeights mirror the PRD signal list: ICP fit and buying intent lead,
// evidence quality and verdict confidence support, coverage tie-breaks.
func DefaultWeights() Weights {
	return Weights{
		ICPFit:            0.30,
		EvidenceQuality:   0.20,
		BuyingIntent:      0.25,
		Coverage:          0.10,
		VerdictConfidence: 0.15,
	}
}

// Config configures the Qualification Engine.
type Config struct {
	ReportsDir string  // directory of persisted research reports
	Weights    Weights // scoring blend
	MinScore   int     // opportunities below this score are dropped (0 keeps all)

	// Tier thresholds (score >= P1Threshold → P1, >= P2Threshold → P2, else P3).
	P1Threshold int
	P2Threshold int

	// CoverageGapThreshold marks a dimension as a gap for the re-research
	// queue when its coverage falls below this value.
	CoverageGapThreshold float64
}

// DefaultConfig returns production defaults.
func DefaultConfig() Config {
	return Config{
		ReportsDir:           ".research/reports",
		Weights:              DefaultWeights(),
		MinScore:             0,
		P1Threshold:          75,
		P2Threshold:          55,
		CoverageGapThreshold: 0.5,
	}
}
