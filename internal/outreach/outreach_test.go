package outreach

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/contacts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

type fakeProvider struct {
	response string
	calls    int
}

func (f *fakeProvider) Complete(_ context.Context, _ llm.CompletionRequest) (*llm.CompletionResponse, error) {
	f.calls++
	return &llm.CompletionResponse{Content: f.response, Usage: llm.TokenUsage{Model: "fake"}}, nil
}

func (f *fakeProvider) IsRetryable(err error) bool {
	return false
}

func approvedReport(id string) research.ResearchReport {
	return research.ResearchReport{
		CompanyID:        id,
		CompanyName:      "Company " + id,
		ExecutiveSummary: "Strong ICP match with active buying signals.",
		Evidence: []research.EvidenceRecord{
			{ID: "ev1", URL: "https://acme.io/careers", Tier: research.Tier1, Snippet: "Hiring a Head of Growth"},
			{ID: "ev2", URL: "https://acme.io/blog", Tier: research.Tier2, Snippet: "Migrating to a new data stack"},
		},
		BuyingSignals: []research.CitedStatement{
			{Statement: "Hiring growth team", EvidenceIDs: []string{"ev1"}},
		},
		Verdict: research.ResearchVerdict{
			CompanyID: id, Verdict: research.VerdictApproved, Confidence: 85,
			ResearchedAt: time.Now().UTC(),
		},
	}
}

func contactFor(companyID, name, role string) contacts.Contact {
	return contacts.Contact{
		ID:        graph.GenerateNodeID(graph.NodeTypeContact, companyID+"_"+name),
		CompanyID: companyID, Name: name, Role: role,
		Influence: contacts.InfluenceDecisionMaker, Confidence: 90,
	}
}

func draftJSON(evidenceIDs ...string) string {
	d := generatedDraft{
		Subject:         "Scaling your growth team",
		EmailBody:       "Saw you're hiring a Head of Growth - worth a chat.",
		LinkedInMessage: "Congrats on the growth hiring - quick question.",
		FollowUps:       []string{"Bumping this", "Last note"},
		EvidenceIDs:     evidenceIDs,
	}
	data, _ := json.Marshal(d)
	return string(data)
}

func TestPlanPairsEnforcesApprovalGuard(t *testing.T) {
	rejected := approvedReport("badco")
	rejected.Verdict.Verdict = research.VerdictRejected

	reports := []research.ResearchReport{approvedReport("acme"), rejected}
	cr := &contacts.Result{Companies: []contacts.CompanyContacts{
		{CompanyID: "acme", Contacts: []contacts.Contact{contactFor("acme", "Jane Doe", "CEO")}},
		{CompanyID: "badco", Contacts: []contacts.Contact{contactFor("badco", "Bob Roe", "CEO")}},
		{CompanyID: "orphan", Contacts: []contacts.Contact{contactFor("orphan", "No Report", "CTO")}},
	}}

	pairs, rejections := PlanPairs(reports, cr, 3)
	if len(pairs) != 1 || pairs[0].Report.CompanyID != "acme" {
		t.Fatalf("only APPROVED companies may reach outreach, got %d pairs", len(pairs))
	}
	if len(rejections) != 2 {
		t.Fatalf("expected 2 plan rejections (non-approved + missing report), got %+v", rejections)
	}
}

func TestPlanPairsCapsContactsPerCompany(t *testing.T) {
	cr := &contacts.Result{Companies: []contacts.CompanyContacts{{
		CompanyID: "acme",
		Contacts: []contacts.Contact{
			contactFor("acme", "A", "CEO"),
			contactFor("acme", "B", "CMO"),
			contactFor("acme", "C", "CRO"),
		},
	}}}
	pairs, _ := PlanPairs([]research.ResearchReport{approvedReport("acme")}, cr, 2)
	if len(pairs) != 2 {
		t.Fatalf("expected 2 pairs (cap), got %d", len(pairs))
	}
}

func TestVerifyDraftStrikesInvalidCitations(t *testing.T) {
	report := approvedReport("acme")

	valid := generatedDraft{EmailBody: "body", EvidenceIDs: []string{"ev1", "fabricated", "ev1"}}
	refs, reason := verifyDraft(&valid, report)
	if reason != "" {
		t.Fatalf("unexpected rejection: %s", reason)
	}
	if len(refs) != 1 || refs[0].EvidenceID != "ev1" {
		t.Fatalf("expected fabricated + duplicate citations struck, got %+v", refs)
	}

	uncited := generatedDraft{EmailBody: "body", EvidenceIDs: []string{"fabricated"}}
	if _, reason := verifyDraft(&uncited, report); reason == "" {
		t.Fatal("draft with zero verifiable citations must be rejected")
	}

	empty := generatedDraft{EvidenceIDs: []string{"ev1"}}
	if _, reason := verifyDraft(&empty, report); reason == "" {
		t.Fatal("empty email body must be rejected")
	}
}

func TestEngineEndToEndAndIdempotency(t *testing.T) {
	provider := &fakeProvider{response: draftJSON("ev1", "ev2")}
	cfg := DefaultConfig(provider)
	cfg.StateDir = t.TempDir()
	cfg.VendorSummary = "We sell a GTM platform."
	cfg.ModelName = "fake"

	engine, err := NewEngine(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}

	cr := &contacts.Result{Companies: []contacts.CompanyContacts{{
		CompanyID: "acme",
		Contacts:  []contacts.Contact{contactFor("acme", "Jane Doe", "CEO")},
	}}}
	pairs, planRejects := PlanPairs([]research.ResearchReport{approvedReport("acme")}, cr, 3)

	result, err := engine.Run(context.Background(), pairs, planRejects)
	if err != nil {
		t.Fatal(err)
	}
	if result.Metrics.DraftsGenerated != 1 || len(result.Drafts) != 1 {
		t.Fatalf("expected 1 draft, got %+v", result.Metrics)
	}
	d := result.Drafts[0]
	if d.Status != StatusPendingApproval {
		t.Errorf("new drafts must be pending_approval, got %s", d.Status)
	}
	if len(d.Evidence) != 2 {
		t.Errorf("expected 2 verified citations, got %d", len(d.Evidence))
	}

	// Second run: draft exists - no new LLM calls (idempotent generation).
	engine2, err := NewEngine(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	result2, err := engine2.Run(context.Background(), pairs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result2.Metrics.AlreadyDrafted != 1 || result2.Metrics.LLMCalls != 0 {
		t.Errorf("expected idempotent skip, got %+v", result2.Metrics)
	}
}

func TestEngineRejectsHallucinatedCitations(t *testing.T) {
	provider := &fakeProvider{response: draftJSON("made-up-id")}
	cfg := DefaultConfig(provider)
	cfg.StateDir = t.TempDir()

	engine, err := NewEngine(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	cr := &contacts.Result{Companies: []contacts.CompanyContacts{{
		CompanyID: "acme",
		Contacts:  []contacts.Contact{contactFor("acme", "Jane Doe", "CEO")},
	}}}
	pairs, _ := PlanPairs([]research.ResearchReport{approvedReport("acme")}, cr, 3)

	result, err := engine.Run(context.Background(), pairs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if result.Metrics.DraftsGenerated != 0 || result.Metrics.DraftsRejected != 1 {
		t.Fatalf("uncited draft must be rejected, got %+v", result.Metrics)
	}
	if len(result.Rejections) != 1 || result.Rejections[0].Reason == "" {
		t.Error("rejection must carry a reason")
	}
}

func TestReviewFlow(t *testing.T) {
	store, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := Draft{
		ID: DraftID("acme", "Jane Doe"), CompanyID: "acme", ContactName: "Jane Doe",
		ColdEmail: ColdEmail{Subject: "s", Body: "b"},
		Status:    StatusPendingApproval, GeneratedAt: time.Now().UTC(),
	}
	if err := store.Put(d); err != nil {
		t.Fatal(err)
	}

	approved, err := store.Review(d.ID, true, "looks good")
	if err != nil {
		t.Fatal(err)
	}
	if approved.Status != StatusApproved || approved.ReviewNote != "looks good" || approved.ReviewedAt.IsZero() {
		t.Errorf("approval audit trail incomplete: %+v", approved)
	}

	// Double review must fail - decisions are final.
	if _, err := store.Review(d.ID, false, "changed my mind"); err == nil {
		t.Error("reviewing an already-reviewed draft must fail")
	}
}

func TestApplyToGraphLinksCompanyContactAndEvidence(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://vendor.io")
	companyNodeID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "acme")
	contactID := graph.GenerateNodeID(graph.NodeTypeContact, "acme_Jane Doe")
	evNodeID := graph.GenerateNodeID(graph.NodeTypeEvidence, "ev1")
	now := time.Now()
	g.AddNode(&graph.Node{ID: companyNodeID, Type: graph.NodeTypeCandidateCompany, Value: "Acme", CreatedAt: now, UpdatedAt: now})
	g.AddNode(&graph.Node{ID: contactID, Type: graph.NodeTypeContact, Value: "Jane Doe", CreatedAt: now, UpdatedAt: now})
	g.AddNode(&graph.Node{ID: evNodeID, Type: graph.NodeTypeEvidence, Value: "https://acme.io/careers", CreatedAt: now, UpdatedAt: now})

	result := &Result{Drafts: []Draft{{
		ID: DraftID("acme", "Jane Doe"), CompanyID: "acme", CompanyName: "Acme",
		ContactID: contactID, ContactName: "Jane Doe",
		ColdEmail: ColdEmail{Subject: "s", Body: "b"},
		Evidence:  []EvidenceRef{{EvidenceID: "ev1", URL: "https://acme.io/careers"}},
		Status:    StatusPendingApproval, GeneratedAt: now,
	}}}

	nodes, rels := ApplyToGraph(g, result, "fake")
	if nodes != 1 || rels != 3 { // GENERATED_OUTREACH + ADDRESSED_TO + SUPPORTED_BY
		t.Fatalf("expected 1 node + 3 rels, got %d/%d", nodes, rels)
	}
}
