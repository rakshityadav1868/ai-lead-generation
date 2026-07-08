package reasoning

import (
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/extractor"
)

// CalibrateConfidence performs Pass 4 of the reasoning pipeline. It adjusts the
// confidence of entities and relationships deterministically based on evidence
// counts, multiple page supports, and potential source categories.
// For example, facts backed by multiple pages get a boost, while facts based on
// weak single page evidence or zero evidence are calibrated downwards.
func CalibrateConfidence(
	entities []extractor.Entity,
	relationships []extractor.RawRelationship,
) *CalibrationResult {
	calibratedEntities := make([]extractor.Entity, len(entities))
	copy(calibratedEntities, entities)

	calibratedRels := make([]extractor.RawRelationship, len(relationships))
	copy(calibratedRels, relationships)

	// Calibrate entity confidence.
	for i, e := range calibratedEntities {
		c := e.Confidence
		if c == 0 {
			c = 80
		}

		evidenceCount := len(e.Evidence)
		if evidenceCount == 0 {
			// Penalty for no evidence.
			c = c / 2
		} else if evidenceCount > 1 {
			// Boost for multi-page support.
			c = c + 10
		}

		// Cap confidence between 0 and 100.
		if c < 0 {
			c = 0
		}
		if c > 100 {
			c = 100
		}
		calibratedEntities[i].Confidence = c
	}

	// Calibrate relationship confidence.
	for i, r := range calibratedRels {
		c := r.Confidence
		if c == 0 {
			c = 80
		}

		evidenceCount := len(r.Evidence)
		if evidenceCount == 0 {
			c = c / 2
		} else if evidenceCount > 1 {
			c = c + 10
		}

		if c < 0 {
			c = 0
		}
		if c > 100 {
			c = 100
		}
		calibratedRels[i].Confidence = c
	}

	return &CalibrationResult{
		Entities:      calibratedEntities,
		Relationships: calibratedRels,
	}
}
