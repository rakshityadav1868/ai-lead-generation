package types

// LinkEdge represents a single directed edge in the website's internal link
// graph. Each edge connects a source page to a target page, and records the
// anchor text and evidence anchor so downstream modules can understand the
// context in which the link appeared.
type LinkEdge struct {
	// SourceURL is the normalized URL of the page containing the link.
	SourceURL string `json:"source_url"`
	// TargetURL is the normalized URL of the link destination.
	TargetURL string `json:"target_url"`
	// AnchorText is the visible text of the link.
	AnchorText string `json:"anchor_text,omitempty"`
	// LinkContext records where on the source page this link appeared.
	// This enables the Business Understanding Engine to understand site structure:
	// e.g., a link in the pricing section body carries more signal than a footer link.
	LinkContext EvidenceAnchor `json:"link_context"`
}

// LinkGraph is an in-memory representation of the website's internal link
// structure, built up as pages are crawled. It is serialized to JSONB in
// PostgreSQL after the crawl completes.
type LinkGraph struct {
	// Edges contains all directed link edges discovered during the crawl.
	Edges []LinkEdge `json:"edges"`
}

// AdjacencyFor returns all outbound edges from the given source URL.
func (g *LinkGraph) AdjacencyFor(sourceURL string) []LinkEdge {
	var result []LinkEdge
	for _, e := range g.Edges {
		if e.SourceURL == sourceURL {
			result = append(result, e)
		}
	}
	return result
}

// InboundFor returns all edges pointing to the given target URL.
func (g *LinkGraph) InboundFor(targetURL string) []LinkEdge {
	var result []LinkEdge
	for _, e := range g.Edges {
		if e.TargetURL == targetURL {
			result = append(result, e)
		}
	}
	return result
}

// AddEdge appends a new directed edge to the graph, avoiding exact duplicates.
func (g *LinkGraph) AddEdge(edge LinkEdge) {
	for _, existing := range g.Edges {
		if existing.SourceURL == edge.SourceURL &&
			existing.TargetURL == edge.TargetURL &&
			existing.AnchorText == edge.AnchorText {
			return
		}
	}
	g.Edges = append(g.Edges, edge)
}

// Roots returns URLs that appear as targets but never as sources - these are
// typically top-level navigation pages not reachable from other crawled pages.
func (g *LinkGraph) Roots() []string {
	sources := make(map[string]struct{}, len(g.Edges))
	targets := make(map[string]struct{}, len(g.Edges))
	for _, e := range g.Edges {
		sources[e.SourceURL] = struct{}{}
		targets[e.TargetURL] = struct{}{}
	}
	var roots []string
	for t := range targets {
		if _, isSource := sources[t]; !isSource {
			roots = append(roots, t)
		}
	}
	return roots
}
