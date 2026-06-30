package reasoning

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/extractor"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// relTypeAliases maps non-canonical relationship type strings (that LLMs
// sometimes return) to their canonical counterparts. Applied during resolution
// before the validity check, so aliased types survive instead of being silently
// dropped.
var relTypeAliases = map[graph.RelationType]graph.RelationType{
	// Feature / containment aliases
	"HAS_FEATURE":  graph.RelTypeContains,
	"INCLUDES":     graph.RelTypeContains,
	"CONSISTS_OF":  graph.RelTypeContains,
	"PART_OF":      graph.RelTypeBelongsTo,
	"IS_A":         graph.RelTypeBelongsTo,
	"MEMBER_OF":    graph.RelTypeBelongsTo,
	// Offering aliases
	"PROVIDES":    graph.RelTypeOffers,
	"DELIVERS":    graph.RelTypeOffers,
	"HAS_PRODUCT": graph.RelTypeOffers,
	// Technology / build aliases
	"BUILT_WITH":  graph.RelTypeUses,
	"POWERED_BY":  graph.RelTypeUses,
	"RUNS_ON":     graph.RelTypeUses,
	"BUILT_ON":    graph.RelTypeUses,
	// Support / enabling aliases
	"ENABLES":     graph.RelTypeSupports,
	"FACILITATES": graph.RelTypeSupports,
	"ALLOWS":      graph.RelTypeSupports,
	// Solving aliases
	"ADDRESSES":   graph.RelTypeSolves,
	"FIXES":       graph.RelTypeSolves,
	"RESOLVES":    graph.RelTypeSolves,
	// Targeting aliases
	"USED_BY":     graph.RelTypeTargets,
	"AIMED_AT":    graph.RelTypeTargets,
	"DESIGNED_FOR": graph.RelTypeTargets,
	// Integration aliases
	"INTEGRATES":  graph.RelTypeIntegrates,
	"CONNECTS_TO": graph.RelTypeIntegrates,
	"WORKS_WITH":  graph.RelTypeIntegrates,
	// Competition aliases
	"COMPETES":           graph.RelTypeCompetesWith,
	"IS_COMPETITOR_OF":   graph.RelTypeCompetesWith,
	"ALTERNATIVE_TO":     graph.RelTypeCompetesWith,
}

// canonicalizeRelType maps a relationship type to its canonical form.
// If the type is already canonical or unknown, it is returned unchanged.
func canonicalizeRelType(rt graph.RelationType) graph.RelationType {
	// Normalize to uppercase for lookup.
	upper := graph.RelationType(strings.ToUpper(string(rt)))
	if canonical, ok := relTypeAliases[upper]; ok {
		return canonical
	}
	// If upper-case is already valid, return the upper-cased version
	// (handles cases where LLM returns lowercase like "offers").
	if graph.IsValidRelationType(upper) {
		return upper
	}
	return rt
}

// ResolveEntities performs Pass 5 (Entity Resolution) of the reasoning pipeline.
// It deduplicates entities by fuzzy matching (case-insensitive, whitespace-collapsed)
// and merges properties/evidence. On conflicts, the higher confidence values are preserved.
// It also canonicalizes relationship types before deduplication.
func ResolveEntities(
	entities []extractor.Entity,
	relationships []extractor.RawRelationship,
) *ResolutionResult {
	// Deduplicate entities.
	type key struct {
		nodeType string
		value    string
	}

	entityMap := make(map[key]*extractor.Entity)

	for _, e := range entities {
		k := key{
			nodeType: string(e.Type),
			value:    strings.ToLower(strings.TrimSpace(e.Value)),
		}

		existing, exists := entityMap[k]
		if !exists {
			// Copy entity.
			cpy := e
			entityMap[k] = &cpy
		} else {
			// Merge properties.
			if existing.Properties == nil {
				existing.Properties = make(map[string]string)
			}
			for propKey, propVal := range e.Properties {
				if existingVal, ok := existing.Properties[propKey]; !ok || len(propVal) > len(existingVal) {
					existing.Properties[propKey] = propVal
				}
			}

			// Keep highest confidence.
			if e.Confidence > existing.Confidence {
				existing.Confidence = e.Confidence
			}

			// Merge evidence.
			seenEvidence := make(map[string]bool)
			for _, ev := range existing.Evidence {
				seenEvidence[ev.PageURL+"|"+ev.Snippet] = true
			}
			for _, ev := range e.Evidence {
				evKey := ev.PageURL + "|" + ev.Snippet
				if !seenEvidence[evKey] {
					existing.Evidence = append(existing.Evidence, ev)
					seenEvidence[evKey] = true
				}
			}
		}
	}

	// Reconstruct resolved entities list.
	resolvedEntities := make([]extractor.Entity, 0, len(entityMap))
	for _, e := range entityMap {
		resolvedEntities = append(resolvedEntities, *e)
	}

	// Build casing map so relationship endpoints adopt the canonical casing of
	// resolved entities.
	casingMap := make(map[key]string)
	for k, e := range entityMap {
		casingMap[k] = e.Value
	}

	// Canonicalize rel types, update endpoint casing, and deduplicate.
	resolvedRels := make([]extractor.RawRelationship, 0, len(relationships))
	seenRels := make(map[string]bool)

	for _, r := range relationships {
		// Canonicalize rel type first (before validity check).
		r.RelType = canonicalizeRelType(r.RelType)

		// Drop relationships with still-unrecognized types.
		if !graph.IsValidRelationType(r.RelType) {
			continue
		}

		srcKey := key{nodeType: string(r.SourceType), value: strings.ToLower(strings.TrimSpace(r.SourceValue))}
		tgtKey := key{nodeType: string(r.TargetType), value: strings.ToLower(strings.TrimSpace(r.TargetValue))}

		// If the source/target matches a resolved entity, use its canonical casing.
		if exactSrcName, ok := casingMap[srcKey]; ok {
			r.SourceValue = exactSrcName
		}
		if exactTgtName, ok := casingMap[tgtKey]; ok {
			r.TargetValue = exactTgtName
		}

		relKey := strings.ToLower(r.SourceValue) + "|" + string(r.SourceType) + "|" +
			strings.ToLower(r.TargetValue) + "|" + string(r.TargetType) + "|" + string(r.RelType)

		if seenRels[relKey] {
			continue
		}
		seenRels[relKey] = true
		resolvedRels = append(resolvedRels, r)
	}

	return &ResolutionResult{
		Entities:      resolvedEntities,
		Relationships: resolvedRels,
	}
}
