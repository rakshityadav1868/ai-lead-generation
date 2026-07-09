package discovery

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// TestStreamBatcher_EmitsFullBatchesAndFlushesRemainder verifies the core
// batch-boundary contract of the streaming producer: candidates are emitted in
// groups of the configured size, and any leftover is flushed as a final,
// smaller batch.
func TestStreamBatcher_EmitsFullBatchesAndFlushesRemainder(t *testing.T) {
	var got []DiscoveryBatch
	b := newStreamBatcher(10, func(batch DiscoveryBatch) bool {
		got = append(got, batch)
		return true
	})

	// 23 candidates -> two full batches of 10, then a flush of 3.
	for i := 0; i < 23; i++ {
		if !b.add(DiscoveryCandidate{PlannerQuery: "q"}) {
			t.Fatalf("add returned false unexpectedly at %d", i)
		}
	}
	// Before flush: only the two full batches have been emitted.
	if len(got) != 2 {
		t.Fatalf("expected 2 full batches before flush, got %d", len(got))
	}
	b.flush()

	if len(got) != 3 {
		t.Fatalf("expected 3 batches after flush, got %d", len(got))
	}
	if n := len(got[0].Candidates); n != 10 {
		t.Errorf("batch 0: expected 10 candidates, got %d", n)
	}
	if n := len(got[1].Candidates); n != 10 {
		t.Errorf("batch 1: expected 10 candidates, got %d", n)
	}
	if n := len(got[2].Candidates); n != 3 {
		t.Errorf("batch 2 (remainder): expected 3 candidates, got %d", n)
	}
	// Batch IDs are stable and sequential.
	for i, want := range []string{"batch-1", "batch-2", "batch-3"} {
		if got[i].BatchID != want {
			t.Errorf("batch %d: expected ID %q, got %q", i, want, got[i].BatchID)
		}
	}
}

// TestStreamBatcher_EmptyFlushIsNoop ensures flushing with nothing buffered does
// not emit an empty batch.
func TestStreamBatcher_EmptyFlushIsNoop(t *testing.T) {
	emitted := 0
	b := newStreamBatcher(5, func(DiscoveryBatch) bool { emitted++; return true })
	b.flush()
	if emitted != 0 {
		t.Fatalf("expected no batches from an empty flush, got %d", emitted)
	}
}

// TestStreamBatcher_CancelStopsStreaming verifies a cancelling sink halts the
// batcher (add returns false so the producer can bail out).
func TestStreamBatcher_CancelStopsStreaming(t *testing.T) {
	b := newStreamBatcher(2, func(DiscoveryBatch) bool { return false })
	_ = b.add(DiscoveryCandidate{})
	if b.add(DiscoveryCandidate{}) {
		t.Fatal("expected add to return false when the sink cancels")
	}
}

// TestPipelineConfig_BatchSizeDefault checks the default is applied for unset or
// non-positive sizes and honoured otherwise.
func TestPipelineConfig_BatchSizeDefault(t *testing.T) {
	if got := (PipelineConfig{}).batchSize(); got != DefaultDiscoveryBatchSize {
		t.Errorf("zero value: expected default %d, got %d", DefaultDiscoveryBatchSize, got)
	}
	if got := (PipelineConfig{DiscoveryBatchSize: -3}).batchSize(); got != DefaultDiscoveryBatchSize {
		t.Errorf("negative: expected default %d, got %d", DefaultDiscoveryBatchSize, got)
	}
	if got := (PipelineConfig{DiscoveryBatchSize: 25}).batchSize(); got != 25 {
		t.Errorf("explicit: expected 25, got %d", got)
	}
}

// TestPersistCandidate_BuildsCompanyNode verifies the extracted persistence
// helper writes a candidate-company node with the expected schema into the graph.
func TestPersistCandidate_BuildsCompanyNode(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://example.com")
	c := &merge.CandidateCompany{
		Name:                 "Acme AI",
		LinkedInURL:          "https://www.linkedin.com/company/acme-ai",
		Website:              "https://acme.ai",
		Industry:             "Software",
		EmployeeCount:        "51-200",
		Headquarters:         "San Francisco, CA",
		Description:          "Builds AI memory infra.",
		Signals:              []string{"hiring"},
		ExtractionConfidence: 88,
	}

	PersistCandidate(g, c)

	id := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, c.LinkedInURL)
	node := g.GetNode(id)
	if node == nil {
		t.Fatalf("expected candidate node %q to exist", id)
	}
	if node.Type != graph.NodeTypeCandidateCompany {
		t.Errorf("expected type %q, got %q", graph.NodeTypeCandidateCompany, node.Type)
	}
	if node.Properties["name"] != "Acme AI" {
		t.Errorf("expected name Acme AI, got %q", node.Properties["name"])
	}
	if node.Properties["employee_count"] != "51-200" {
		t.Errorf("expected employee_count 51-200, got %q", node.Properties["employee_count"])
	}
	if node.Properties["coverage_industry"] != "Resolved" {
		t.Errorf("expected coverage_industry Resolved, got %q", node.Properties["coverage_industry"])
	}
	// A buying signal should have produced a discovery-signal node.
	sigID := graph.GenerateNodeID(graph.NodeTypeDiscoverySignal, "hiring")
	if g.GetNode(sigID) == nil {
		t.Errorf("expected discovery-signal node for 'hiring' to exist")
	}
}
