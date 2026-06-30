package context

import (
	"sync"
	"time"
)

type ProviderStats struct {
	Collected int `json:"collected"`
	Accepted  int `json:"accepted"`
	Rejected  int `json:"rejected"`
}

type PipelineMetrics struct {
	TotalDiscovered     int                      `json:"total_discovered"`
	AfterDeduplication  int                      `json:"after_deduplication"`
	AfterFilters        int                      `json:"after_filters"`
	Selected            int                      `json:"selected"`
	HighCount           int                      `json:"high_count"`
	MediumCount         int                      `json:"medium_count"`
	LowCount            int                      `json:"low_count"`
	RejectCount         int                      `json:"reject_count"`
	AvgOpportunityScore    float64                  `json:"avg_opportunity_score"`
	AvgConfidence          float64                  `json:"avg_confidence"`
	AvgMetadataScore       float64                  `json:"avg_metadata_score"`
	AvgAuthorityScore      float64                  `json:"avg_authority_score"`
	AvgConsistencyScore    float64                  `json:"avg_consistency_score"`
	AvgCoverageScore       float64                  `json:"avg_coverage_score"`
	TopIndustries          map[string]int           `json:"top_industries"`
	TopTriggers            map[string]int           `json:"top_triggers"`
	TopCapabilities        map[string]int           `json:"top_capabilities"`
	TopTechnologies        map[string]int           `json:"top_technologies"`
	TopCandidateTypes      map[string]int           `json:"top_candidate_types"`
	TopResearchDifficulties map[string]int          `json:"top_research_difficulties"`
	TopRejectionReasons    map[string]int           `json:"top_rejection_reasons"`
	PlannerDuration        time.Duration            `json:"planner_duration"`
	SearchDuration         time.Duration            `json:"search_duration"`
	DeduplicateDuration    time.Duration            `json:"deduplicate_duration"`
	FilterDuration         time.Duration            `json:"filter_duration"`
	ValidationDuration     time.Duration            `json:"validation_duration"`
	TotalDuration          time.Duration            `json:"total_duration"`
	ProviderStats          map[string]ProviderStats `json:"provider_stats"`
}

type DiscoveryContext struct {
	Metrics *PipelineMetrics
	mu      sync.Mutex
}

func NewDiscoveryContext() *DiscoveryContext {
	return &DiscoveryContext{
		Metrics: &PipelineMetrics{
			ProviderStats:           make(map[string]ProviderStats),
			TopIndustries:           make(map[string]int),
			TopTriggers:             make(map[string]int),
			TopCapabilities:         make(map[string]int),
			TopTechnologies:         make(map[string]int),
			TopCandidateTypes:       make(map[string]int),
			TopResearchDifficulties: make(map[string]int),
			TopRejectionReasons:     make(map[string]int),
		},
	}
}

func (dc *DiscoveryContext) TrackCollected(provider string, count int) {
	dc.mu.Lock()
	defer dc.mu.Unlock()

	stats := dc.Metrics.ProviderStats[provider]
	stats.Collected += count
	dc.Metrics.ProviderStats[provider] = stats
	dc.Metrics.TotalDiscovered += count
}

func (dc *DiscoveryContext) TrackAccepted(provider string, count int) {
	dc.mu.Lock()
	defer dc.mu.Unlock()

	stats := dc.Metrics.ProviderStats[provider]
	stats.Accepted += count
	dc.Metrics.ProviderStats[provider] = stats
}

func (dc *DiscoveryContext) TrackRejected(provider string, count int) {
	dc.mu.Lock()
	defer dc.mu.Unlock()

	stats := dc.Metrics.ProviderStats[provider]
	stats.Rejected += count
	dc.Metrics.ProviderStats[provider] = stats
}
