package graph

import (
	"testing"
	"time"
)

func TestGenerateNodeID_Deterministic(t *testing.T) {
	id1 := GenerateNodeID(NodeTypeProduct, "Payment Orchestration")
	id2 := GenerateNodeID(NodeTypeProduct, "payment orchestration")
	if id1 != id2 {
		t.Errorf("IDs should be case-insensitive: %q != %q", id1, id2)
	}

	id3 := GenerateNodeID(NodeTypeProduct, "  payment orchestration  ")
	if id1 != id3 {
		t.Errorf("IDs should be whitespace-insensitive: %q != %q", id1, id3)
	}

	id4 := GenerateNodeID(NodeTypeFeature, "payment orchestration")
	if id1 == id4 {
		t.Errorf("different types should produce different IDs: %q == %q", id1, id4)
	}
}

func TestGenerateRelationshipID_Deterministic(t *testing.T) {
	id1 := GenerateRelationshipID("src_1", "tgt_1", RelTypeOffers)
	id2 := GenerateRelationshipID("src_1", "tgt_1", RelTypeOffers)
	if id1 != id2 {
		t.Errorf("same inputs should produce same ID: %q != %q", id1, id2)
	}

	id3 := GenerateRelationshipID("src_1", "tgt_1", RelTypeSolves)
	if id1 == id3 {
		t.Error("different rel types should produce different IDs")
	}
}

func TestAddNode_NewNode(t *testing.T) {
	g := NewKnowledgeGraph("https://example.com")
	node := &Node{
		ID:         GenerateNodeID(NodeTypeProduct, "TestProduct"),
		Type:       NodeTypeProduct,
		Value:      "TestProduct",
		Confidence: 80,
		Evidence:   []Evidence{{PageURL: "https://example.com", Confidence: 80}},
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	g.AddNode(node)

	if g.NodeCount() != 1 {
		t.Errorf("expected 1 node, got %d", g.NodeCount())
	}
	if g.GetNode(node.ID) == nil {
		t.Error("node should be retrievable after adding")
	}
}

func TestAddNode_MergesExisting(t *testing.T) {
	g := NewKnowledgeGraph("https://example.com")
	id := GenerateNodeID(NodeTypeProduct, "TestProduct")

	node1 := &Node{
		ID:         id,
		Type:       NodeTypeProduct,
		Value:      "TestProduct",
		Confidence: 70,
		Evidence:   []Evidence{{PageURL: "https://example.com/a", Snippet: "snippet_a", Confidence: 70}},
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}
	node2 := &Node{
		ID:         id,
		Type:       NodeTypeProduct,
		Value:      "TestProduct",
		Confidence: 90,
		Evidence:   []Evidence{{PageURL: "https://example.com/b", Snippet: "snippet_b", Confidence: 90}},
		Properties: map[string]string{"category": "api"},
		CreatedAt:  time.Now().UTC(),
		UpdatedAt:  time.Now().UTC(),
	}

	g.AddNode(node1)
	g.AddNode(node2)

	if g.NodeCount() != 1 {
		t.Errorf("expected 1 merged node, got %d", g.NodeCount())
	}
	merged := g.GetNode(id)
	if merged.Confidence != 90 {
		t.Errorf("expected confidence 90, got %d", merged.Confidence)
	}
	if len(merged.Evidence) != 2 {
		t.Errorf("expected 2 evidence records, got %d", len(merged.Evidence))
	}
	if merged.Properties["category"] != "api" {
		t.Error("properties should be merged from incoming node")
	}
}

func TestAddRelationship_ValidEndpoints(t *testing.T) {
	g := NewKnowledgeGraph("https://example.com")
	srcID := GenerateNodeID(NodeTypeCompany, "Acme")
	tgtID := GenerateNodeID(NodeTypeProduct, "Widget")

	g.AddNode(&Node{ID: srcID, Type: NodeTypeCompany, Value: "Acme", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	g.AddNode(&Node{ID: tgtID, Type: NodeTypeProduct, Value: "Widget", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	rel := &Relationship{
		ID:         GenerateRelationshipID(srcID, tgtID, RelTypeOffers),
		SourceID:   srcID,
		TargetID:   tgtID,
		Type:       RelTypeOffers,
		Confidence: 95,
		CreatedAt:  time.Now().UTC(),
	}
	if err := g.AddRelationship(rel); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if g.RelationshipCount() != 1 {
		t.Errorf("expected 1 relationship, got %d", g.RelationshipCount())
	}
}

func TestAddRelationship_MissingSource(t *testing.T) {
	g := NewKnowledgeGraph("https://example.com")
	tgtID := GenerateNodeID(NodeTypeProduct, "Widget")
	g.AddNode(&Node{ID: tgtID, Type: NodeTypeProduct, Value: "Widget", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	rel := &Relationship{
		ID:       "rel_test",
		SourceID: "nonexistent",
		TargetID: tgtID,
		Type:     RelTypeOffers,
	}
	if err := g.AddRelationship(rel); err == nil {
		t.Error("expected error for missing source node")
	}
}

func TestAddRelationship_Dedup(t *testing.T) {
	g := NewKnowledgeGraph("https://example.com")
	srcID := GenerateNodeID(NodeTypeCompany, "Acme")
	tgtID := GenerateNodeID(NodeTypeProduct, "Widget")
	g.AddNode(&Node{ID: srcID, Type: NodeTypeCompany, Value: "Acme", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	g.AddNode(&Node{ID: tgtID, Type: NodeTypeProduct, Value: "Widget", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	rel := &Relationship{
		ID:         GenerateRelationshipID(srcID, tgtID, RelTypeOffers),
		SourceID:   srcID,
		TargetID:   tgtID,
		Type:       RelTypeOffers,
		Confidence: 80,
		Evidence:   []Evidence{{PageURL: "https://example.com/a", Confidence: 80}},
		CreatedAt:  time.Now().UTC(),
	}
	_ = g.AddRelationship(rel)

	rel2 := &Relationship{
		ID:         GenerateRelationshipID(srcID, tgtID, RelTypeOffers),
		SourceID:   srcID,
		TargetID:   tgtID,
		Type:       RelTypeOffers,
		Confidence: 95,
		Evidence:   []Evidence{{PageURL: "https://example.com/b", Confidence: 95}},
		CreatedAt:  time.Now().UTC(),
	}
	_ = g.AddRelationship(rel2)

	if g.RelationshipCount() != 1 {
		t.Errorf("expected 1 relationship after dedup, got %d", g.RelationshipCount())
	}
	if g.Relationships[0].Confidence != 95 {
		t.Errorf("expected merged confidence 95, got %d", g.Relationships[0].Confidence)
	}
	if len(g.Relationships[0].Evidence) != 2 {
		t.Errorf("expected 2 evidence records, got %d", len(g.Relationships[0].Evidence))
	}
}

func TestGetNodesByType(t *testing.T) {
	g := NewKnowledgeGraph("https://example.com")
	g.AddNode(&Node{ID: "p1", Type: NodeTypeProduct, Value: "A", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	g.AddNode(&Node{ID: "p2", Type: NodeTypeProduct, Value: "B", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	g.AddNode(&Node{ID: "c1", Type: NodeTypeCompany, Value: "C", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	products := g.GetNodesByType(NodeTypeProduct)
	if len(products) != 2 {
		t.Errorf("expected 2 products, got %d", len(products))
	}
	companies := g.GetNodesByType(NodeTypeCompany)
	if len(companies) != 1 {
		t.Errorf("expected 1 company, got %d", len(companies))
	}
}

func TestGetRelationshipsFromTo(t *testing.T) {
	g := NewKnowledgeGraph("https://example.com")
	g.AddNode(&Node{ID: "a", Type: NodeTypeCompany, Value: "A", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	g.AddNode(&Node{ID: "b", Type: NodeTypeProduct, Value: "B", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	g.AddNode(&Node{ID: "c", Type: NodeTypeFeature, Value: "C", CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	_ = g.AddRelationship(&Relationship{ID: "r1", SourceID: "a", TargetID: "b", Type: RelTypeOffers, CreatedAt: time.Now().UTC()})
	_ = g.AddRelationship(&Relationship{ID: "r2", SourceID: "b", TargetID: "c", Type: RelTypeContains, CreatedAt: time.Now().UTC()})

	from := g.GetRelationshipsFrom("a")
	if len(from) != 1 {
		t.Errorf("expected 1 outbound from A, got %d", len(from))
	}
	to := g.GetRelationshipsTo("b")
	if len(to) != 1 {
		t.Errorf("expected 1 inbound to B, got %d", len(to))
	}
}

func TestValidate_MissingCompany(t *testing.T) {
	g := NewKnowledgeGraph("https://example.com")
	g.AddNode(&Node{ID: "p1", Type: NodeTypeProduct, Value: "Widget", Confidence: 80,
		Evidence: []Evidence{{PageURL: "u", Confidence: 80}}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	errs := g.Validate()
	foundCompanyErr := false
	for _, e := range errs {
		if e.Severity == "error" && e.Message == "graph must contain at least one company node" {
			foundCompanyErr = true
		}
	}
	if !foundCompanyErr {
		t.Error("expected error about missing company node")
	}
}

func TestValidate_ConfidenceOutOfRange(t *testing.T) {
	g := NewKnowledgeGraph("https://example.com")
	g.AddNode(&Node{ID: "c1", Type: NodeTypeCompany, Value: "Acme", Confidence: 150,
		Evidence: []Evidence{{PageURL: "u", Confidence: 80}}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	errs := g.Validate()
	found := false
	for _, e := range errs {
		if e.NodeID == "c1" && e.Severity == "error" {
			found = true
		}
	}
	if !found {
		t.Error("expected error for confidence out of range")
	}
}

func TestValidate_OrphanNode(t *testing.T) {
	g := NewKnowledgeGraph("https://example.com")
	g.AddNode(&Node{ID: "c1", Type: NodeTypeCompany, Value: "Acme", Confidence: 90,
		Evidence: []Evidence{{PageURL: "u", Confidence: 90}}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	g.AddNode(&Node{ID: "p1", Type: NodeTypeProduct, Value: "Widget", Confidence: 80,
		Evidence: []Evidence{{PageURL: "u", Confidence: 80}}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	errs := g.Validate()
	orphanFound := false
	for _, e := range errs {
		if e.NodeID == "p1" && e.Severity == "warning" {
			orphanFound = true
		}
	}
	if !orphanFound {
		t.Error("expected orphan warning for unconnected product node")
	}
}

func TestDiffGraphs(t *testing.T) {
	base := NewKnowledgeGraph("https://example.com")
	base.AddNode(&Node{ID: "c1", Type: NodeTypeCompany, Value: "Acme", Confidence: 80, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	base.AddNode(&Node{ID: "p1", Type: NodeTypeProduct, Value: "Old", Confidence: 70, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	overlay := NewKnowledgeGraph("https://example.com")
	overlay.AddNode(&Node{ID: "c1", Type: NodeTypeCompany, Value: "Acme", Confidence: 90, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	overlay.AddNode(&Node{ID: "p2", Type: NodeTypeProduct, Value: "New", Confidence: 85, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	diff := DiffGraphs(base, overlay)

	if len(diff.AddedNodes) != 1 {
		t.Errorf("expected 1 added node, got %d", len(diff.AddedNodes))
	}
	if len(diff.RemovedNodeIDs) != 1 {
		t.Errorf("expected 1 removed node, got %d", len(diff.RemovedNodeIDs))
	}
	if len(diff.UpdatedNodes) != 1 {
		t.Errorf("expected 1 updated node, got %d", len(diff.UpdatedNodes))
	}
}

func TestMergeGraphs(t *testing.T) {
	base := NewKnowledgeGraph("https://example.com")
	base.AddNode(&Node{ID: "c1", Type: NodeTypeCompany, Value: "Acme", Confidence: 80,
		Evidence: []Evidence{{PageURL: "u1", Snippet: "s1", Confidence: 80}}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	overlay := NewKnowledgeGraph("https://example.com")
	overlay.AddNode(&Node{ID: "c1", Type: NodeTypeCompany, Value: "Acme", Confidence: 95,
		Evidence: []Evidence{{PageURL: "u2", Snippet: "s2", Confidence: 95}}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})
	overlay.AddNode(&Node{ID: "p1", Type: NodeTypeProduct, Value: "Widget", Confidence: 85,
		Evidence: []Evidence{{PageURL: "u3", Snippet: "s3", Confidence: 85}}, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	merged := MergeGraphs(base, overlay)
	if merged.NodeCount() != 2 {
		t.Errorf("expected 2 nodes, got %d", merged.NodeCount())
	}
	c1 := merged.GetNode("c1")
	if c1.Confidence != 95 {
		t.Errorf("expected merged confidence 95, got %d", c1.Confidence)
	}
	if len(c1.Evidence) != 2 {
		t.Errorf("expected 2 evidence records, got %d", len(c1.Evidence))
	}
}

func TestIsValidNodeType(t *testing.T) {
	if !IsValidNodeType(NodeTypeCompany) {
		t.Error("expected company to be valid")
	}
	if IsValidNodeType(NodeType("invalid")) {
		t.Error("expected 'invalid' to be invalid")
	}
}

func TestIsValidRelationType(t *testing.T) {
	if !IsValidRelationType(RelTypeOffers) {
		t.Error("expected OFFERS to be valid")
	}
	if IsValidRelationType(RelationType("INVALID")) {
		t.Error("expected 'INVALID' to be invalid")
	}
}

func TestUpdateNode(t *testing.T) {
	g := NewKnowledgeGraph("https://example.com")
	g.AddNode(&Node{ID: "c1", Type: NodeTypeCompany, Value: "Acme", Confidence: 80, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()})

	err := g.UpdateNode("c1", func(n *Node) {
		n.Confidence = 95
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if g.GetNode("c1").Confidence != 95 {
		t.Error("expected updated confidence")
	}

	err = g.UpdateNode("nonexistent", func(n *Node) {})
	if err == nil {
		t.Error("expected error for nonexistent node")
	}
}
