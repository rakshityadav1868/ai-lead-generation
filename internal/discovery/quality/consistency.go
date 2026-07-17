package quality

import (
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/classifier"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// Severity classifies a consistency violation. Fatal violations mean the graph
// is corrupt and must not be exported to Research; warnings are recorded but do
// not block export.
type Severity string

const (
	SeverityFatal   Severity = "fatal"
	SeverityWarning Severity = "warning"
)

// Violation is a single consistency problem found before graph export.
type Violation struct {
	Severity Severity `json:"severity"`
	NodeID   string   `json:"node_id,omitempty"`
	RelID    string   `json:"rel_id,omitempty"`
	Message  string   `json:"message"`
}

// PreExportCheck validates a discovery graph immediately before export. It
// enforces the invariants Research relies on so Research never has to
// compensate for Discovery corruption (spec §12, §14):
//
//   - every candidate_company node has a non-empty name and a valid company
//     LinkedIn URL, and confidence within [0,100];
//   - every node has a recognized type;
//   - every relationship references existing endpoints and a valid type.
//
// It returns all violations. Fatal violations indicate corruption; callers
// should abort export (fail fast) rather than hand a broken graph downstream.
func PreExportCheck(g *graph.KnowledgeGraph) []Violation {
	var v []Violation
	if g == nil {
		return []Violation{{Severity: SeverityFatal, Message: "graph is nil"}}
	}

	for id, n := range g.Nodes {
		if n == nil {
			v = append(v, Violation{Severity: SeverityFatal, NodeID: id, Message: "nil node in graph"})
			continue
		}
		if !graph.IsValidNodeType(n.Type) {
			v = append(v, Violation{Severity: SeverityFatal, NodeID: id, Message: fmt.Sprintf("invalid node type %q", n.Type)})
		}
		if n.Confidence < 0 || n.Confidence > 100 {
			v = append(v, Violation{Severity: SeverityFatal, NodeID: id, Message: fmt.Sprintf("confidence %d out of range [0,100]", n.Confidence)})
		}
		if n.Type == graph.NodeTypeCandidateCompany {
			v = append(v, checkCandidate(id, n)...)
		}
	}

	for _, rel := range g.Relationships {
		if rel == nil {
			v = append(v, Violation{Severity: SeverityFatal, Message: "nil relationship in graph"})
			continue
		}
		if _, ok := g.Nodes[rel.SourceID]; !ok {
			v = append(v, Violation{Severity: SeverityFatal, RelID: rel.ID, Message: fmt.Sprintf("dangling relationship: missing source %q", rel.SourceID)})
		}
		if _, ok := g.Nodes[rel.TargetID]; !ok {
			v = append(v, Violation{Severity: SeverityFatal, RelID: rel.ID, Message: fmt.Sprintf("dangling relationship: missing target %q", rel.TargetID)})
		}
		if !graph.IsValidRelationType(rel.Type) {
			v = append(v, Violation{Severity: SeverityFatal, RelID: rel.ID, Message: fmt.Sprintf("invalid relationship type %q", rel.Type)})
		}
	}
	return v
}

// checkCandidate validates one candidate_company node's required identity
// fields. A candidate with no name or a non-company URL is corruption - it must
// never reach Research.
func checkCandidate(id string, n *graph.Node) []Violation {
	var v []Violation
	name := strings.TrimSpace(firstProp(n, "name", n.Value))
	if name == "" {
		v = append(v, Violation{Severity: SeverityFatal, NodeID: id, Message: "candidate_company has empty name"})
	}
	url := strings.TrimSpace(n.Properties["linkedin_url"])
	if url == "" {
		v = append(v, Violation{Severity: SeverityFatal, NodeID: id, Message: "candidate_company has empty linkedin_url"})
	} else if kind := classifier.ClassifyURL(url); !classifier.IsCompanyLike(kind) {
		v = append(v, Violation{Severity: SeverityFatal, NodeID: id, Message: fmt.Sprintf("candidate_company URL classifies as %q, not a company", kind)})
	}
	return v
}

func firstProp(n *graph.Node, key, fallback string) string {
	if n.Properties != nil {
		if val := n.Properties[key]; val != "" {
			return val
		}
	}
	return fallback
}

// FatalViolations returns only the fatal violations from a check result.
func FatalViolations(vs []Violation) []Violation {
	var out []Violation
	for _, x := range vs {
		if x.Severity == SeverityFatal {
			out = append(out, x)
		}
	}
	return out
}

// HasFatal reports whether any violation is fatal.
func HasFatal(vs []Violation) bool {
	for _, x := range vs {
		if x.Severity == SeverityFatal {
			return true
		}
	}
	return false
}
