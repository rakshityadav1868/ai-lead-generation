package llm

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// ParsedEntity is the intermediate representation of an entity parsed from
// LLM JSON output, before conversion to graph types.
type ParsedEntity struct {
	Type       string            `json:"type"`
	Value      string            `json:"value"`
	Properties map[string]any    `json:"properties,omitempty"`
	Confidence int               `json:"confidence"`
	Evidence   []ParsedEvidence  `json:"evidence"`
}

// ParsedRelationship is the intermediate representation of a relationship.
type ParsedRelationship struct {
	SourceValue string           `json:"source_value"`
	SourceType  string           `json:"source_type"`
	TargetValue string           `json:"target_value"`
	TargetType  string           `json:"target_type"`
	RelType     string           `json:"rel_type"`
	Confidence  int              `json:"confidence"`
	Evidence    []ParsedEvidence `json:"evidence"`
	Reasoning   string           `json:"reasoning,omitempty"`
}

// ParsedEvidence is the intermediate representation of evidence.
type ParsedEvidence struct {
	PageURL        string `json:"page_url"`
	PageType       string `json:"page_type"`
	Snippet        string `json:"snippet,omitempty"`
	NearestHeading string `json:"nearest_heading,omitempty"`
	Confidence     int    `json:"confidence"`
}

// ExtractionResponse is the top-level JSON structure returned by extractors.
type ExtractionResponse struct {
	Entities      []ParsedEntity       `json:"entities"`
	Relationships []ParsedRelationship `json:"relationships"`
}

// ReasonerResponse is the JSON structure returned by the cross-page reasoner.
type ReasonerResponse struct {
	InferredRelationships []ParsedRelationship `json:"inferred_relationships"`
	Reclassifications     []Reclassification   `json:"reclassifications"`
	Insights              []Insight            `json:"insights"`
	Contradictions        []Contradiction      `json:"contradictions"`
}

// Reclassification indicates that an entity's type should change.
type Reclassification struct {
	EntityValue string `json:"entity_value"`
	OldType     string `json:"old_type"`
	NewType     string `json:"new_type"`
	Confidence  int    `json:"confidence"`
	Reasoning   string `json:"reasoning"`
}

// Insight is a high-level business inference from cross-page reasoning.
type Insight struct {
	Type               string   `json:"type"`
	Value              string   `json:"value"`
	Confidence         int      `json:"confidence"`
	SupportingEntities []string `json:"supporting_entities"`
}

// Contradiction flags conflicting information across pages.
type Contradiction struct {
	Entity     string `json:"entity"`
	PageA      string `json:"page_a"`
	ClaimA     string `json:"claim_a"`
	PageB      string `json:"page_b"`
	ClaimB     string `json:"claim_b"`
	Resolution string `json:"resolution"`
}

// ParseExtractionResponse parses raw LLM output into a structured
// ExtractionResponse. It rejects malformed responses and validates all fields.
func ParseExtractionResponse(raw string) (*ExtractionResponse, error) {
	cleaned := extractJSON(raw)
	if cleaned == "" {
		snippet := raw
		if len(snippet) > 150 {
			snippet = snippet[:150] + "..."
		}
		return nil, fmt.Errorf("llm parser: no JSON found in response (raw response: %q)", snippet)
	}

	var resp ExtractionResponse
	if err := json.Unmarshal([]byte(cleaned), &resp); err != nil {
		return nil, fmt.Errorf("llm parser: invalid JSON: %w", err)
	}

	// Validate entities.
	valid := make([]ParsedEntity, 0, len(resp.Entities))
	for _, e := range resp.Entities {
		if err := validateParsedEntity(&e); err != nil {
			continue // Drop invalid entities silently.
		}
		valid = append(valid, e)
	}
	resp.Entities = valid

	// Validate relationships.
	validRels := make([]ParsedRelationship, 0, len(resp.Relationships))
	for _, r := range resp.Relationships {
		if err := validateParsedRelationship(&r); err != nil {
			continue
		}
		validRels = append(validRels, r)
	}
	resp.Relationships = validRels

	return &resp, nil
}

// ParseReasonerResponse parses raw LLM output from the cross-page reasoner.
func ParseReasonerResponse(raw string) (*ReasonerResponse, error) {
	cleaned := extractJSON(raw)
	if cleaned == "" {
		snippet := raw
		if len(snippet) > 150 {
			snippet = snippet[:150] + "..."
		}
		return nil, fmt.Errorf("llm parser: no JSON found in reasoner response (raw response: %q)", snippet)
	}

	var resp ReasonerResponse
	if err := json.Unmarshal([]byte(cleaned), &resp); err != nil {
		return nil, fmt.Errorf("llm parser: invalid reasoner JSON: %w", err)
	}

	return &resp, nil
}

// ConvertEvidence converts parsed evidence to graph evidence.
func ConvertEvidence(parsed []ParsedEvidence) []graph.Evidence {
	result := make([]graph.Evidence, 0, len(parsed))
	for _, pe := range parsed {
		result = append(result, graph.Evidence{
			PageURL:        pe.PageURL,
			PageType:       pe.PageType,
			Snippet:        pe.Snippet,
			NearestHeading: pe.NearestHeading,
			Confidence:     clampConfidence(pe.Confidence),
		})
	}
	return result
}

// validateParsedEntity checks that a parsed entity has required fields.
func validateParsedEntity(e *ParsedEntity) error {
	if strings.TrimSpace(e.Value) == "" {
		return fmt.Errorf("entity value is empty")
	}
	if strings.TrimSpace(e.Type) == "" {
		return fmt.Errorf("entity type is empty")
	}
	// Normalize common LLM type aliases before validity check.
	e.Type = normalizeEntityType(e.Type)
	if !graph.IsValidNodeType(graph.NodeType(e.Type)) {
		return fmt.Errorf("invalid entity type: %s", e.Type)
	}
	e.Confidence = clampConfidence(e.Confidence)
	// Models often omit confidence; 0 would drop every entity at minConfidence=40
	// and produced customers=0 with a successful extractor run (alguna.com).
	if e.Confidence == 0 {
		e.Confidence = 70
	}
	return nil
}

// normalizeEntityType maps LLM drift aliases onto closed graph node types.
func normalizeEntityType(t string) string {
	t = strings.ToLower(strings.TrimSpace(t))
	switch t {
	case "customer_segment", "target_customer", "target_customers", "segment",
		"audience", "buyer", "buyer_segment", "icp_segment", "named_customer",
		"client", "clients", "customers":
		return string(graph.NodeTypeCustomer)
	case "persona", "buyer_role", "decision_maker", "buyerpersona", "role":
		return string(graph.NodeTypeBuyerPersona)
	case "products", "product_name", "offering", "service":
		return string(graph.NodeTypeProduct)
	case "features", "capability", "capabilities":
		return string(graph.NodeTypeFeature)
	case "use_cases", "usecase", "use-case":
		return string(graph.NodeTypeUseCase)
	case "industries", "vertical", "verticals":
		return string(graph.NodeTypeIndustry)
	default:
		return t
	}
}

// validateParsedRelationship checks that a parsed relationship has required fields.
func validateParsedRelationship(r *ParsedRelationship) error {
	if strings.TrimSpace(r.SourceValue) == "" || strings.TrimSpace(r.TargetValue) == "" {
		return fmt.Errorf("relationship source or target is empty")
	}
	if strings.TrimSpace(r.RelType) == "" {
		return fmt.Errorf("relationship type is empty")
	}
	if !graph.IsValidRelationType(graph.RelationType(r.RelType)) {
		return fmt.Errorf("invalid relationship type: %s", r.RelType)
	}
	r.Confidence = clampConfidence(r.Confidence)
	return nil
}

// clampConfidence ensures confidence is in the valid range [0, 100].
func clampConfidence(c int) int {
	if c < 0 {
		return 0
	}
	if c > 100 {
		return 100
	}
	return c
}

// extractJSON finds the first JSON object or array in a string. LLMs often
// wrap JSON in markdown code blocks or add explanatory text.
// It parses the string tracking quotes and escape characters to ignore braces/brackets
// that appear inside string literals.
func extractJSON(s string) string {
	s = strings.TrimSpace(s)

	for i := 0; i < len(s); i++ {
		if s[i] == '{' || s[i] == '[' {
			block := findBalancedBlock(s, i)
			if block != "" {
				if json.Valid([]byte(block)) {
					return block
				}
			}
		}
	}
	return ""
}

func findBalancedBlock(s string, start int) string {
	openChar := s[start]
	closeChar := byte('}')
	if openChar == '[' {
		closeChar = ']'
	}

	depth := 0
	inString := false
	escaped := false

	for i := start; i < len(s); i++ {
		char := s[i]
		if escaped {
			escaped = false
			continue
		}
		if char == '\\' {
			escaped = true
			continue
		}
		if char == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		if char == openChar {
			depth++
		} else if char == closeChar {
			depth--
			if depth == 0 {
				return s[start : i+1]
			}
		}
	}
	return ""
}
