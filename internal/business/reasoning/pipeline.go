// Package reasoning implements the multi-pass reasoning pipeline that
// transforms raw extraction results into a coherent, deduplicated set of
// entities and relationships ready for graph construction.
package reasoning

import (
	"context"
	"fmt"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/prompts"
)

// ReasoningResult holds the output of the full reasoning pipeline.
type ReasoningResult struct {
	// Entities are the final deduplicated entities.
	Entities []extractor.Entity `json:"entities"`
	// Relationships are the final inferred relationships.
	Relationships []extractor.RawRelationship `json:"relationships"`
	// Insights are high-level business inferences from cross-page reasoning.
	Insights []llm.Insight `json:"insights,omitempty"`
	// Contradictions flags conflicting information found across pages.
	Contradictions []llm.Contradiction `json:"contradictions,omitempty"`
	// PassDurations records how long each reasoning pass took.
	PassDurations map[string]time.Duration `json:"pass_durations"`
	// TotalDuration is the total reasoning pipeline duration.
	TotalDuration time.Duration `json:"total_duration"`
}

// Pipeline orchestrates the multi-pass reasoning sequence:
//  1. Entity Normalization
//  2. Relationship Inference
//  3. Cross-Page Reasoning
//  4. Confidence Calibration
//  5. Entity Resolution
type Pipeline struct {
	provider      llm.Provider
	promptManager *prompts.Manager
}

// NewPipeline creates a reasoning Pipeline.
func NewPipeline(provider llm.Provider, pm *prompts.Manager) *Pipeline {
	return &Pipeline{
		provider:      provider,
		promptManager: pm,
	}
}

// Run executes all reasoning passes in sequence on the merged extraction results.
func (p *Pipeline) Run(
	ctx context.Context,
	extractions map[string]*extractor.ExtractionResult,
	pages []loader.RankedPage,
) (*ReasoningResult, error) {
	pipelineStart := time.Now()
	durations := make(map[string]time.Duration)

	// Merge all extraction results.
	merged := mergeExtractions(extractions)

	// Pass 1: Entity Normalization.
	start := time.Now()
	normalized := NormalizeEntities(merged.entities)
	normalizedRels := merged.relationships
	durations["normalization"] = time.Since(start)

	// Pass 2: Relationship Inference.
	start = time.Now()
	inferred, err := InferRelationships(ctx, p.provider, p.promptManager, normalized, normalizedRels, pages)
	if err != nil {
		// Non-fatal: continue with existing relationships.
		inferred = &InferenceResult{
			Relationships: normalizedRels,
		}
	}
	durations["inference"] = time.Since(start)

	// Pass 3: Cross-Page Reasoning.
	start = time.Now()
	reasoned, err := CrossPageReason(ctx, p.provider, p.promptManager, normalized, inferred.Relationships, pages)
	if err != nil {
		// Non-fatal: continue with current state.
		reasoned = &CrossPageResult{
			Entities:      normalized,
			Relationships: inferred.Relationships,
		}
	}
	durations["cross_page_reasoning"] = time.Since(start)

	// Pass 4: Confidence Calibration.
	start = time.Now()
	calibrated := CalibrateConfidence(reasoned.Entities, reasoned.Relationships)
	durations["calibration"] = time.Since(start)

	// Pass 5: Entity Resolution.
	start = time.Now()
	resolved := ResolveEntities(calibrated.Entities, calibrated.Relationships)
	durations["resolution"] = time.Since(start)

	return &ReasoningResult{
		Entities:       resolved.Entities,
		Relationships:  resolved.Relationships,
		Insights:       reasoned.Insights,
		Contradictions: reasoned.Contradictions,
		PassDurations:  durations,
		TotalDuration:  time.Since(pipelineStart),
	}, nil
}

// mergedExtractions holds the combined output of all extractors.
type mergedExtractions struct {
	entities      []extractor.Entity
	relationships []extractor.RawRelationship
}

// mergeExtractions combines all extractor results into flat lists.
func mergeExtractions(extractions map[string]*extractor.ExtractionResult) mergedExtractions {
	var entities []extractor.Entity
	var relationships []extractor.RawRelationship

	for _, result := range extractions {
		if result == nil {
			continue
		}
		entities = append(entities, result.Entities...)
		relationships = append(relationships, result.Relationships...)
	}

	return mergedExtractions{
		entities:      entities,
		relationships: relationships,
	}
}

// InferenceResult holds the output of the relationship inference pass.
type InferenceResult struct {
	Relationships  []extractor.RawRelationship
	Reclassifications []llm.Reclassification
}

// CrossPageResult holds the output of the cross-page reasoning pass.
type CrossPageResult struct {
	Entities       []extractor.Entity
	Relationships  []extractor.RawRelationship
	Insights       []llm.Insight
	Contradictions []llm.Contradiction
}

// CalibrationResult holds the output of the confidence calibration pass.
type CalibrationResult struct {
	Entities      []extractor.Entity
	Relationships []extractor.RawRelationship
}

// ResolutionResult holds the output of the entity resolution pass.
type ResolutionResult struct {
	Entities      []extractor.Entity
	Relationships []extractor.RawRelationship
}

// entityKey returns a normalized key for dedup purposes.
func entityKey(e extractor.Entity) string {
	return fmt.Sprintf("%s:%s", e.Type, normalizeString(e.Value))
}
