package builder

import (
	"fmt"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// Validator checks structural validation rules of the KnowledgeGraph.
type Validator struct{}

// NewValidator creates a graph Validator.
func NewValidator() *Validator {
	return &Validator{}
}

// Validate running rules over KnowledgeGraph:
// - REQUIRED: graph must contain at least one company node.
// - REQUIRED: relationship endpoints must exist.
// - WARNING: graph contains no product nodes.
// - WARNING: node has no evidence.
// - WARNING: node is orphaned (no relationships).
func (v *Validator) Validate(g *graph.KnowledgeGraph) []graph.ValidationError {
	if g == nil {
		return []graph.ValidationError{{Severity: "error", Message: "graph is nil"}}
	}
	return g.Validate()
}

// FormatValidationErrors turns a slice of validation errors into a human-readable string.
func FormatValidationErrors(errs []graph.ValidationError) string {
	if len(errs) == 0 {
		return "Graph is valid."
	}
	var res []string
	for _, e := range errs {
		prefix := "[" + e.Severity + "]"
		var details string
		if e.NodeID != "" {
			details = " (Node: " + e.NodeID + ")"
		} else if e.RelationshipID != "" {
			details = " (Rel: " + e.RelationshipID + ")"
		}
		res = append(res, fmt.Sprintf("%s %s%s", prefix, e.Message, details))
	}
	return stringsJoin(res, "\n")
}

func stringsJoin(elems []string, sep string) string {
	if len(elems) == 0 {
		return ""
	}
	n := len(sep) * (len(elems) - 1)
	for i := 0; i < len(elems); i++ {
		n += len(elems[i])
	}

	var b []byte
	if cap(b) < n {
		b = make([]byte, 0, n)
	}
	b = append(b, elems[0]...)
	for _, s := range elems[1:] {
		b = append(b, sep...)
		b = append(b, s...)
	}
	return string(b)
}
