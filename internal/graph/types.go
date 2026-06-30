package graph

import "time"

// NodeType categorizes entities in the Business Knowledge Graph.
type NodeType string

const (
	NodeTypeCompany           NodeType = "company"
	NodeTypeProduct           NodeType = "product"
	NodeTypeProblem           NodeType = "problem"
	NodeTypeCustomer          NodeType = "customer"
	NodeTypeBuyerPersona      NodeType = "buyer_persona"
	NodeTypeFeature           NodeType = "feature"
	NodeTypeIndustry          NodeType = "industry"
	NodeTypePricing           NodeType = "pricing"
	NodeTypeBusinessModel     NodeType = "business_model"
	NodeTypeIntegration       NodeType = "integration"
	NodeTypeCompetitor        NodeType = "competitor"
	NodeTypeTechnology        NodeType = "technology"
	NodeTypeUseCase           NodeType = "use_case"
	NodeTypeRegion            NodeType = "region"
	NodeTypeDepartment        NodeType = "department"
	NodeTypeWorkflow          NodeType = "workflow"
	// Market inference node types — added by the Market Inferrer (Step 7).
	// These represent inferred target market attributes derived from the full graph.
	NodeTypeMarketSegment     NodeType = "market_segment"     // Company size target: Enterprise, Startup, SMB
	NodeTypeMarketPosition    NodeType = "market_position"    // Strategic position: Developer First, API First
	NodeTypeBuyingMotion      NodeType = "buying_motion"      // Purchase pattern: PLG, Self Serve, Enterprise Sales
	NodeTypeTechnicalMaturity NodeType = "technical_maturity" // Technical level: API First, AI Native, Low Code
	NodeTypeProductCategory   NodeType = "product_category"   // Core category: AI Infrastructure, Developer Tools
)

// validNodeTypes is the exhaustive set of allowed node types.
var validNodeTypes = map[NodeType]bool{
	NodeTypeCompany:           true,
	NodeTypeProduct:           true,
	NodeTypeProblem:           true,
	NodeTypeCustomer:          true,
	NodeTypeBuyerPersona:      true,
	NodeTypeFeature:           true,
	NodeTypeIndustry:          true,
	NodeTypePricing:           true,
	NodeTypeBusinessModel:     true,
	NodeTypeIntegration:       true,
	NodeTypeCompetitor:        true,
	NodeTypeTechnology:        true,
	NodeTypeUseCase:           true,
	NodeTypeRegion:            true,
	NodeTypeDepartment:        true,
	NodeTypeWorkflow:          true,
	NodeTypeMarketSegment:     true,
	NodeTypeMarketPosition:    true,
	NodeTypeBuyingMotion:      true,
	NodeTypeTechnicalMaturity: true,
	NodeTypeProductCategory:   true,
}

// IsValidNodeType reports whether the given string is a recognized node type.
func IsValidNodeType(nt NodeType) bool {
	return validNodeTypes[nt]
}

// RelationType categorizes directed edges between nodes.
type RelationType string

const (
	RelTypeOffers              RelationType = "OFFERS"
	RelTypeSolves              RelationType = "SOLVES"
	RelTypeExperiencedBy       RelationType = "EXPERIENCED_BY"
	RelTypeHasBuyer            RelationType = "HAS_BUYER"
	RelTypeContains            RelationType = "CONTAINS"
	RelTypeTargets             RelationType = "TARGETS"
	RelTypeIntegrates          RelationType = "INTEGRATES_WITH"
	RelTypeCompetesWith        RelationType = "COMPETES_WITH"
	RelTypeSupports            RelationType = "SUPPORTS"
	RelTypeUses                RelationType = "USES"
	RelTypeBelongsTo           RelationType = "BELONGS_TO"
	RelTypeProduces            RelationType = "PRODUCES"
	RelTypeWorksIn             RelationType = "WORKS_IN"
	RelTypeServes              RelationType = "SERVES"
	RelTypePricedAs            RelationType = "PRICED_AS"
	RelTypeDeployedIn          RelationType = "DEPLOYED_IN"
	// Market inference relationship types — added by the Market Inferrer (Step 7).
	RelTypeHasMarketPosition   RelationType = "HAS_MARKET_POSITION"
	RelTypeUsesBuyingMotion    RelationType = "USES_BUYING_MOTION"
	RelTypeHasTechnicalMaturity RelationType = "HAS_TECHNICAL_MATURITY"
	RelTypeHasProductCategory  RelationType = "HAS_PRODUCT_CATEGORY"
)

// validRelationTypes is the exhaustive set of allowed relationship types.
var validRelationTypes = map[RelationType]bool{
	RelTypeOffers:               true,
	RelTypeSolves:               true,
	RelTypeExperiencedBy:        true,
	RelTypeHasBuyer:             true,
	RelTypeContains:             true,
	RelTypeTargets:              true,
	RelTypeIntegrates:           true,
	RelTypeCompetesWith:         true,
	RelTypeSupports:             true,
	RelTypeUses:                 true,
	RelTypeBelongsTo:            true,
	RelTypeProduces:             true,
	RelTypeWorksIn:              true,
	RelTypeServes:               true,
	RelTypePricedAs:             true,
	RelTypeDeployedIn:           true,
	RelTypeHasMarketPosition:    true,
	RelTypeUsesBuyingMotion:     true,
	RelTypeHasTechnicalMaturity: true,
	RelTypeHasProductCategory:   true,
}

// IsValidRelationType reports whether the given string is a recognized relationship type.
func IsValidRelationType(rt RelationType) bool {
	return validRelationTypes[rt]
}

// Evidence traces an extracted fact back to its source in the crawled website.
// Every node and relationship must carry at least one evidence record.
type Evidence struct {
	// PageURL is the URL of the page where this evidence was found.
	PageURL string `json:"page_url"`
	// PageType is the heuristic page classification from the crawler.
	PageType string `json:"page_type"`
	// Snippet is the relevant text excerpt that supports this fact.
	Snippet string `json:"snippet,omitempty"`
	// NearestHeading is the heading under which this evidence appeared.
	NearestHeading string `json:"nearest_heading,omitempty"`
	// Confidence is the evidence-level confidence score (0–100).
	Confidence int `json:"confidence"`
}

// TraceInfo records the provenance of an extracted entity or relationship,
// enabling full traceability from every graph node back to the extraction
// that created it.
type TraceInfo struct {
	// ExtractionID is a unique identifier for this extraction operation.
	ExtractionID string `json:"extraction_id"`
	// ReasoningPass is the name of the reasoning pass that produced/modified this entity.
	// Empty for entities produced directly by extractors.
	ReasoningPass string `json:"reasoning_pass,omitempty"`
	// PromptVersion is the version of the prompt template used.
	PromptVersion string `json:"prompt_version"`
	// Model is the LLM model name used for extraction.
	Model string `json:"model"`
	// SourceExtractor is the name of the extractor that originally produced this entity.
	SourceExtractor string `json:"source_extractor"`
}

// Node represents a single entity in the Knowledge Graph.
type Node struct {
	// ID is the unique identifier, deterministically derived from Type + Value.
	ID string `json:"id"`
	// Type categorizes this node.
	Type NodeType `json:"type"`
	// Value is the primary human-readable label for this entity.
	Value string `json:"value"`
	// Confidence is the aggregate confidence score (0–100).
	Confidence int `json:"confidence"`
	// Evidence contains all supporting evidence for this entity.
	Evidence []Evidence `json:"evidence"`
	// Properties holds additional typed attributes.
	Properties map[string]string `json:"properties,omitempty"`
	// Trace records extraction provenance.
	Trace TraceInfo `json:"trace"`
	// CreatedAt is when this node was first created.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is when this node was last modified.
	UpdatedAt time.Time `json:"updated_at"`
}

// Relationship represents a directed edge between two nodes.
type Relationship struct {
	// ID is the unique identifier for this relationship.
	ID string `json:"id"`
	// SourceID is the ID of the source node.
	SourceID string `json:"source_id"`
	// TargetID is the ID of the target node.
	TargetID string `json:"target_id"`
	// Type categorizes this relationship.
	Type RelationType `json:"type"`
	// Confidence is the aggregate confidence score (0–100).
	Confidence int `json:"confidence"`
	// Evidence contains all supporting evidence for this relationship.
	Evidence []Evidence `json:"evidence"`
	// Properties holds additional typed attributes.
	Properties map[string]string `json:"properties,omitempty"`
	// Trace records extraction provenance.
	Trace TraceInfo `json:"trace"`
	// CreatedAt is when this relationship was first created.
	CreatedAt time.Time `json:"created_at"`
}

// GraphMetadata carries version and provenance information for the entire graph.
type GraphMetadata struct {
	// RootURL is the website URL that was analyzed.
	RootURL string `json:"root_url"`
	// WebsiteURL is the canonical website URL (may differ from RootURL after redirects).
	WebsiteURL string `json:"website_url"`
	// GraphVersion is the schema version of the graph structure.
	GraphVersion string `json:"graph_version"`
	// CrawlerVersion is the version of the crawler that produced the input data.
	CrawlerVersion string `json:"crawler_version"`
	// EngineVersion is the version of the Business Understanding Engine.
	EngineVersion string `json:"engine_version"`
	// ModelName is the primary LLM model used for extraction.
	ModelName string `json:"model_name"`
	// PromptVersion is the version of the prompt templates used.
	PromptVersion string `json:"prompt_version"`
	// Language is the primary language detected on the website.
	Language string `json:"language,omitempty"`
	// CreatedAt is when the graph was first generated.
	CreatedAt time.Time `json:"created_at"`
	// UpdatedAt is when the graph was last modified.
	UpdatedAt time.Time `json:"updated_at"`
}

// KnowledgeGraph is the unified data structure that holds all extracted
// business knowledge. Every downstream engine (Market Understanding, Discovery,
// Research, Qualification, Decision Maker) consumes this graph.
type KnowledgeGraph struct {
	// Nodes maps node IDs to their Node records.
	Nodes map[string]*Node `json:"nodes"`
	// Relationships contains all directed edges.
	Relationships []*Relationship `json:"relationships"`
	// Metadata carries graph-level provenance and version information.
	Metadata GraphMetadata `json:"metadata"`
}

// GraphDiff represents the differences between two graphs, used for
// incremental updates when re-crawling a website.
type GraphDiff struct {
	AddedNodes          []*Node         `json:"added_nodes,omitempty"`
	RemovedNodeIDs      []string        `json:"removed_node_ids,omitempty"`
	UpdatedNodes        []*Node         `json:"updated_nodes,omitempty"`
	AddedRelationships  []*Relationship `json:"added_relationships,omitempty"`
	RemovedRelIDs       []string        `json:"removed_relationship_ids,omitempty"`
	UpdatedRelationships []*Relationship `json:"updated_relationships,omitempty"`
}

// ValidationError describes a single issue found during graph validation.
type ValidationError struct {
	// Severity is "error" or "warning".
	Severity string `json:"severity"`
	// Message describes the issue.
	Message string `json:"message"`
	// NodeID is the relevant node ID, if applicable.
	NodeID string `json:"node_id,omitempty"`
	// RelationshipID is the relevant relationship ID, if applicable.
	RelationshipID string `json:"relationship_id,omitempty"`
}
