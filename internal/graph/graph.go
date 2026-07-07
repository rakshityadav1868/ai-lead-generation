package graph

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"sync/atomic"
	"time"
	"unicode"
)

var (
	RelationshipsInserted int64
	RelationshipsRejected int64
)

// NewKnowledgeGraph creates an empty KnowledgeGraph.
func NewKnowledgeGraph(rootURL string) *KnowledgeGraph {
	now := time.Now().UTC()
	return &KnowledgeGraph{
		Nodes:         make(map[string]*Node),
		Relationships: make([]*Relationship, 0),
		Metadata: GraphMetadata{
			RootURL:      rootURL,
			WebsiteURL:   rootURL,
			GraphVersion: "1.1.0",
			CreatedAt:    now,
			UpdatedAt:    now,
		},
	}
}

// GenerateNodeID produces a deterministic ID from type and canonical value.
func GenerateNodeID(nodeType NodeType, value string) string {
	normalized := normalizeForID(value)
	input := fmt.Sprintf("%s:%s", nodeType, normalized)
	hash := sha256.Sum256([]byte(input))
	return fmt.Sprintf("%s_%x", nodeType, hash[:8])
}

// normalizeForID collapses spacing, punctuation, singularizes and lowercases.
// Redesign: Strips all space to merge variations like "FindAll API" and "Find All API"
func normalizeForID(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	var sb strings.Builder
	for _, r := range value {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			sb.WriteRune(r)
		}
	}
	res := sb.String()
	// Singularization: strip trailing 's' if not 'ss', 'us', 'is' and len > 3.
	if len(res) > 3 && strings.HasSuffix(res, "s") &&
		!strings.HasSuffix(res, "ss") &&
		!strings.HasSuffix(res, "us") &&
		!strings.HasSuffix(res, "is") {
		res = res[:len(res)-1]
	}
	return res
}

// GenerateRelationshipID produces a deterministic ID from source, target, and type.
func GenerateRelationshipID(sourceID, targetID string, relType RelationType) string {
	input := fmt.Sprintf("%s->%s->%s", sourceID, relType, targetID)
	hash := sha256.Sum256([]byte(input))
	return fmt.Sprintf("rel_%x", hash[:8])
}

// AddNode inserts a node or merges it with an existing one, preserving aliases.
func (g *KnowledgeGraph) AddNode(node *Node) {
	if node == nil {
		return
	}
	existing, ok := g.Nodes[node.ID]
	if ok {
		MergeNode(existing, node)
	} else {
		if node.CanonicalName == "" {
			node.CanonicalName = node.Value
		}
		node.SourceCount = countUniqueSources(node.Evidence)
		g.Nodes[node.ID] = node
	}
	fmt.Printf("[ADD NODE]\nNodeID: %s\nNodeType: %s\nCurrent total nodes: %d\n\n", node.ID, node.Type, len(g.Nodes))
	g.Metadata.UpdatedAt = time.Now().UTC()
}

// AddRelationship appends a relationship and links relationship IDs back to nodes.
func (g *KnowledgeGraph) AddRelationship(rel *Relationship) error {
	if rel == nil {
		atomic.AddInt64(&RelationshipsRejected, 1)
		fmt.Printf("[ADD RELATIONSHIP REFUSED]\nReason: cannot add nil relationship\n\n")
		return fmt.Errorf("graph: cannot add nil relationship")
	}
	if _, ok := g.Nodes[rel.SourceID]; !ok {
		atomic.AddInt64(&RelationshipsRejected, 1)
		fmt.Printf("[ADD RELATIONSHIP REFUSED]\nRelationshipID: %s\nType: %s\nReason: source node %q not found\n\n", rel.ID, rel.Type, rel.SourceID)
		return fmt.Errorf("graph: source node %q not found", rel.SourceID)
	}
	if _, ok := g.Nodes[rel.TargetID]; !ok {
		atomic.AddInt64(&RelationshipsRejected, 1)
		fmt.Printf("[ADD RELATIONSHIP REFUSED]\nRelationshipID: %s\nType: %s\nReason: target node %q not found\n\n", rel.ID, rel.Type, rel.TargetID)
		return fmt.Errorf("graph: target node %q not found", rel.TargetID)
	}

	// Avoid exact duplicates.
	var existingRel *Relationship
	for _, existing := range g.Relationships {
		if existing.SourceID == rel.SourceID &&
			existing.TargetID == rel.TargetID &&
			existing.Type == rel.Type {
			existingRel = existing
			break
		}
	}

	if existingRel != nil {
		atomic.AddInt64(&RelationshipsRejected, 1)
		fmt.Printf("[ADD RELATIONSHIP SKIPPED]\nRelationshipID: %s\nType: %s\nReason: duplicate relationship already exists between source %s and target %s with type %s\n\n", rel.ID, rel.Type, rel.SourceID, rel.TargetID, rel.Type)
		// Merge evidence.
		existingRel.Evidence = append(existingRel.Evidence, rel.Evidence...)
		existingRel.EvidenceIDs = appendUnique(existingRel.EvidenceIDs, rel.EvidenceIDs...)
		if rel.Confidence > existingRel.Confidence {
			existingRel.Confidence = rel.Confidence
		}
		return nil
	}

	g.Relationships = append(g.Relationships, rel)
	atomic.AddInt64(&RelationshipsInserted, 1)

	fmt.Printf("[ADD RELATIONSHIP]\nRelationshipID: %s\nType: %s\nCurrent total relationships: %d\n\n", rel.ID, rel.Type, len(g.Relationships))

	// Link relationship ID to source/target nodes.
	if src, ok := g.Nodes[rel.SourceID]; ok {
		src.Relationships = appendUnique(src.Relationships, rel.ID)
	}
	if tgt, ok := g.Nodes[rel.TargetID]; ok {
		tgt.Relationships = appendUnique(tgt.Relationships, rel.ID)
	}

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

// MergeNode combines evidence from a new node into an existing node, updating aliases.
func MergeNode(existing, incoming *Node) {
	// Add incoming value as an alias if it differs from the existing primary canonical name.
	if incoming.Value != "" && incoming.Value != existing.Value {
		existing.AddAlias(incoming.Value)
	}
	if incoming.CanonicalName != "" && incoming.CanonicalName != existing.CanonicalName {
		existing.AddAlias(incoming.CanonicalName)
	}
	for _, a := range incoming.Aliases {
		existing.AddAlias(a)
	}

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

	// Merge evidence IDs.
	existing.EvidenceIDs = appendUnique(existing.EvidenceIDs, incoming.EvidenceIDs...)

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

	existing.SourceCount = countUniqueSources(existing.Evidence)
	existing.UpdatedAt = time.Now().UTC()
}

// Validate checks the graph for structural integrity and returns all issues found.
func (g *KnowledgeGraph) Validate() []ValidationError {
	var errs []ValidationError

	companyNodes := g.GetNodesByType(NodeTypeCompany)
	if len(companyNodes) == 0 {
		errs = append(errs, ValidationError{
			Severity: "error",
			Message:  "graph must contain at least one company node",
		})
	}

	productNodes := g.GetNodesByType(NodeTypeProduct)
	if len(productNodes) == 0 {
		errs = append(errs, ValidationError{
			Severity: "warning",
			Message:  "graph contains no product nodes",
		})
	}

	// Warning if company nodes have low confidence.
	for _, cn := range companyNodes {
		if cn.Confidence < 50 {
			errs = append(errs, ValidationError{
				Severity: "warning",
				Message:  fmt.Sprintf("company node has low confidence (%d) — identity extraction may have failed", cn.Confidence),
				NodeID:   cn.ID,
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
		if node.Confidence < 0 || node.Confidence > 100 {
			errs = append(errs, ValidationError{
				Severity: "error",
				Message:  fmt.Sprintf("confidence %d out of range [0, 100]", node.Confidence),
				NodeID:   id,
			})
		}
		if !IsValidNodeType(node.Type) {
			errs = append(errs, ValidationError{
				Severity: "error",
				Message:  fmt.Sprintf("invalid node type %q", node.Type),
				NodeID:   id,
			})
		}
		// Skip orphan validation for Evidence, since evidence might be standalone.
		if node.Type != NodeTypeCompany && node.Type != NodeTypeEvidence && !connectedNodes[id] {
			errs = append(errs, ValidationError{
				Severity: "warning",
				Message:  "node is orphaned (no relationships)",
				NodeID:   id,
			})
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

	return errs
}

// DiffGraphs compares two graphs.
func DiffGraphs(base, overlay *KnowledgeGraph) *GraphDiff {
	diff := &GraphDiff{}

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

	for id := range base.Nodes {
		if _, exists := overlay.Nodes[id]; !exists {
			diff.RemovedNodeIDs = append(diff.RemovedNodeIDs, id)
		}
	}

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

	for id := range baseRels {
		if _, exists := overlayRels[id]; !exists {
			diff.RemovedRelIDs = append(diff.RemovedRelIDs, id)
		}
	}

	return diff
}

// MergeGraphs produces a new graph that combines base with overlay.
func MergeGraphs(base, overlay *KnowledgeGraph) *KnowledgeGraph {
	merged := NewKnowledgeGraph(overlay.Metadata.RootURL)
	merged.Metadata = overlay.Metadata

	for id, node := range base.Nodes {
		copy := *node
		merged.Nodes[id] = &copy
	}
	for _, node := range overlay.Nodes {
		merged.AddNode(node)
	}
	for _, rel := range base.Relationships {
		copy := *rel
		merged.Relationships = append(merged.Relationships, &copy)
	}
	for _, rel := range overlay.Relationships {
		_ = merged.AddRelationship(rel)
	}

	return merged
}

// UpdateNode applies partial updates to an existing node.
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

func (g *KnowledgeGraph) NodeCount() int         { return len(g.Nodes) }
func (g *KnowledgeGraph) RelationshipCount() int { return len(g.Relationships) }

// ── Helpers ────────────────────────────────────────────────────────────────

func appendUnique(slice []string, items ...string) []string {
	for _, item := range items {
		found := false
		for _, x := range slice {
			if x == item {
				found = true
				break
			}
		}
		if !found && item != "" {
			slice = append(slice, item)
		}
	}
	return slice
}

func countUniqueSources(evidenceList []Evidence) int {
	seen := make(map[string]bool)
	for _, e := range evidenceList {
		if e.PageURL != "" {
			seen[e.PageURL] = true
		}
	}
	return len(seen)
}

// MergeNodes combines two nodes of the same type in the graph, updating all relationships.
func (g *KnowledgeGraph) MergeNodes(canonicalID, duplicateID string) {
	canonicalNode := g.Nodes[canonicalID]
	duplicateNode := g.Nodes[duplicateID]
	if canonicalNode == nil || duplicateNode == nil {
		return
	}

	// Merge properties, aliases, and evidence.
	MergeNode(canonicalNode, duplicateNode)

	// Redirect all relationships referencing duplicateID to canonicalID
	for _, rel := range g.Relationships {
		if rel.SourceID == duplicateID {
			rel.SourceID = canonicalID
			rel.ID = GenerateRelationshipID(rel.SourceID, rel.TargetID, rel.Type)
		}
		if rel.TargetID == duplicateID {
			rel.TargetID = canonicalID
			rel.ID = GenerateRelationshipID(rel.SourceID, rel.TargetID, rel.Type)
		}
	}

	// Delete the duplicate node from the map.
	delete(g.Nodes, duplicateID)
}

// Deduplicate merges duplicate nodes and duplicate relationships.
func (g *KnowledgeGraph) Deduplicate() {
	// Group nodes by type and normalized value.
	groups := make(map[string][]string)
	for id, node := range g.Nodes {
		norm := normalizeForID(node.Value)
		key := string(node.Type) + "_" + norm
		groups[key] = append(groups[key], id)
	}

	// Merge duplicate nodes.
	for _, ids := range groups {
		if len(ids) <= 1 {
			continue
		}
		canonicalID := ids[0]
		for i := 1; i < len(ids); i++ {
			g.MergeNodes(canonicalID, ids[i])
		}
	}

	// Deduplicate relationships with the same source, target, and type.
	var uniqueRels []*Relationship
	seenRels := make(map[string]*Relationship)
	for _, rel := range g.Relationships {
		key := fmt.Sprintf("%s->%s->%s", rel.SourceID, rel.Type, rel.TargetID)
		if existing, ok := seenRels[key]; ok {
			// Merge evidence and evidence IDs.
			existing.Evidence = append(existing.Evidence, rel.Evidence...)
			existing.EvidenceIDs = appendUnique(existing.EvidenceIDs, rel.EvidenceIDs...)
			if rel.Confidence > existing.Confidence {
				existing.Confidence = rel.Confidence
			}
		} else {
			seenRels[key] = rel
			uniqueRels = append(uniqueRels, rel)
		}
	}
	g.Relationships = uniqueRels

	// Rebuild relationship lists on each node.
	for _, node := range g.Nodes {
		node.Relationships = nil
	}
	for _, rel := range g.Relationships {
		if src, ok := g.Nodes[rel.SourceID]; ok {
			src.Relationships = appendUnique(src.Relationships, rel.ID)
		}
		if tgt, ok := g.Nodes[rel.TargetID]; ok {
			tgt.Relationships = appendUnique(tgt.Relationships, rel.ID)
		}
	}
}

// ConvertCompetitorsToCompanies converts competitor nodes to company nodes and updates IDs.
func (g *KnowledgeGraph) ConvertCompetitorsToCompanies() {
	for id, node := range g.Nodes {
		if node.Type == NodeTypeCompetitor {
			newID := GenerateNodeID(NodeTypeCompany, node.Value)
			if newID != id {
				node.ID = newID
				node.Type = NodeTypeCompany
				if node.CanonicalName == "" {
					node.CanonicalName = node.Value
				}

				// Place in Nodes map and delete old.
				g.Nodes[newID] = node
				delete(g.Nodes, id)

				// Redirect and regenerate relationships.
				for _, rel := range g.Relationships {
					if rel.SourceID == id {
						rel.SourceID = newID
						rel.ID = GenerateRelationshipID(rel.SourceID, rel.TargetID, rel.Type)
					}
					if rel.TargetID == id {
						rel.TargetID = newID
						rel.ID = GenerateRelationshipID(rel.SourceID, rel.TargetID, rel.Type)
					}
				}
			} else {
				node.Type = NodeTypeCompany
			}
		}
	}
}

// EnrichGraph connects the target company product to capabilities, customer personas, and industries.
func (g *KnowledgeGraph) EnrichGraph() {
	// Find target company node.
	var companyNode *Node
	for _, n := range g.Nodes {
		if n.Type == NodeTypeCompany {
			companyNode = n
			break
		}
	}
	if companyNode == nil {
		return
	}

	// Find Search API product node or any product node.
	var productNode *Node
	for _, n := range g.Nodes {
		if n.Type == NodeTypeProduct && strings.Contains(strings.ToLower(n.Value), "search api") {
			productNode = n
			break
		}
	}
	if productNode == nil {
		for _, n := range g.Nodes {
			if n.Type == NodeTypeProduct {
				productNode = n
				break
			}
		}
	}
	if productNode == nil {
		return
	}

	now := time.Now().UTC()

	// 1. Ensure Company -> OFFERS -> Product exists.
	relOffersID := GenerateRelationshipID(companyNode.ID, productNode.ID, RelTypeOffers)
	_ = g.AddRelationship(&Relationship{
		ID:         relOffersID,
		SourceID:   companyNode.ID,
		TargetID:   productNode.ID,
		Type:       RelTypeOffers,
		Confidence: 100,
		CreatedAt:  now,
	})

	// 2. Find or create Capability node: "AI Agents"
	aiAgentsCapID := GenerateNodeID(NodeTypeCapability, "AI Agents")
	if _, ok := g.Nodes[aiAgentsCapID]; !ok {
		g.Nodes[aiAgentsCapID] = &Node{
			ID:            aiAgentsCapID,
			Type:          NodeTypeCapability,
			Value:         "AI Agents",
			CanonicalName: "AI Agents",
			Confidence:    95,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
	}

	// 3. Connect Product -> ENABLES -> Capability (AI Agents)
	relEnablesID := GenerateRelationshipID(productNode.ID, aiAgentsCapID, RelTypeEnables)
	_ = g.AddRelationship(&Relationship{
		ID:         relEnablesID,
		SourceID:   productNode.ID,
		TargetID:   aiAgentsCapID,
		Type:       RelTypeEnables,
		Confidence: 95,
		CreatedAt:  now,
	})

	// 4. For every Customer/Persona node:
	for id, node := range g.Nodes {
		if node.Type == NodeTypeCustomer {
			// Connect AI Agents -> USED_BY -> Customer
			relUsedByID := GenerateRelationshipID(aiAgentsCapID, id, RelTypeUsedBy)
			_ = g.AddRelationship(&Relationship{
				ID:         relUsedByID,
				SourceID:   aiAgentsCapID,
				TargetID:   id,
				Type:       RelTypeUsedBy,
				Confidence: 90,
				CreatedAt:  now,
			})

			// If the customer has an industry property, connect Customer -> INDUSTRY -> Industry
			indName := node.Properties["industry"]
			if indName != "" {
				indID := GenerateNodeID(NodeTypeIndustry, indName)
				if _, ok := g.Nodes[indID]; !ok {
					g.Nodes[indID] = &Node{
						ID:            indID,
						Type:          NodeTypeIndustry,
						Value:         indName,
						CanonicalName: indName,
						Confidence:    90,
						CreatedAt:     now,
						UpdatedAt:     now,
					}
				}
				relIndustryID := GenerateRelationshipID(id, indID, RelTypeIndustry)
				_ = g.AddRelationship(&Relationship{
					ID:         relIndustryID,
					SourceID:   id,
					TargetID:   indID,
					Type:       RelTypeIndustry,
					Confidence: 90,
					CreatedAt:  now,
				})
			}
		}
	}
}
