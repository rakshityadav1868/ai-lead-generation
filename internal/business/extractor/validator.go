package extractor

import (
	"fmt"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// ValidationError describes a single issue found during extraction validation.
type ValidationError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
	Entity  string `json:"entity,omitempty"`
}

// ValidateResult checks all entities and relationships in an ExtractionResult
// for structural correctness. Invalid entries are removed and returned
// alongside the cleaned result.
func ValidateResult(result *ExtractionResult) (*ExtractionResult, []ValidationError) {
	if result == nil {
		return &ExtractionResult{}, []ValidationError{{Field: "result", Message: "nil result"}}
	}

	var errs []ValidationError
	validEntities := make([]Entity, 0, len(result.Entities))
	validRels := make([]RawRelationship, 0, len(result.Relationships))

	// Validate entities.
	seen := make(map[string]bool)
	for _, e := range result.Entities {
		// Required fields.
		if e.Value == "" {
			errs = append(errs, ValidationError{
				Field:   "value",
				Message: "entity value is empty",
			})
			continue
		}
		if !graph.IsValidNodeType(e.Type) {
			errs = append(errs, ValidationError{
				Field:   "type",
				Message: fmt.Sprintf("invalid node type: %s", e.Type),
				Entity:  e.Value,
			})
			continue
		}

		// Confidence range.
		if e.Confidence < 0 {
			e.Confidence = 0
		}
		if e.Confidence > 100 {
			e.Confidence = 100
		}

		// Duplicate detection (by type + normalized value).
		key := fmt.Sprintf("%s:%s", e.Type, normalizeValue(e.Value))
		if seen[key] {
			errs = append(errs, ValidationError{
				Field:   "duplicate",
				Message: fmt.Sprintf("duplicate entity: %s", e.Value),
				Entity:  e.Value,
			})
			continue
		}
		seen[key] = true

		validEntities = append(validEntities, e)
	}

	// Validate relationships.
	for _, r := range result.Relationships {
		if r.SourceValue == "" || r.TargetValue == "" {
			errs = append(errs, ValidationError{
				Field:   "relationship",
				Message: "source or target value is empty",
			})
			continue
		}
		if !graph.IsValidRelationType(r.RelType) {
			errs = append(errs, ValidationError{
				Field:   "rel_type",
				Message: fmt.Sprintf("invalid relationship type: %s", r.RelType),
			})
			continue
		}
		if !graph.IsValidNodeType(r.SourceType) || !graph.IsValidNodeType(r.TargetType) {
			errs = append(errs, ValidationError{
				Field:   "node_type",
				Message: "invalid source or target node type in relationship",
			})
			continue
		}

		// Confidence range.
		if r.Confidence < 0 {
			r.Confidence = 0
		}
		if r.Confidence > 100 {
			r.Confidence = 100
		}

		validRels = append(validRels, r)
	}

	return &ExtractionResult{
		Entities:      validEntities,
		Relationships: validRels,
		ExtractorName: result.ExtractorName,
		TokenUsage:    result.TokenUsage,
	}, errs
}

// normalizeValue lowercases and trims whitespace for dedup comparison.
func normalizeValue(s string) string {
	result := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 32
		}
		result = append(result, c)
	}
	// Trim leading/trailing spaces.
	start := 0
	for start < len(result) && result[start] == ' ' {
		start++
	}
	end := len(result)
	for end > start && result[end-1] == ' ' {
		end--
	}
	return string(result[start:end])
}
