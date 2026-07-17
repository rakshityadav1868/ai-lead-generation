package discovery

import (
	"context"
	"errors"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

// ─── classifyError Tests ──────────────────────────────────────────────────────

func TestClassifyError_NilIsRecoverable(t *testing.T) {
	if got := classifyError(nil, ""); got != Recoverable {
		t.Errorf("classifyError(nil) = %v; want Recoverable", got)
	}
}

func TestClassifyError_ContextCanceledIsRecoverable(t *testing.T) {
	if got := classifyError(context.Canceled, ""); got != Recoverable {
		t.Errorf("classifyError(context.Canceled) = %v; want Recoverable", got)
	}
}

func TestClassifyError_ContextDeadlineIsRecoverable(t *testing.T) {
	if got := classifyError(context.DeadlineExceeded, ""); got != Recoverable {
		t.Errorf("classifyError(context.DeadlineExceeded) = %v; want Recoverable", got)
	}
}

func TestClassifyError_RateLimitIsRecoverable(t *testing.T) {
	cases := []string{
		"rate_limited",
		"429 too many requests",
		"403 forbidden",
		"authwall detected",
		"captcha required",
		"err_http_response_code_failure: 1015",
		"channel is closed",
		"connection reset by peer",
		"EOF",
	}
	for _, msg := range cases {
		err := errors.New(msg)
		if got := classifyError(err, ""); got != Recoverable {
			t.Errorf("classifyError(%q) = %v; want Recoverable", msg, got)
		}
	}
}

func TestClassifyError_SafetySchedulerIsRecoverable(t *testing.T) {
	err := errors.New("safety_scheduler: insufficient risk budget remaining")
	if got := classifyError(err, ""); got != Recoverable {
		t.Errorf("classifyError(safety_scheduler budget error) = %v; want Recoverable", got)
	}
}

func TestClassifyError_404IsPermanent(t *testing.T) {
	cases := []string{
		"page not found: 404",
		"profile_not_found",
		"company_deleted",
		"the linkedin page you requested does not exist",
	}
	for _, msg := range cases {
		err := errors.New(msg)
		if got := classifyError(err, ""); got != Permanent {
			t.Errorf("classifyError(%q) = %v; want Permanent", msg, got)
		}
	}
}

func TestClassifyError_PermanentHTMLSignal(t *testing.T) {
	err := errors.New("collection failed")
	html := "<html><body>This LinkedIn page isn't available</body></html>"
	if got := classifyError(err, html); got != Permanent {
		t.Errorf("classifyError with permanent HTML signal = %v; want Permanent", got)
	}
}

func TestClassifyError_UnknownDefaultsToRecoverable(t *testing.T) {
	err := errors.New("some completely unknown error XYZ")
	if got := classifyError(err, ""); got != Recoverable {
		t.Errorf("classifyError(unknown) = %v; want Recoverable (fail-safe default)", got)
	}
}

// ─── isBudgetExhaustion Tests ─────────────────────────────────────────────────

func TestIsBudgetExhaustion_True(t *testing.T) {
	cases := []string{
		"safety_scheduler: action rejected due to insufficient risk budget",
		"safety_scheduler: account health has dropped to critical (30). session stopped",
	}
	for _, msg := range cases {
		if !isBudgetExhaustion(errors.New(msg)) {
			t.Errorf("isBudgetExhaustion(%q) = false; want true", msg)
		}
	}
}

func TestIsBudgetExhaustion_False(t *testing.T) {
	cases := []string{
		"rate_limited",
		"context canceled",
		"channel is closed",
		"",
	}
	for _, msg := range cases {
		var err error
		if msg != "" {
			err = errors.New(msg)
		}
		if isBudgetExhaustion(err) {
			t.Errorf("isBudgetExhaustion(%q) = true; want false", msg)
		}
	}
}

// ─── PruneEmptyCompanyNodes Tests ─────────────────────────────────────────────

func TestPruneEmptyCompanyNodes_RemovesZeroEvidence(t *testing.T) {
	g := graph.NewKnowledgeGraph("test")

	// Company with evidence - should survive
	richNode := &graph.Node{
		ID:          "company_rich",
		Type:        graph.NodeTypeCandidateCompany,
		EvidenceIDs: []string{"ev1", "ev2"},
	}
	g.AddNode(richNode)

	// Company with zero evidence - should be pruned
	emptyNode := &graph.Node{
		ID:          "company_empty",
		Type:        graph.NodeTypeCandidateCompany,
		EvidenceIDs: []string{},
	}
	g.AddNode(emptyNode)

	// Non-company node - must never be pruned
	signalNode := &graph.Node{
		ID:          "signal_1",
		Type:        graph.NodeTypeDiscoverySignal,
		EvidenceIDs: []string{},
	}
	g.AddNode(signalNode)

	pruned := PruneEmptyCompanyNodes(g)

	if pruned != 1 {
		t.Errorf("PruneEmptyCompanyNodes pruned %d; want 1", pruned)
	}
	if _, exists := g.Nodes["company_empty"]; exists {
		t.Error("company_empty should have been pruned but still exists in graph")
	}
	if _, exists := g.Nodes["company_rich"]; !exists {
		t.Error("company_rich should NOT have been pruned")
	}
	if _, exists := g.Nodes["signal_1"]; !exists {
		t.Error("signal_1 (non-company) should NOT have been pruned")
	}
}

func TestPruneEmptyCompanyNodes_NilGraph(t *testing.T) {
	pruned := PruneEmptyCompanyNodes(nil)
	if pruned != 0 {
		t.Errorf("PruneEmptyCompanyNodes(nil) = %d; want 0", pruned)
	}
}

func TestPruneEmptyCompanyNodes_EmptyGraph(t *testing.T) {
	g := graph.NewKnowledgeGraph("test")
	pruned := PruneEmptyCompanyNodes(g)
	if pruned != 0 {
		t.Errorf("PruneEmptyCompanyNodes(empty graph) = %d; want 0", pruned)
	}
}
