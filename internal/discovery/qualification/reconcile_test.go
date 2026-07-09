package qualification

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

// A REJECT with no disqualifying signals but a website present must be
// downgraded to NEEDS_ENRICHMENT — never rejected solely for thin metadata.
func TestReconcileDowngradesDataPoorReject(t *testing.T) {
	mock := llm.NewMockProvider()
	mock.Responses["You are the Lead Qualification Engine for an AI lead generation platform"] = `{
		"decision": "REJECT",
		"confidence": 40,
		"buying_signals": [],
		"negative_signals": [],
		"reasoning": "Not enough information about the company.",
		"needs_human_review": true
	}`

	engine := New(mock)
	result, err := engine.EvaluateCompany(context.Background(), QualificationInput{
		Company: CompanySummary{Name: "Acme", Website: "https://acme.io"}, // website present, metadata thin
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Decision != NeedsEnrichment {
		t.Fatalf("expected NEEDS_ENRICHMENT, got %q", result.Decision)
	}
	if result.QualificationScore < 45 {
		t.Errorf("NEEDS_ENRICHMENT score should be >=45, got %d", result.QualificationScore)
	}
	if len(result.MissingDimensions) == 0 {
		t.Error("expected missing dimensions to be populated")
	}
}

// A REJECT with real negative signals is a genuine disqualification and stays
// REJECT even if metadata is thin.
func TestReconcileKeepsDisqualifiedReject(t *testing.T) {
	mock := llm.NewMockProvider()
	mock.Responses["You are the Lead Qualification Engine for an AI lead generation platform"] = `{
		"decision": "REJECT",
		"confidence": 80,
		"buying_signals": [],
		"negative_signals": ["Wrong industry", "Competitor product"],
		"reasoning": "Active disqualifiers present.",
		"needs_human_review": false
	}`

	engine := New(mock)
	result, err := engine.EvaluateCompany(context.Background(), QualificationInput{
		// Has substance (a description the LLM can actually judge), so it reaches
		// the LLM rather than the empty-company NEEDS_ENRICHMENT gate. The LLM
		// flags real disqualifiers, so reconcile keeps the REJECT.
		Company: CompanySummary{
			Name:        "Rival",
			Website:     "https://rival.com",
			Description: "Rival sells a directly competing payments product.",
			Industry:    "Payments",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Decision != Reject {
		t.Errorf("disqualified company must stay REJECT, got %q", result.Decision)
	}
}

// A REJECT with no website has no enrichment handle, so it cannot be
// downgraded — it stays REJECT.
func TestReconcileNoWebsiteStaysReject(t *testing.T) {
	mock := llm.NewMockProvider()
	mock.Responses["You are the Lead Qualification Engine for an AI lead generation platform"] = `{
		"decision": "REJECT",
		"confidence": 30,
		"buying_signals": [],
		"negative_signals": [],
		"reasoning": "No data.",
		"needs_human_review": true
	}`

	engine := New(mock)
	result, err := engine.EvaluateCompany(context.Background(), QualificationInput{
		Company: CompanySummary{Name: "Ghost"}, // no website
		ICP:     types.CustomerUnderstanding{},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Decision != Reject {
		t.Errorf("no-website reject must stay REJECT, got %q", result.Decision)
	}
}

func TestMissingDimensions(t *testing.T) {
	full := CompanySummary{Industry: "SaaS", Employees: "51-200", Website: "x", Location: "SF", Description: "d"}
	if m := missingDimensions(full); len(m) != 0 {
		t.Errorf("full summary should have no missing dimensions, got %v", m)
	}
	empty := missingDimensions(CompanySummary{})
	if len(empty) != 5 {
		t.Errorf("empty summary should list all 5 missing dimensions, got %v", empty)
	}
}
