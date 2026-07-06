package quality

import (
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func TestPreExportCheckDetectsCorruption(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://vendor.io")

	// Valid candidate.
	good := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "good")
	g.Nodes[good] = &graph.Node{
		ID: good, Type: graph.NodeTypeCandidateCompany, Value: "Good Co", Confidence: 80,
		Properties: map[string]string{"name": "Good Co", "linkedin_url": "https://www.linkedin.com/company/good"},
		CreatedAt:  time.Now(), UpdatedAt: time.Now(),
	}
	// Candidate with no name and a person URL (corruption).
	bad := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "bad")
	g.Nodes[bad] = &graph.Node{
		ID: bad, Type: graph.NodeTypeCandidateCompany, Confidence: 150, // out of range too
		Properties: map[string]string{"linkedin_url": "https://www.linkedin.com/in/someone"},
		CreatedAt:  time.Now(), UpdatedAt: time.Now(),
	}

	vs := PreExportCheck(g)
	if !HasFatal(vs) {
		t.Fatal("expected fatal violations for the corrupt candidate")
	}
	fatal := FatalViolations(vs)
	// Expect: empty name, non-company URL, confidence out of range → 3 fatals on the bad node.
	if len(fatal) < 3 {
		t.Errorf("expected >=3 fatal violations, got %d: %+v", len(fatal), fatal)
	}
}

func TestPreExportCheckCleanGraphPasses(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://vendor.io")
	id := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "acme")
	g.Nodes[id] = &graph.Node{
		ID: id, Type: graph.NodeTypeCandidateCompany, Value: "Acme", Confidence: 80,
		Properties: map[string]string{"name": "Acme", "linkedin_url": "https://www.linkedin.com/company/acme"},
		CreatedAt:  time.Now(), UpdatedAt: time.Now(),
	}
	if HasFatal(PreExportCheck(g)) {
		t.Error("clean graph should have no fatal violations")
	}
}

func TestPreExportCheckNilGraph(t *testing.T) {
	if !HasFatal(PreExportCheck(nil)) {
		t.Error("nil graph should be fatal")
	}
}

func TestCleanSignals(t *testing.T) {
	raw := []string{
		"Hiring AI Engineers",
		"hiring ai engineers", // case-insensitive duplicate
		"[Qualification Score] 40/100",
		"[Decision] LOW_PRIORITY",
		"Startup",           // generic
		"",                  // empty
		"Migrating from Mem0",
		"  Migrating from Mem0  ", // trimmed duplicate
	}
	got := CleanSignals(raw)
	want := []string{"Hiring AI Engineers", "Migrating from Mem0"}
	if len(got) != len(want) {
		t.Fatalf("CleanSignals = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("CleanSignals[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestCleanSignalsWithStats(t *testing.T) {
	raw := []string{"[Decision] X", "Startup", "Real Signal", "real signal", "Another"}
	kept, stats := CleanSignalsWithStats(raw)
	if len(kept) != 2 { // "Real Signal", "Another"
		t.Errorf("kept = %v", kept)
	}
	if stats.DroppedMeta != 1 || stats.DroppedGeneric != 1 || stats.DroppedDup != 1 {
		t.Errorf("stats = %+v", stats)
	}
	if stats.RawTotal != 5 || stats.Kept != 2 {
		t.Errorf("stats totals wrong: %+v", stats)
	}
}
