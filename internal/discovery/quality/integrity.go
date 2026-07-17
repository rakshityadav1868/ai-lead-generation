package quality

import (
	"sort"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// IntegrityReport records what the integrity pass found and repaired. It is
// part of the observability surface (spec §11 Graph Integrity) and is safe to
// serialize.
type IntegrityReport struct {
	NodesBefore                   int      `json:"nodes_before"`
	RelationshipsBefore           int      `json:"relationships_before"`
	DanglingRelationshipsRemoved  int      `json:"dangling_relationships_removed"`
	DuplicateRelationshipsRemoved int      `json:"duplicate_relationships_removed"`
	InvalidTypeRelationships      int      `json:"invalid_type_relationships"`
	InvalidTypeNodesRemoved       int      `json:"invalid_type_nodes_removed"`
	OrphanNodes                   int      `json:"orphan_nodes"`
	DuplicateEvidenceNodes        int      `json:"duplicate_evidence_nodes"`
	NodesAfter                    int      `json:"nodes_after"`
	RelationshipsAfter            int      `json:"relationships_after"`
	Notes                         []string `json:"notes,omitempty"`
}

// Repaired reports whether the pass changed anything.
func (r IntegrityReport) Repaired() bool {
	return r.DanglingRelationshipsRemoved > 0 ||
		r.DuplicateRelationshipsRemoved > 0 ||
		r.InvalidTypeNodesRemoved > 0
}

// RepairGraph deterministically repairs a discovery knowledge graph in place
// and returns a report. It is conservative - it only removes what is provably
// corrupt, never real data:
//
//   - Relationships whose source or target node is missing (dangling) are
//     removed. A dangling edge is always corruption.
//   - Exact-duplicate relationships (same source, target, and type) are
//     collapsed to one, keeping the highest confidence.
//   - Nodes with an unrecognized node type are removed along with their edges
//     (they cannot be consumed downstream).
//
// It also counts (but does not remove) orphan nodes and duplicate-value
// evidence nodes for the report - removing those risks dropping standalone
// evidence, which Discovery deliberately preserves.
//
// RepairGraph is idempotent: running it twice yields the same graph and a clean
// second report.
func RepairGraph(g *graph.KnowledgeGraph) IntegrityReport {
	rep := IntegrityReport{}
	if g == nil {
		return rep
	}
	if g.Nodes == nil {
		g.Nodes = map[string]*graph.Node{}
	}
	rep.NodesBefore = len(g.Nodes)
	rep.RelationshipsBefore = len(g.Relationships)

	// 1. Remove nodes with invalid types (and remember them so their edges go too).
	removedNodes := map[string]bool{}
	for id, n := range g.Nodes {
		if n == nil || !graph.IsValidNodeType(n.Type) {
			removedNodes[id] = true
		}
	}
	for id := range removedNodes {
		delete(g.Nodes, id)
		rep.InvalidTypeNodesRemoved++
	}

	// 2. Rebuild the relationship slice: drop dangling, invalid-type, and
	//    duplicate edges deterministically.
	seenEdge := map[string]*graph.Relationship{}
	var kept []*graph.Relationship
	// Sort for deterministic dedup winner (highest confidence, then ID).
	rels := make([]*graph.Relationship, len(g.Relationships))
	copy(rels, g.Relationships)
	sort.SliceStable(rels, func(i, j int) bool {
		if rels[i].Confidence != rels[j].Confidence {
			return rels[i].Confidence > rels[j].Confidence
		}
		return rels[i].ID < rels[j].ID
	})

	for _, rel := range rels {
		if rel == nil {
			continue
		}
		_, srcOK := g.Nodes[rel.SourceID]
		_, tgtOK := g.Nodes[rel.TargetID]
		if !srcOK || !tgtOK {
			rep.DanglingRelationshipsRemoved++
			continue
		}
		if !graph.IsValidRelationType(rel.Type) {
			rep.InvalidTypeRelationships++
			// An invalid relation type is corruption - drop the edge.
			continue
		}
		key := rel.SourceID + "\x00" + string(rel.Type) + "\x00" + rel.TargetID
		if existing, dup := seenEdge[key]; dup {
			rep.DuplicateRelationshipsRemoved++
			// Keep the highest-confidence edge (already first due to sort).
			existing.EvidenceIDs = appendUniqueStr(existing.EvidenceIDs, rel.EvidenceIDs...)
			continue
		}
		seenEdge[key] = rel
		kept = append(kept, rel)
	}
	g.Relationships = kept

	// 3. Rebuild each node's back-reference relationship-ID list from the
	//    surviving edges (stale references would otherwise linger).
	relIDsByNode := map[string][]string{}
	for _, rel := range g.Relationships {
		relIDsByNode[rel.SourceID] = appendUniqueStr(relIDsByNode[rel.SourceID], rel.ID)
		relIDsByNode[rel.TargetID] = appendUniqueStr(relIDsByNode[rel.TargetID], rel.ID)
	}
	for id, n := range g.Nodes {
		if n == nil {
			continue
		}
		n.Relationships = relIDsByNode[id] // nil when the node has no edges
	}

	// 4. Count (do not remove) orphans and duplicate-value evidence nodes.
	connected := map[string]bool{}
	for _, rel := range g.Relationships {
		connected[rel.SourceID] = true
		connected[rel.TargetID] = true
	}
	evidenceValues := map[string]int{}
	for id, n := range g.Nodes {
		if n == nil {
			continue
		}
		if n.Type == graph.NodeTypeEvidence {
			evidenceValues[n.Value]++
		}
		// Candidate companies and evidence may legitimately stand alone.
		if !connected[id] &&
			n.Type != graph.NodeTypeCandidateCompany &&
			n.Type != graph.NodeTypeEvidence &&
			n.Type != graph.NodeTypeCompany {
			rep.OrphanNodes++
		}
	}
	for _, count := range evidenceValues {
		if count > 1 {
			rep.DuplicateEvidenceNodes += count - 1
		}
	}

	rep.NodesAfter = len(g.Nodes)
	rep.RelationshipsAfter = len(g.Relationships)
	return rep
}

func appendUniqueStr(slice []string, items ...string) []string {
	seen := make(map[string]bool, len(slice))
	for _, s := range slice {
		seen[s] = true
	}
	for _, it := range items {
		if it != "" && !seen[it] {
			seen[it] = true
			slice = append(slice, it)
		}
	}
	return slice
}
