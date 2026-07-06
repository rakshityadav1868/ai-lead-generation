package quality

import (
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func node(id string, t graph.NodeType, val string) *graph.Node {
	return &graph.Node{ID: id, Type: t, Value: val, CanonicalName: val, Confidence: 80,
		Properties: map[string]string{}, CreatedAt: time.Now(), UpdatedAt: time.Now()}
}

func TestRepairGraphRemovesDanglingAndDuplicateEdges(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://vendor.io")
	a := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "a")
	b := graph.GenerateNodeID(graph.NodeTypeDiscoverySource, "src")
	g.Nodes[a] = node(a, graph.NodeTypeCandidateCompany, "A")
	g.Nodes[b] = node(b, graph.NodeTypeDiscoverySource, "LinkedIn")

	// Valid edge, a duplicate of it, and a dangling edge to a missing node.
	g.Relationships = []*graph.Relationship{
		{ID: "r1", SourceID: a, TargetID: b, Type: graph.RelTypeDiscoveredFrom, Confidence: 50},
		{ID: "r2", SourceID: a, TargetID: b, Type: graph.RelTypeDiscoveredFrom, Confidence: 90},
		{ID: "r3", SourceID: a, TargetID: "missing-node", Type: graph.RelTypeHasEvidence},
	}

	rep := RepairGraph(g)

	if rep.DanglingRelationshipsRemoved != 1 {
		t.Errorf("expected 1 dangling removed, got %d", rep.DanglingRelationshipsRemoved)
	}
	if rep.DuplicateRelationshipsRemoved != 1 {
		t.Errorf("expected 1 duplicate removed, got %d", rep.DuplicateRelationshipsRemoved)
	}
	if len(g.Relationships) != 1 {
		t.Fatalf("expected 1 surviving edge, got %d", len(g.Relationships))
	}
	// The higher-confidence duplicate must survive.
	if g.Relationships[0].Confidence != 90 {
		t.Errorf("dedup should keep highest-confidence edge, got confidence %d", g.Relationships[0].Confidence)
	}
	// Node back-references must be rebuilt to only the surviving edge.
	if len(g.Nodes[a].Relationships) != 1 || g.Nodes[a].Relationships[0] != "r2" {
		t.Errorf("node relationship back-refs not rebuilt: %v", g.Nodes[a].Relationships)
	}
}

func TestRepairGraphRemovesInvalidNodeTypesAndTheirEdges(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://vendor.io")
	a := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "a")
	bad := "bad-node"
	g.Nodes[a] = node(a, graph.NodeTypeCandidateCompany, "A")
	g.Nodes[bad] = &graph.Node{ID: bad, Type: graph.NodeType("nonsense"), Confidence: 80}
	g.Relationships = []*graph.Relationship{
		{ID: "r1", SourceID: a, TargetID: bad, Type: graph.RelTypeHasEvidence},
	}

	rep := RepairGraph(g)
	if rep.InvalidTypeNodesRemoved != 1 {
		t.Errorf("expected 1 invalid-type node removed, got %d", rep.InvalidTypeNodesRemoved)
	}
	if _, ok := g.Nodes[bad]; ok {
		t.Error("invalid-type node should be deleted")
	}
	// Its edge becomes dangling and is removed.
	if len(g.Relationships) != 0 {
		t.Errorf("edge to removed node should be dropped, got %d", len(g.Relationships))
	}
}

func TestRepairGraphIdempotent(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://vendor.io")
	a := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "a")
	b := graph.GenerateNodeID(graph.NodeTypeEvidence, "ev")
	g.Nodes[a] = node(a, graph.NodeTypeCandidateCompany, "A")
	g.Nodes[b] = node(b, graph.NodeTypeEvidence, "ev")
	g.Relationships = []*graph.Relationship{{ID: "r1", SourceID: a, TargetID: b, Type: graph.RelTypeHasEvidence}}

	first := RepairGraph(g)
	second := RepairGraph(g)
	if second.Repaired() {
		t.Errorf("second repair should be a no-op, got %+v", second)
	}
	if first.NodesAfter != second.NodesAfter || first.RelationshipsAfter != second.RelationshipsAfter {
		t.Error("repair is not idempotent")
	}
}

func TestRepairGraphNilSafe(t *testing.T) {
	rep := RepairGraph(nil)
	if rep.Repaired() {
		t.Error("nil graph repair should report nothing")
	}
}
