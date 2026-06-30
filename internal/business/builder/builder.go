package builder

import (
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/reasoning"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// Builder constructs a KnowledgeGraph from resolved entities and relationships.
// It contains zero AI logic.
type Builder struct{}

// NewBuilder creates a graph Builder.
func NewBuilder() *Builder {
	return &Builder{}
}

// Build creates a KnowledgeGraph, constructs nodes, adds relationships,
// and stamps metadata.
func (b *Builder) Build(resolved *reasoning.ReasoningResult, meta graph.GraphMetadata) (*graph.KnowledgeGraph, error) {
	g := graph.NewKnowledgeGraph(meta.RootURL)
	g.Metadata = meta
	g.Metadata.UpdatedAt = time.Now().UTC()

	// Convert entities to Nodes.
	for _, e := range resolved.Entities {
		nodeID := graph.GenerateNodeID(e.Type, e.Value)
		node := &graph.Node{
			ID:         nodeID,
			Type:       e.Type,
			Value:      e.Value,
			Confidence: e.Confidence,
			Evidence:   e.Evidence,
			Properties: e.Properties,
			Trace:      e.Trace,
			CreatedAt:  time.Now().UTC(),
			UpdatedAt:  time.Now().UTC(),
		}
		g.AddNode(node)
	}

	// Convert relationships.
	for _, r := range resolved.Relationships {
		sourceID := graph.GenerateNodeID(r.SourceType, r.SourceValue)
		targetID := graph.GenerateNodeID(r.TargetType, r.TargetValue)

		// Make sure endpoints exist (otherwise validator would fail).
		// If an extractor returned a relationship to an endpoint it forgot to return
		// as an entity, we create a placeholder node for it.
		if g.GetNode(sourceID) == nil {
			g.AddNode(&graph.Node{
				ID:         sourceID,
				Type:       r.SourceType,
				Value:      r.SourceValue,
				Confidence: r.Confidence,
				Evidence:   r.Evidence,
				Trace:      r.Trace,
				CreatedAt:  time.Now().UTC(),
				UpdatedAt:  time.Now().UTC(),
			})
		}
		if g.GetNode(targetID) == nil {
			g.AddNode(&graph.Node{
				ID:         targetID,
				Type:       r.TargetType,
				Value:      r.TargetValue,
				Confidence: r.Confidence,
				Evidence:   r.Evidence,
				Trace:      r.Trace,
				CreatedAt:  time.Now().UTC(),
				UpdatedAt:  time.Now().UTC(),
			})
		}

		relID := graph.GenerateRelationshipID(sourceID, targetID, r.RelType)
		rel := &graph.Relationship{
			ID:         relID,
			SourceID:   sourceID,
			TargetID:   targetID,
			Type:       r.RelType,
			Confidence: r.Confidence,
			Evidence:   r.Evidence,
			Trace:      r.Trace,
			CreatedAt:  time.Now().UTC(),
		}
		_ = g.AddRelationship(rel)
	}

	return g, nil
}
