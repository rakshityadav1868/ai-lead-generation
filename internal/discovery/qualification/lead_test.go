package qualification

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
)

func newLeadMock() *llm.MockProvider {
	m := llm.NewMockProvider()
	// Company dimension (keyed on the company qualification system prompt).
	m.Responses["You are the Lead Qualification Engine for an AI lead generation platform"] = `{
		"decision": "QUALIFIED", "confidence": 90,
		"buying_signals": ["hiring", "expansion"], "negative_signals": [],
		"reasoning": "Strong fit."
	}`
	// People dimension (keyed on the people-fit system prompt).
	m.Responses["You are the People Fit stage of an AI lead qualification engine"] = `{
		"people_score": 80, "best_contact_name": "Jane Founder",
		"decision_maker_quality": "high", "payment_complexity": "medium",
		"urgency": "high", "expansion": "yes", "hiring": "yes", "funding": "series a",
		"reasoning": "Senior decision makers present.",
		"outreach_context": "Mention their payments expansion.",
		"ai_summary": "Fast-growing payments company with strong technical leadership."
	}`
	return m
}

func leadInput() LeadInput {
	return LeadInput{
		BusinessDescription: "We sell payment infra tooling.",
		ICP:                 types.CustomerUnderstanding{Geographies: "US"},
		Company: CompanySummary{
			Name:        "Acme",
			Website:     "acme.com",
			Description: "Acme builds payment orchestration infrastructure for fintechs.",
			Industry:    "Payments Infrastructure",
		},
		People: []people.PersonView{
			{Name: "Jane Founder", Title: "CEO", Confidence: 85},
			{Name: "Bob Eng", Title: "Engineer", Confidence: 50},
		},
	}
}

func TestEvaluateLead_CompositeScoreAndBestContact(t *testing.T) {
	engine := New(newLeadMock())

	res, err := engine.EvaluateLead(context.Background(), leadInput())
	if err != nil {
		t.Fatalf("EvaluateLead error: %v", err)
	}
	if res.Company == nil || res.Company.Decision != Qualified {
		t.Fatalf("expected QUALIFIED company, got %+v", res.Company)
	}
	// QUALIFIED baseline 75 + 2 buying signals *3 = 81.
	if res.CompanyScore != 81 {
		t.Errorf("expected company score 81, got %d", res.CompanyScore)
	}
	if res.PeopleScore != 80 {
		t.Errorf("expected people score 80, got %d", res.PeopleScore)
	}
	// Overall = (81*6 + 80*4)/10 = 80.
	if res.OverallScore != 80 {
		t.Errorf("expected overall 80, got %d", res.OverallScore)
	}
	if res.BestContact == nil || res.BestContact.Name != "Jane Founder" {
		t.Errorf("expected best contact Jane Founder, got %+v", res.BestContact)
	}
	if res.AISummary == "" || res.OutreachContext == "" {
		t.Errorf("expected AI summary + outreach context, got %q / %q", res.AISummary, res.OutreachContext)
	}
}

func TestEvaluateLead_RejectSkipsPeopleScoring(t *testing.T) {
	m := llm.NewMockProvider()
	// Company rejected with a real negative signal (so reconcile keeps REJECT).
	m.Responses["You are the Lead Qualification Engine for an AI lead generation platform"] = `{
		"decision": "REJECT", "confidence": 80,
		"buying_signals": [], "negative_signals": ["captcha page"],
		"reasoning": "Junk page."
	}`
	// If people scoring were (wrongly) called, this would flip the score.
	m.Responses["You are the People Fit stage of an AI lead qualification engine"] = `{"people_score": 99}`

	res, err := New(m).EvaluateLead(context.Background(), leadInput())
	if err != nil {
		t.Fatalf("EvaluateLead error: %v", err)
	}
	if res.Company.Decision != Reject {
		t.Fatalf("expected REJECT, got %q", res.Company.Decision)
	}
	if res.PeopleScore != 0 {
		t.Errorf("expected people scoring skipped for rejected company, got %d", res.PeopleScore)
	}
	if res.BestContact != nil {
		t.Errorf("expected no best contact for rejected company, got %+v", res.BestContact)
	}
	// Overall falls back to the company score.
	if res.OverallScore != res.CompanyScore {
		t.Errorf("expected overall == company score for reject, got %d vs %d", res.OverallScore, res.CompanyScore)
	}
}

func TestScorePeople_DegradesWithoutProvider(t *testing.T) {
	// Nil provider → deterministic people fallback, no crash.
	engine := New(nil)
	res := engine.ScoreLead(context.Background(),
		&QualificationResult{Decision: Qualified, QualificationScore: 75}, leadInput())
	if res.PeopleScore == 0 {
		t.Errorf("expected deterministic people score fallback, got 0")
	}
	if res.BestContact == nil || res.BestContact.Name != "Jane Founder" {
		t.Errorf("expected fallback best contact = highest-confidence person, got %+v", res.BestContact)
	}
}
