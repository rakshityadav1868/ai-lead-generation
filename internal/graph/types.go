package graph

import "time"

// NodeType categorizes entities in the Knowledge Graph.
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
	NodeTypeMarketSegment     NodeType = "market_segment"
	NodeTypeMarketPosition    NodeType = "market_position"
	NodeTypeBuyingMotion      NodeType = "buying_motion"
	NodeTypeTechnicalMaturity NodeType = "technical_maturity"
	NodeTypeProductCategory   NodeType = "product_category"

	// Market Intelligence nodes.
	NodeTypeBuyingTrigger  NodeType = "buying_trigger"
	NodeTypePainTrigger    NodeType = "pain_trigger"
	NodeTypeNegativeTarget NodeType = "negative_target"
	NodeTypeSearchStrategy NodeType = "search_strategy"

	// New Redesigned KG Nodes.
	NodeTypeEvidence      NodeType = "evidence"
	NodeTypeInference     NodeType = "inference"
	NodeTypeCapability    NodeType = "capability"
	NodeTypeMarketInsight NodeType = "market_insight"

	// Discovery Engine Nodes.
	NodeTypeCandidateCompany NodeType = "candidate_company"
	NodeTypeDiscoverySource  NodeType = "discovery_source"
	NodeTypeSelectionReason  NodeType = "selection_reason"
	NodeTypeLinkedInPost     NodeType = "linkedin_post"

	NodeTypeHypothesis       NodeType = "hypothesis"
	NodeTypeObjective        NodeType = "objective"
	NodeTypeQuery            NodeType = "query"
	NodeTypeBuyerEligibility NodeType = "buyer_eligibility"
	NodeTypeBusinessGraph    NodeType = "business_graph"
	NodeTypeMarketGraph      NodeType = "market_graph"
	NodeTypeDiscoverySignal  NodeType = "discovery_signal"

	// Research Engine Nodes.
	NodeTypeResearchVerdict NodeType = "research_verdict"
	NodeTypeResearchReport  NodeType = "research_report"

	// Revenue Activation Nodes (Qualification, Contacts, Outreach).
	NodeTypeOpportunity NodeType = "opportunity"
	NodeTypeContact     NodeType = "contact"
	NodeTypeOutreach    NodeType = "outreach"

	// People Graph Nodes (People stage - first-class decision-maker graph).
	NodeTypePerson NodeType = "person"
	NodeTypeRole   NodeType = "role"
	NodeTypeSignal NodeType = "signal"
)

// validNodeTypes contains the full set of allowed node types.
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
	NodeTypeBuyingTrigger:     true,
	NodeTypePainTrigger:       true,
	NodeTypeNegativeTarget:    true,
	NodeTypeSearchStrategy:    true,

	// Redesigned KG node types
	NodeTypeEvidence:      true,
	NodeTypeInference:     true,
	NodeTypeCapability:    true,
	NodeTypeMarketInsight: true,

	// Discovery Engine Node Types
	NodeTypeCandidateCompany: true,
	NodeTypeDiscoverySource:  true,
	NodeTypeSelectionReason:  true,
	NodeTypeLinkedInPost:     true,
	NodeTypeHypothesis:       true,
	NodeTypeObjective:        true,
	NodeTypeQuery:            true,
	NodeTypeBuyerEligibility: true,
	NodeTypeBusinessGraph:    true,
	NodeTypeMarketGraph:      true,
	NodeTypeDiscoverySignal:  true,

	// Research Engine Node Types
	NodeTypeResearchVerdict: true,
	NodeTypeResearchReport:  true,

	// Revenue Activation Node Types
	NodeTypeOpportunity: true,
	NodeTypeContact:     true,
	NodeTypeOutreach:    true,

	// People Graph Node Types
	NodeTypePerson: true,
	NodeTypeRole:   true,
	NodeTypeSignal: true,
}

// IsValidNodeType reports whether the given string is a recognized node type.
func IsValidNodeType(nt NodeType) bool {
	return validNodeTypes[nt]
}

// RelationType categorizes directed edges between nodes.
type RelationType string

const (
	RelTypeOffers               RelationType = "OFFERS"
	RelTypeSolves               RelationType = "SOLVES"
	RelTypeExperiencedBy        RelationType = "EXPERIENCED_BY"
	RelTypeHasBuyer             RelationType = "HAS_BUYER"
	RelTypeContains             RelationType = "CONTAINS"
	RelTypeTargets              RelationType = "TARGETS"
	RelTypeIntegrates           RelationType = "INTEGRATES_WITH"
	RelTypeCompetesWith         RelationType = "COMPETES_WITH"
	RelTypeSupports             RelationType = "SUPPORTS"
	RelTypeUses                 RelationType = "USES"
	RelTypeBelongsTo            RelationType = "BELONGS_TO"
	RelTypeProduces             RelationType = "PRODUCES"
	RelTypeWorksIn              RelationType = "WORKS_IN"
	RelTypeServes               RelationType = "SERVES"
	RelTypePricedAs             RelationType = "PRICED_AS"
	RelTypeDeployedIn           RelationType = "DEPLOYED_IN"
	RelTypeHasMarketPosition    RelationType = "HAS_MARKET_POSITION"
	RelTypeUsesBuyingMotion     RelationType = "USES_BUYING_MOTION"
	RelTypeHasTechnicalMaturity RelationType = "HAS_TECHNICAL_MATURITY"
	RelTypeHasProductCategory   RelationType = "HAS_PRODUCT_CATEGORY"
	RelTypeTriggersDemand       RelationType = "TRIGGERS_DEMAND"
	RelTypeHasPain              RelationType = "HAS_PAIN"
	RelTypeExcludes             RelationType = "EXCLUDES"
	RelTypeSuggestsStrategy     RelationType = "SUGGESTS_STRATEGY"

	// New Redesigned KG Relation types.
	RelTypeContradicts RelationType = "CONTRADICTS"
	RelTypePurchasedBy RelationType = "PURCHASED_BY"
	RelTypeWorksAt     RelationType = "WORKS_AT"
	RelTypeReplaces    RelationType = "REPLACES"
	RelTypeBuiltOn     RelationType = "BUILT_ON"
	RelTypeEnables     RelationType = "ENABLES"
	RelTypeUsedBy      RelationType = "USED_BY"
	RelTypeIndustry    RelationType = "INDUSTRY"

	// Discovery Engine Relation Types.
	RelTypeDiscoveredVia     RelationType = "DISCOVERED_VIA"
	RelTypeSelectedFor       RelationType = "SELECTED_FOR"
	RelTypeMatchesICP        RelationType = "MATCHES_ICP"
	RelTypeUsesTechnology    RelationType = "USES_TECHNOLOGY"
	RelTypeShowsBuyingSignal RelationType = "SHOWS_BUYING_SIGNAL"
	RelTypeUsesCompetitor    RelationType = "USES_COMPETITOR"
	RelTypeHasGrowthSignal   RelationType = "HAS_GROWTH_SIGNAL"
	RelTypeHasIntentSignal   RelationType = "HAS_INTENT_SIGNAL"
	RelTypeHasEvidence       RelationType = "HAS_EVIDENCE"
	RelTypeRequiresResearch  RelationType = "REQUIRES_RESEARCH"

	RelTypeSupportedBy         RelationType = "SUPPORTED_BY"
	RelTypeAsserts             RelationType = "ASSERTS"
	RelTypeFoundBy             RelationType = "FOUND_BY"
	RelTypeTargetsObjective    RelationType = "TARGETS_OBJECTIVE"
	RelTypeConfirmsHypothesis  RelationType = "CONFIRMS_HYPOTHESIS"
	RelTypeHasBuyerEligibility RelationType = "HAS_BUYER_ELIGIBILITY"
	RelTypeDerivedFrom         RelationType = "DERIVED_FROM"
	RelTypeConfirms            RelationType = "CONFIRMS"

	RelTypeHasSignal      RelationType = "HAS_SIGNAL"
	RelTypeDiscoveredFrom RelationType = "DISCOVERED_FROM"
	RelTypeGeneratedFrom  RelationType = "GENERATED_FROM"

	RelTypePublishedBy RelationType = "PUBLISHED_BY"
	RelTypeMentions    RelationType = "MENTIONS"

	// Revenue Activation Relation Types (Qualification, Contacts, Outreach).
	RelTypeHasOpportunity    RelationType = "HAS_OPPORTUNITY"
	RelTypeContactFor        RelationType = "CONTACT_FOR"
	RelTypeGeneratedOutreach RelationType = "GENERATED_OUTREACH"
	RelTypeAddressedTo       RelationType = "ADDRESSED_TO"

	// People Graph Relation Types.
	RelTypeHasContact RelationType = "HAS_CONTACT" // Company → Person
	RelTypeHasRole    RelationType = "HAS_ROLE"    // Person → Role
	// WORKS_AT (Person → Company), HAS_EVIDENCE (Person → Evidence) and
	// HAS_SIGNAL (Person → Signal) reuse the constants declared above.

	// Research Engine Relation Types.
	RelTypeHasVerdict        RelationType = "HAS_VERDICT"
	RelTypeHasReport         RelationType = "HAS_REPORT"
	RelTypeAssertsUseOf      RelationType = "ASSERTS_USE_OF"
	RelTypeAssertsMigration  RelationType = "ASSERTS_MIGRATION"
	RelTypeAssertsCompetitor RelationType = "ASSERTS_COMPETITOR"
	RelTypeAssertsTool       RelationType = "ASSERTS_TOOL"
	RelTypeAssertsVendor     RelationType = "ASSERTS_VENDOR"
)

// validRelationTypes contains the full set of allowed relationship types.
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
	RelTypeTriggersDemand:       true,
	RelTypeHasPain:              true,
	RelTypeExcludes:             true,
	RelTypeSuggestsStrategy:     true,

	// Redesigned KG Relation types
	RelTypeContradicts: true,
	RelTypePurchasedBy: true,
	RelTypeWorksAt:     true,
	RelTypeReplaces:    true,
	RelTypeBuiltOn:     true,
	RelTypeEnables:     true,
	RelTypeUsedBy:      true,
	RelTypeIndustry:    true,

	// Discovery Engine Relation Types
	RelTypeDiscoveredVia:       true,
	RelTypeSelectedFor:         true,
	RelTypeMatchesICP:          true,
	RelTypeUsesTechnology:      true,
	RelTypeShowsBuyingSignal:   true,
	RelTypeUsesCompetitor:      true,
	RelTypeHasGrowthSignal:     true,
	RelTypeHasIntentSignal:     true,
	RelTypeHasEvidence:         true,
	RelTypeRequiresResearch:    true,
	RelTypeSupportedBy:         true,
	RelTypeAsserts:             true,
	RelTypeFoundBy:             true,
	RelTypeTargetsObjective:    true,
	RelTypeConfirmsHypothesis:  true,
	RelTypeHasBuyerEligibility: true,
	RelTypeDerivedFrom:         true,
	RelTypeConfirms:            true,
	RelTypeHasSignal:           true,
	RelTypeDiscoveredFrom:      true,
	RelTypeGeneratedFrom:       true,
	RelTypePublishedBy:         true,
	RelTypeMentions:            true,
	RelTypeAssertsUseOf:        true,
	RelTypeAssertsMigration:    true,
	RelTypeAssertsCompetitor:   true,
	RelTypeAssertsTool:         true,
	RelTypeAssertsVendor:       true,
	RelTypeHasVerdict:          true,
	RelTypeHasReport:           true,

	// Revenue Activation Relation Types
	RelTypeHasOpportunity:    true,
	RelTypeContactFor:        true,
	RelTypeGeneratedOutreach: true,
	RelTypeAddressedTo:       true,

	// People Graph Relation Types
	RelTypeHasContact: true,
	RelTypeHasRole:    true,
}

// IsValidRelationType reports whether the given string is a recognized relationship type.
func IsValidRelationType(rt RelationType) bool {
	return validRelationTypes[rt]
}

// Evidence traces an extracted fact back to its source in the crawled website.
type Evidence struct {
	PageURL        string `json:"page_url"`
	PageType       string `json:"page_type"`
	Snippet        string `json:"snippet,omitempty"`
	NearestHeading string `json:"nearest_heading,omitempty"`
	Confidence     int    `json:"confidence"`
}

// TraceInfo records the extraction metadata.
type TraceInfo struct {
	ExtractionID    string `json:"extraction_id"`
	ReasoningPass   string `json:"reasoning_pass,omitempty"`
	PromptVersion   string `json:"prompt_version"`
	Model           string `json:"model"`
	SourceExtractor string `json:"source_extractor"`
}

// Node represents a single entity in the Knowledge Graph, conforming to the redesigned requirements.
type Node struct {
	ID            string            `json:"id"`
	Type          NodeType          `json:"type"`
	Value         string            `json:"value"` // Kept for backward compatibility
	CanonicalName string            `json:"canonical_name"`
	Aliases       []string          `json:"aliases"`
	Confidence    int               `json:"confidence"`
	SourceCount   int               `json:"source_count"`
	EvidenceIDs   []string          `json:"evidence_ids"`
	Relationships []string          `json:"relationships"`
	Evidence      []Evidence        `json:"evidence,omitempty"` // Kept for backward compatibility
	Properties    map[string]string `json:"properties,omitempty"`
	Trace         TraceInfo         `json:"trace"`
	CreatedAt     time.Time         `json:"created_at"`
	UpdatedAt     time.Time         `json:"updated_at"`
}

// AddAlias appends an alias, preserving uniqueness.
func (n *Node) AddAlias(alias string) {
	for _, a := range n.Aliases {
		if a == alias {
			return
		}
	}
	n.Aliases = append(n.Aliases, alias)
}

// Relationship represents a directed edge between two nodes.
type Relationship struct {
	ID          string            `json:"id"`
	SourceID    string            `json:"source_id"`
	TargetID    string            `json:"target_id"`
	Type        RelationType      `json:"type"`
	Confidence  int               `json:"confidence"`
	Evidence    []Evidence        `json:"evidence,omitempty"` // Kept for backward compatibility
	EvidenceIDs []string          `json:"evidence_ids"`       // First-class evidence node IDs
	Properties  map[string]string `json:"properties,omitempty"`
	Trace       TraceInfo         `json:"trace"`
	CreatedAt   time.Time         `json:"created_at"`
}

// ValidationError describes a single issue found during graph validation.
type ValidationError struct {
	Severity       string `json:"severity"`
	Message        string `json:"message"`
	NodeID         string `json:"node_id,omitempty"`
	RelationshipID string `json:"relationship_id,omitempty"`
}

// GraphMetadata carries version and provenance information for the entire graph.
type GraphMetadata struct {
	RootURL        string    `json:"root_url"`
	WebsiteURL     string    `json:"website_url"`
	GraphVersion   string    `json:"graph_version"`
	CrawlerVersion string    `json:"crawler_version"`
	EngineVersion  string    `json:"engine_version"`
	ModelName      string    `json:"model_name"`
	PromptVersion  string    `json:"prompt_version"`
	Language       string    `json:"language,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// KnowledgeGraph is the unified data structure that holds all extracted business knowledge.
type KnowledgeGraph struct {
	Nodes         map[string]*Node `json:"nodes"`
	Relationships []*Relationship  `json:"relationships"`
	Metadata      GraphMetadata    `json:"metadata"`
}

// GraphDiff represents the differences between two graphs.
type GraphDiff struct {
	AddedNodes           []*Node         `json:"added_nodes,omitempty"`
	RemovedNodeIDs       []string        `json:"removed_node_ids,omitempty"`
	UpdatedNodes         []*Node         `json:"updated_nodes,omitempty"`
	AddedRelationships   []*Relationship `json:"added_relationships,omitempty"`
	RemovedRelIDs        []string        `json:"removed_relationship_ids,omitempty"`
	UpdatedRelationships []*Relationship `json:"updated_relationships,omitempty"`
}
