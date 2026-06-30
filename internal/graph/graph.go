package graph

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"
	"unicode"
)

// NewKnowledgeGraph creates an empty KnowledgeGraph with the given root URL
// and initializes all internal maps.
func NewKnowledgeGraph(rootURL string) *KnowledgeGraph {
	now := time.Now().UTC()
	return &KnowledgeGraph{
		Nodes:         make(map[string]*Node),
		Relationships: make([]*Relationship, 0),
		Metadata: GraphMetadata{
			RootURL:      rootURL,
			WebsiteURL:   rootURL,
			GraphVersion: "1.0.0",
			CreatedAt:    now,
			UpdatedAt:    now,
		},
	}
}

// GenerateNodeID produces a deterministic, collision-resistant ID from a node
// type and its primary value. The same (type, value) pair always yields the
// same ID, regardless of punctuation, hyphens, or dots — so surface-form
// variants like "make.design" and "Make Design" produce identical IDs.
func GenerateNodeID(nodeType NodeType, value string) string {
	normalized := normalizeForID(value)
	input := fmt.Sprintf("%s:%s", nodeType, normalized)
	hash := sha256.Sum256([]byte(input))
	return fmt.Sprintf("%s_%x", nodeType, hash[:8])
}

// normalizeForID produces a canonical string suitable for ID hashing.
// It lowercases, strips all non-alphanumeric/non-space characters, and
// collapses whitespace. This makes punctuation variants hash identically.
func normalizeForID(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var sb strings.Builder
	prevSpace := false
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			sb.WriteRune(r)
			prevSpace = false
		} else if !prevSpace {
			// Replace any non-alphanumeric run with a single space.
			sb.WriteRune(' ')
			prevSpace = true
		}
	}
	return strings.TrimSpace(sb.String())
}

// GenerateRelationshipID produces a deterministic ID from source, target, and
// relationship type.
func GenerateRelationshipID(sourceID, targetID string, relType RelationType) string {
	input := fmt.Sprintf("%s->%s->%s", sourceID, relType, targetID)
	hash := sha256.Sum256([]byte(input))
	return fmt.Sprintf("rel_%x", hash[:8])
}

// AddNode inserts a node into the graph. If a node with the same ID already
// exists, the two are merged: evidence is combined and the higher confidence
// is kept.
func (g *KnowledgeGraph) AddNode(node *Node) {
	if node == nil {
		return
	}
	existing, ok := g.Nodes[node.ID]
	if ok {
		MergeNode(existing, node)
	} else {
		g.Nodes[node.ID] = node
	}
	g.Metadata.UpdatedAt = time.Now().UTC()
}

// AddRelationship appends a relationship to the graph. It returns an error if
// either the source or target node does not exist in the graph.
func (g *KnowledgeGraph) AddRelationship(rel *Relationship) error {
	if rel == nil {
		return fmt.Errorf("graph: cannot add nil relationship")
	}
	if _, ok := g.Nodes[rel.SourceID]; !ok {
		return fmt.Errorf("graph: source node %q not found", rel.SourceID)
	}
	if _, ok := g.Nodes[rel.TargetID]; !ok {
		return fmt.Errorf("graph: target node %q not found", rel.TargetID)
	}
	// Avoid exact duplicates.
	for _, existing := range g.Relationships {
		if existing.SourceID == rel.SourceID &&
			existing.TargetID == rel.TargetID &&
			existing.Type == rel.Type {
			// Merge evidence into existing relationship.
			existing.Evidence = append(existing.Evidence, rel.Evidence...)
			if rel.Confidence > existing.Confidence {
				existing.Confidence = rel.Confidence
			}
			return nil
		}
	}
	g.Relationships = append(g.Relationships, rel)
	g.Metadata.UpdatedAt = time.Now().UTC()
	return nil
}

// GetNode returns the node with the given ID, or nil if not found.
func (g *KnowledgeGraph) GetNode(id string) *Node {
	return g.Nodes[id]
}

// GetNodesByType returns all nodes of the specified type.
func (g *KnowledgeGraph) GetNodesByType(nodeType NodeType) []*Node {
	var result []*Node
	for _, n := range g.Nodes {
		if n.Type == nodeType {
			result = append(result, n)
		}
	}
	return result
}

// GetRelationshipsFrom returns all relationships originating from the given node.
func (g *KnowledgeGraph) GetRelationshipsFrom(nodeID string) []*Relationship {
	var result []*Relationship
	for _, r := range g.Relationships {
		if r.SourceID == nodeID {
			result = append(result, r)
		}
	}
	return result
}

// GetRelationshipsTo returns all relationships pointing to the given node.
func (g *KnowledgeGraph) GetRelationshipsTo(nodeID string) []*Relationship {
	var result []*Relationship
	for _, r := range g.Relationships {
		if r.TargetID == nodeID {
			result = append(result, r)
		}
	}
	return result
}

// MergeNode combines evidence from a new node into an existing node. The higher
// confidence is kept. Properties are merged with new values taking precedence.
func MergeNode(existing, incoming *Node) {
	// Merge evidence, avoiding exact duplicates.
	seen := make(map[string]bool, len(existing.Evidence))
	for _, e := range existing.Evidence {
		key := e.PageURL + "|" + e.Snippet
		seen[key] = true
	}
	for _, e := range incoming.Evidence {
		key := e.PageURL + "|" + e.Snippet
		if !seen[key] {
			existing.Evidence = append(existing.Evidence, e)
			seen[key] = true
		}
	}

	// Keep higher confidence.
	if incoming.Confidence > existing.Confidence {
		existing.Confidence = incoming.Confidence
	}

	// Merge properties (incoming wins on conflict).
	if existing.Properties == nil {
		existing.Properties = make(map[string]string)
	}
	for k, v := range incoming.Properties {
		existing.Properties[k] = v
	}

	existing.UpdatedAt = time.Now().UTC()
}

// Validate checks the graph for structural integrity and returns all issues
// found. It never stops early — all errors are collected.
func (g *KnowledgeGraph) Validate() []ValidationError {
	var errs []ValidationError

	// Check for company node.
	companyNodes := g.GetNodesByType(NodeTypeCompany)
	if len(companyNodes) == 0 {
		errs = append(errs, ValidationError{
			Severity: "error",
			Message:  "graph must contain at least one company node",
		})
	}

	// Check for product node.
	productNodes := g.GetNodesByType(NodeTypeProduct)
	if len(productNodes) == 0 {
		errs = append(errs, ValidationError{
			Severity: "warning",
			Message:  "graph contains no product nodes",
		})
	}

	// Low-confidence company warning.
	for _, cn := range companyNodes {
		if cn.Confidence < 50 {
			errs = append(errs, ValidationError{
				Severity: "warning",
				Message:  fmt.Sprintf("company node has low confidence (%d) — identity extraction may have failed", cn.Confidence),
				NodeID:   cn.ID,
			})
		}
	}

	// Missing OFFERS relationship warning — company should offer at least one product.
	hasOffersRel := false
	for _, rel := range g.Relationships {
		if rel.Type == RelTypeOffers {
			hasOffersRel = true
			break
		}
	}
	if !hasOffersRel && len(productNodes) > 0 {
		errs = append(errs, ValidationError{
			Severity: "warning",
			Message:  "graph has product nodes but no OFFERS relationship connecting company to product",
		})
	}

	// Fuzzy duplicate detection — warn if two nodes of the same type have
	// values that normalize identically (different IDs, same semantic meaning).
	type normKey struct {
		nodeType NodeType
		normVal  string
	}
	normSeen := make(map[normKey]string) // normKey → first node ID
	for id, node := range g.Nodes {
		nk := normKey{
			nodeType: node.Type,
			normVal:  normalizeForID(node.Value),
		}
		if firstID, exists := normSeen[nk]; exists && firstID != id {
			errs = append(errs, ValidationError{
				Severity: "warning",
				Message:  fmt.Sprintf("possible duplicate node: %q normalizes identically to node %q", node.Value, firstID),
				NodeID:   id,
			})
		} else {
			normSeen[nk] = id
		}
	}

	// Check relationship endpoints.
	for _, rel := range g.Relationships {
		if _, ok := g.Nodes[rel.SourceID]; !ok {
			errs = append(errs, ValidationError{
				Severity:       "error",
				Message:        fmt.Sprintf("relationship references missing source node %q", rel.SourceID),
				RelationshipID: rel.ID,
			})
		}
		if _, ok := g.Nodes[rel.TargetID]; !ok {
			errs = append(errs, ValidationError{
				Severity:       "error",
				Message:        fmt.Sprintf("relationship references missing target node %q", rel.TargetID),
				RelationshipID: rel.ID,
			})
		}
		if !IsValidRelationType(rel.Type) {
			errs = append(errs, ValidationError{
				Severity:       "error",
				Message:        fmt.Sprintf("invalid relationship type %q", rel.Type),
				RelationshipID: rel.ID,
			})
		}
	}

	// Check nodes.
	connectedNodes := make(map[string]bool)
	for _, rel := range g.Relationships {
		connectedNodes[rel.SourceID] = true
		connectedNodes[rel.TargetID] = true
	}
	for id, node := range g.Nodes {
		// Confidence range.
		if node.Confidence < 0 || node.Confidence > 100 {
			errs = append(errs, ValidationError{
				Severity: "error",
				Message:  fmt.Sprintf("confidence %d out of range [0, 100]", node.Confidence),
				NodeID:   id,
			})
		}
		// Evidence required.
		if len(node.Evidence) == 0 {
			errs = append(errs, ValidationError{
				Severity: "warning",
				Message:  "node has no evidence",
				NodeID:   id,
			})
		}
		// Valid node type.
		if !IsValidNodeType(node.Type) {
			errs = append(errs, ValidationError{
				Severity: "error",
				Message:  fmt.Sprintf("invalid node type %q", node.Type),
				NodeID:   id,
			})
		}
		// Orphan detection (skip company — it may be the root).
		if node.Type != NodeTypeCompany && !connectedNodes[id] {
			errs = append(errs, ValidationError{
				Severity: "warning",
				Message:  "node is orphaned (no relationships)",
				NodeID:   id,
			})
		}
	}

	return errs
}

// DiffGraphs compares two graphs and returns the differences. The base graph
// is treated as the "old" state and overlay as the "new" state.
func DiffGraphs(base, overlay *KnowledgeGraph) *GraphDiff {
	diff := &GraphDiff{}

	// Detect added and updated nodes.
	for id, newNode := range overlay.Nodes {
		oldNode, exists := base.Nodes[id]
		if !exists {
			diff.AddedNodes = append(diff.AddedNodes, newNode)
		} else if oldNode.Confidence != newNode.Confidence ||
			oldNode.Value != newNode.Value ||
			len(oldNode.Evidence) != len(newNode.Evidence) {
			diff.UpdatedNodes = append(diff.UpdatedNodes, newNode)
		}
	}

	// Detect removed nodes.
	for id := range base.Nodes {
		if _, exists := overlay.Nodes[id]; !exists {
			diff.RemovedNodeIDs = append(diff.RemovedNodeIDs, id)
		}
	}

	// Detect added/updated relationships.
	baseRels := make(map[string]*Relationship, len(base.Relationships))
	for _, r := range base.Relationships {
		baseRels[r.ID] = r
	}
	overlayRels := make(map[string]*Relationship, len(overlay.Relationships))
	for _, r := range overlay.Relationships {
		overlayRels[r.ID] = r
		if _, exists := baseRels[r.ID]; !exists {
			diff.AddedRelationships = append(diff.AddedRelationships, r)
		} else {
			diff.UpdatedRelationships = append(diff.UpdatedRelationships, r)
		}
	}

	// Detect removed relationships.
	for id := range baseRels {
		if _, exists := overlayRels[id]; !exists {
			diff.RemovedRelIDs = append(diff.RemovedRelIDs, id)
		}
	}

	return diff
}

// MergeGraphs produces a new graph that combines base with overlay. Overlay
// nodes and relationships take precedence on conflict.
func MergeGraphs(base, overlay *KnowledgeGraph) *KnowledgeGraph {
	merged := NewKnowledgeGraph(overlay.Metadata.RootURL)
	merged.Metadata = overlay.Metadata

	// Copy base nodes.
	for id, node := range base.Nodes {
		copy := *node
		merged.Nodes[id] = &copy
	}

	// Merge overlay nodes (overlay wins).
	for _, node := range overlay.Nodes {
		merged.AddNode(node)
	}

	// Copy base relationships.
	for _, rel := range base.Relationships {
		copy := *rel
		merged.Relationships = append(merged.Relationships, &copy)
	}

	// Add overlay relationships (dedup handled by AddRelationship).
	for _, rel := range overlay.Relationships {
		_ = merged.AddRelationship(rel)
	}

	return merged
}

// UpdateNode applies partial updates to an existing node. Returns an error if
// the node does not exist.
func (g *KnowledgeGraph) UpdateNode(id string, updates func(n *Node)) error {
	node, ok := g.Nodes[id]
	if !ok {
		return fmt.Errorf("graph: node %q not found", id)
	}
	updates(node)
	node.UpdatedAt = time.Now().UTC()
	g.Metadata.UpdatedAt = time.Now().UTC()
	return nil
}

// UpdateRelationship applies partial updates to an existing relationship.
// Returns an error if the relationship is not found.
func (g *KnowledgeGraph) UpdateRelationship(id string, updates func(r *Relationship)) error {
	for _, rel := range g.Relationships {
		if rel.ID == id {
			updates(rel)
			g.Metadata.UpdatedAt = time.Now().UTC()
			return nil
		}
	}
	return fmt.Errorf("graph: relationship %q not found", id)
}

// NodeCount returns the total number of nodes in the graph.
func (g *KnowledgeGraph) NodeCount() int {
	return len(g.Nodes)
}

// RelationshipCount returns the total number of relationships.
func (g *KnowledgeGraph) RelationshipCount() int {
	return len(g.Relationships)
}
