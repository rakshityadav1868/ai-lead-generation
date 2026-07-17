// Package extractor provides the Extractor interface and concrete extractors
// for each business entity type. Every extractor is independent - it reads
// only from crawler output pages and never depends on another extractor's
// result.
package extractor

import (
	"context"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/business/loader"
	"github.com/rakshityadav1868/ai-lead-generation/internal/crawler/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// Extractor is the interface that all entity extractors implement.
// Each extractor has one responsibility: extract entities of a specific type
// from crawled page content using an LLM.
type Extractor interface {
	// Extract processes ranked pages and returns extracted entities and
	// relationships. It must never depend on another extractor's output.
	Extract(ctx context.Context, pages []loader.RankedPage) (*ExtractionResult, error)

	// Name returns the unique name of this extractor (e.g., "identity", "product").
	Name() string

	// TargetPageTypes returns the page types this extractor wants to analyze.
	TargetPageTypes() []types.PageType

	// SkipIfNoTargets dictates if we skip the extractor when no targets exist.
	SkipIfNoTargets() bool

	// MaxPromptTokens returns the budget limit for this extractor's prompt.
	MaxPromptTokens() int

	// SelectionRules returns the generic selector rules for this extractor.
	SelectionRules() loader.SectionSelector
}

// ExtractionResult holds all entities and relationships extracted by a single
// extractor in one run.
type ExtractionResult struct {
	// Entities contains all extracted entities.
	Entities []Entity `json:"entities"`
	// Relationships contains all extracted relationships.
	Relationships []RawRelationship `json:"relationships"`
	// ExtractorName identifies which extractor produced this result.
	ExtractorName string `json:"extractor_name"`
	// TokenUsage records LLM consumption for this extraction.
	TokenUsage llm.TokenUsage `json:"token_usage"`
}

// Entity is a single extracted business entity before graph construction.
type Entity struct {
	// Type is the graph node type.
	Type graph.NodeType `json:"type"`
	// Value is the primary label.
	Value string `json:"value"`
	// Properties holds additional typed attributes.
	Properties map[string]string `json:"properties,omitempty"`
	// Confidence is the extraction confidence (0-100).
	Confidence int `json:"confidence"`
	// Evidence traces this entity back to source pages.
	Evidence []graph.Evidence `json:"evidence"`
	// Trace records extraction provenance.
	Trace graph.TraceInfo `json:"trace"`
}

// RawRelationship is an extracted relationship before graph construction.
type RawRelationship struct {
	SourceValue string             `json:"source_value"`
	SourceType  graph.NodeType     `json:"source_type"`
	TargetValue string             `json:"target_value"`
	TargetType  graph.NodeType     `json:"target_type"`
	RelType     graph.RelationType `json:"rel_type"`
	Confidence  int                `json:"confidence"`
	Evidence    []graph.Evidence   `json:"evidence"`
	Trace       graph.TraceInfo    `json:"trace"`
}
