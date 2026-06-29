package types

import (
	"testing"
)

func TestLinkGraph(t *testing.T) {
	g := LinkGraph{}

	g.AddEdge(LinkEdge{
		SourceURL: "https://example.com/",
		TargetURL: "https://example.com/pricing",
	})
	g.AddEdge(LinkEdge{
		SourceURL: "https://example.com/",
		TargetURL: "https://example.com/features",
	})
	g.AddEdge(LinkEdge{
		SourceURL: "https://example.com/features",
		TargetURL: "https://example.com/pricing",
	})
	// Duplicate edge, should be ignored
	g.AddEdge(LinkEdge{
		SourceURL: "https://example.com/",
		TargetURL: "https://example.com/pricing",
	})

	if len(g.Edges) != 3 {
		t.Errorf("expected 3 edges, got %d", len(g.Edges))
	}

	adj := g.AdjacencyFor("https://example.com/")
	if len(adj) != 2 {
		t.Errorf("expected 2 outbound edges from root, got %d", len(adj))
	}

	in := g.InboundFor("https://example.com/pricing")
	if len(in) != 2 {
		t.Errorf("expected 2 inbound edges to pricing, got %d", len(in))
	}

	roots := g.Roots()
	if len(roots) != 1 || roots[0] != "https://example.com/pricing" {
		t.Errorf("expected roots to contain 'https://example.com/pricing', got %v", roots)
	}
}
