package qualify

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// approvedReport builds a strong APPROVED report for scoring tests.
func approvedReport(id string, confidence int) research.ResearchReport {
	return research.ResearchReport{
		CompanyID:   id,
		CompanyName: "Company " + id,
		ICPMatch: map[research.Dimension]research.DimensionAssessment{
			research.DimIndustry:   {Assessment: "aligned"},
			research.DimScale:      {Assessment: "aligned"},
			research.DimTechnology: {Assessment: "aligned"},
			research.DimGeography:  {Assessment: "unknown"},
		},
		Evidence: []research.EvidenceRecord{
			{ID: "ev1", Tier: research.Tier1},
			{ID: "ev2", Tier: research.Tier1},
			{ID: "ev3", Tier: research.Tier2},
			{ID: "ev4", Tier: research.Tier2},
		},
		BuyingSignals: []research.CitedStatement{
			{Statement: "hiring growth team", EvidenceIDs: []string{"ev1"}},
			{Statement: "migrating stack", EvidenceIDs: []string{"ev2"}},
		},
		Coverage: map[research.Dimension]float64{
			research.DimIndustry: 1.0,
			research.DimScale:    0.8,
		},
		Verdict: research.ResearchVerdict{
			CompanyID:    id,
			Verdict:      research.VerdictApproved,
			Confidence:   confidence,
			ICPHash:      "hash123",
			ResearchedAt: time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC),
		},
	}
}

func TestRunRanksApprovedOnly(t *testing.T) {
	reports := []research.ResearchReport{
		approvedReport("alpha", 80),
		{
			CompanyID:   "rejected-co",
			CompanyName: "Rejected Co",
			Verdict:     research.ResearchVerdict{Verdict: research.VerdictRejected},
		},
		{
			CompanyID:   "thin-co",
			CompanyName: "Thin Co",
			Coverage:    map[research.Dimension]float64{research.DimPain: 0.2},
			Verdict: research.ResearchVerdict{
				Verdict:   research.VerdictInsufficient,
				DecidedBy: "coverage_gate",
			},
		},
		{
			CompanyID: "crashed-co",
			Verdict:   research.ResearchVerdict{Verdict: research.VerdictErrored},
		},
	}

	result := Run(DefaultConfig(), reports)

	if result.Metrics.Opportunities != 1 {
		t.Fatalf("expected 1 opportunity, got %d", result.Metrics.Opportunities)
	}
	if result.Metrics.Rejected != 1 || result.Metrics.Insufficient != 1 || result.Metrics.Errored != 1 {
		t.Fatalf("verdict counts wrong: %+v", result.Metrics)
	}
	if len(result.ReResearch) != 1 {
		t.Fatalf("expected 1 re-research item, got %d", len(result.ReResearch))
	}
	item := result.ReResearch[0]
	if item.NextAction != ActionReResearch {
		t.Errorf("re-research next action = %s", item.NextAction)
	}
	if len(item.Gaps) != 1 || item.Gaps[0] != research.DimPain {
		t.Errorf("expected pain coverage gap, got %v", item.Gaps)
	}
}

func TestScoringDeterministicAndOrdered(t *testing.T) {
	strong := approvedReport("strong", 90)
	weak := approvedReport("weak", 40)
	weak.BuyingSignals = nil
	weak.Evidence = []research.EvidenceRecord{{ID: "e", Tier: research.Tier3}}
	weak.ICPMatch = map[research.Dimension]research.DimensionAssessment{
		research.DimIndustry: {Assessment: "unknown"},
	}

	r1 := Run(DefaultConfig(), []research.ResearchReport{weak, strong})
	r2 := Run(DefaultConfig(), []research.ResearchReport{strong, weak})

	if len(r1.Opportunities) != 2 || len(r2.Opportunities) != 2 {
		t.Fatalf("expected 2 opportunities in both runs")
	}
	// Same ranking regardless of input order.
	for i := range r1.Opportunities {
		if r1.Opportunities[i].CompanyID != r2.Opportunities[i].CompanyID {
			t.Fatalf("ranking not deterministic: %v vs %v", r1.Opportunities[i].CompanyID, r2.Opportunities[i].CompanyID)
		}
		if r1.Opportunities[i].Priority != r2.Opportunities[i].Priority {
			t.Fatalf("score not deterministic")
		}
	}
	if r1.Opportunities[0].CompanyID != "strong" {
		t.Errorf("strong company should rank first, got %s", r1.Opportunities[0].CompanyID)
	}
	if r1.Opportunities[0].Priority <= r1.Opportunities[1].Priority {
		t.Errorf("strong score %d should exceed weak score %d",
			r1.Opportunities[0].Priority, r1.Opportunities[1].Priority)
	}
}

func TestTierAndNextAction(t *testing.T) {
	cfg := DefaultConfig()

	strong := buildOpportunity(cfg, approvedReport("strong", 95))
	if strong.Tier == TierP3 {
		t.Errorf("strong report should not be P3 (score %d)", strong.Priority)
	}
	if strong.NextAction != ActionContactDiscovery {
		t.Errorf("P1/P2 next action = %s, want contact_discovery", strong.NextAction)
	}

	weak := approvedReport("weak", 10)
	weak.BuyingSignals = nil
	weak.Evidence = nil
	weak.ICPMatch = map[research.Dimension]research.DimensionAssessment{
		research.DimIndustry: {Assessment: "unknown"},
	}
	weak.Coverage = nil
	weakOpp := buildOpportunity(cfg, weak)
	if weakOpp.Tier != TierP3 {
		t.Errorf("weak approval should be P3, got %s (score %d)", weakOpp.Tier, weakOpp.Priority)
	}
	if weakOpp.NextAction != ActionHumanReview {
		t.Errorf("P3 next action = %s, want human_review", weakOpp.NextAction)
	}
}

func TestSubScores(t *testing.T) {
	// ICP fit counts only aligned.
	fit := icpFit(map[research.Dimension]research.DimensionAssessment{
		research.DimIndustry: {Assessment: "aligned"},
		research.DimScale:    {Assessment: "misaligned"},
		research.DimPain:     {Assessment: "unknown"},
	})
	if fit < 0.33 || fit > 0.34 {
		t.Errorf("icpFit = %f, want 1/3", fit)
	}

	// Evidence quality: zero evidence is zero.
	if evidenceQuality(nil) != 0 {
		t.Error("no evidence should score 0")
	}
	// One tier-1 record is damped by volume saturation (1/4 of full credit).
	single := evidenceQuality([]research.EvidenceRecord{{Tier: research.Tier1}})
	if single != 0.25 {
		t.Errorf("single tier-1 record = %f, want 0.25", single)
	}

	// Buying intent saturates at 3 and negative signals deduct.
	if buyingIntent(3, 0) != 1.0 {
		t.Errorf("3 buying signals should saturate at 1.0")
	}
	if buyingIntent(3, 2) != 0.75 {
		t.Errorf("2 negative signals should deduct 0.25, got %f", buyingIntent(3, 2))
	}
	if buyingIntent(0, 5) != 0 {
		t.Errorf("intent should clamp at 0")
	}
}

func TestLoadReportsKeepsLatestPerCompany(t *testing.T) {
	dir := t.TempDir()

	older := approvedReport("dup", 50)
	older.Verdict.ResearchedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	newer := approvedReport("dup", 90)
	newer.Verdict.ResearchedAt = time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	for name, r := range map[string]research.ResearchReport{"a.json": older, "b.json": newer} {
		data, _ := json.Marshal(r)
		if err := os.WriteFile(filepath.Join(dir, name), data, 0644); err != nil {
			t.Fatal(err)
		}
	}
	// A malformed file must be skipped, not fail the run.
	_ = os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{not json"), 0644)

	reports, err := LoadReports(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reports) != 1 {
		t.Fatalf("expected 1 deduped report, got %d", len(reports))
	}
	if reports[0].Verdict.Confidence != 90 {
		t.Errorf("expected the newer report (confidence 90), got %d", reports[0].Verdict.Confidence)
	}
}

func TestApplyToGraph(t *testing.T) {
	g := graph.NewKnowledgeGraph("https://example.com")
	// Candidate node in the same identity space the research engine uses.
	candidateID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "alpha")
	g.AddNode(&graph.Node{
		ID:            candidateID,
		Type:          graph.NodeTypeCandidateCompany,
		Value:         "Company alpha",
		CanonicalName: "Company alpha",
		CreatedAt:     time.Now(),
		UpdatedAt:     time.Now(),
	})

	result := Run(DefaultConfig(), []research.ResearchReport{approvedReport("alpha", 80)})
	nodes, rels := ApplyToGraph(g, result)

	if nodes != 1 || rels != 1 {
		t.Fatalf("expected 1 node + 1 rel, got %d/%d", nodes, rels)
	}
	oppID := graph.GenerateNodeID(graph.NodeTypeOpportunity, "alpha")
	oppNode := g.GetNode(oppID)
	if oppNode == nil {
		t.Fatal("opportunity node missing from graph")
	}
	if oppNode.Properties["tier"] == "" || oppNode.Properties["next_action"] == "" {
		t.Errorf("opportunity node missing explainability properties: %v", oppNode.Properties)
	}
	found := false
	for _, rel := range g.GetRelationshipsFrom(candidateID) {
		if rel.Type == graph.RelTypeHasOpportunity && rel.TargetID == oppID {
			found = true
		}
	}
	if !found {
		t.Error("HAS_OPPORTUNITY relationship missing")
	}
}

func TestSaveWritesArtifact(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out", "opportunities.json")
	result := Run(DefaultConfig(), []research.ResearchReport{approvedReport("alpha", 80)})
	if err := Save(path, result); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var loaded Result
	if err := json.Unmarshal(data, &loaded); err != nil {
		t.Fatal(err)
	}
	if len(loaded.Opportunities) != 1 {
		t.Errorf("round-trip lost opportunities")
	}
}

type mockLLMProvider struct {
	completeFunc func(ctx context.Context, req llm.CompletionRequest) (*llm.CompletionResponse, error)
}

func (m *mockLLMProvider) Complete(ctx context.Context, req llm.CompletionRequest) (*llm.CompletionResponse, error) {
	if m.completeFunc != nil {
		return m.completeFunc(ctx, req)
	}
	return &llm.CompletionResponse{Content: `{}`}, nil
}

func (m *mockLLMProvider) IsRetryable(err error) bool {
	return false
}

func TestRunQualificationGoSideChecks(t *testing.T) {
	ctx := context.Background()
	provider := &mockLLMProvider{
		completeFunc: func(ctx context.Context, req llm.CompletionRequest) (*llm.CompletionResponse, error) {
			// If it hits LLM, it passes
			return &llm.CompletionResponse{
				Content: `{"decision":"QUALIFIED","confidence":80,"reason":"Matches ICP"}`,
			}, nil
		},
	}
	engine := NewQualificationEngine(provider)

	// Test 1: Excluded company rejection
	g := graph.NewKnowledgeGraph("test")
	candidateID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "excluded-co")
	g.AddNode(&graph.Node{
		ID:            candidateID,
		Type:          graph.NodeTypeCandidateCompany,
		CanonicalName: "Excluded Inc",
		Value:         "Excluded Inc",
		Properties:    map[string]string{},
	})

	strategy := &ltypes.PlannerStrategy{
		QualificationRules: ltypes.QualificationRules{
			ExcludedCompanies: []string{"Excluded Inc"},
		},
	}

	res, err := engine.RunQualification(ctx, g, strategy)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Opportunities) != 1 {
		t.Fatalf("expected 1 opportunity, got %d", len(res.Opportunities))
	}
	opp := res.Opportunities[0]
	if opp.Tier != TierP3 || opp.CompanyName != "Excluded Inc" {
		t.Errorf("expected P3 rejected opportunity, got tier %s", opp.Tier)
	}
	if len(opp.Reasoning) == 0 || opp.Priority != 5 {
		t.Errorf("expected reject priority score 5 and reason, got score %d, reasons: %v", opp.Priority, opp.Reasoning)
	}

	// Test 2: Competitor rejection
	g2 := graph.NewKnowledgeGraph("test")
	candidateID2 := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "competitor-co")
	g2.AddNode(&graph.Node{
		ID:            candidateID2,
		Type:          graph.NodeTypeCandidateCompany,
		CanonicalName: "Spreedly",
		Value:         "Spreedly",
		Properties:    map[string]string{},
	})

	strategy2 := &ltypes.PlannerStrategy{
		QualificationRules: ltypes.QualificationRules{
			Competitors: []string{"Spreedly", "Gr4vy"},
		},
	}

	res2, err := engine.RunQualification(ctx, g2, strategy2)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Opportunities[0].Priority != 5 || res2.Opportunities[0].CompanyName != "Spreedly" {
		t.Errorf("expected competitor Spreedly to be rejected immediately with score 5")
	}

	// Test 3: MustHaveSignals rejection
	g3 := graph.NewKnowledgeGraph("test")
	candidateID3 := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "signalless-co")
	g3.AddNode(&graph.Node{
		ID:            candidateID3,
		Type:          graph.NodeTypeCandidateCompany,
		CanonicalName: "Company X",
		Value:         "Company X",
		Properties: map[string]string{
			"description": "Just a standard company with no special signals.",
		},
	})

	strategy3 := &ltypes.PlannerStrategy{
		QualificationRules: ltypes.QualificationRules{
			MustHaveSignals: []string{"hiring growth"},
		},
	}

	res3, err := engine.RunQualification(ctx, g3, strategy3)
	if err != nil {
		t.Fatal(err)
	}
	if res3.Opportunities[0].Priority != 5 {
		t.Errorf("expected company with missing required signal to be rejected, got priority %d", res3.Opportunities[0].Priority)
	}

	// Test 4: MustNotHaveSignals rejection
	g4 := graph.NewKnowledgeGraph("test")
	candidateID4 := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "forbidden-signal-co")
	g4.AddNode(&graph.Node{
		ID:            candidateID4,
		Type:          graph.NodeTypeCandidateCompany,
		CanonicalName: "Company Y",
		Value:         "Company Y",
		Properties: map[string]string{
			"description": "We are outsourcing our customer support.",
		},
	})

	strategy4 := &ltypes.PlannerStrategy{
		QualificationRules: ltypes.QualificationRules{
			MustNotHaveSignals: []string{"outsourcing"},
		},
	}

	res4, err := engine.RunQualification(ctx, g4, strategy4)
	if err != nil {
		t.Fatal(err)
	}
	if res4.Opportunities[0].Priority != 5 {
		t.Errorf("expected company with forbidden signal to be rejected immediately, got priority %d", res4.Opportunities[0].Priority)
	}

	// Test 5: Allow pass
	g5 := graph.NewKnowledgeGraph("test")
	candidateID5 := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, "good-co")
	g5.AddNode(&graph.Node{
		ID:            candidateID5,
		Type:          graph.NodeTypeCandidateCompany,
		CanonicalName: "Company Z",
		Value:         "Company Z",
		Properties: map[string]string{
			"description": "We are hiring a new developer.",
		},
	})

	strategy5 := &ltypes.PlannerStrategy{
		QualificationRules: ltypes.QualificationRules{
			MustHaveSignals: []string{"hiring"},
		},
	}

	res5, err := engine.RunQualification(ctx, g5, strategy5)
	if err != nil {
		t.Fatal(err)
	}
	if res5.Opportunities[0].Priority <= 10 {
		t.Errorf("expected company to pass deterministic check and be evaluated by LLM, got priority %d", res5.Opportunities[0].Priority)
	}
}
