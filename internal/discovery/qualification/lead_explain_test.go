package qualification

import (
	"context"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
)

// §5 - AI qualification never returns only a number: a qualified lead carries a
// full structured explanation combining deterministic signals + LLM reasoning.
func TestExplanation_PopulatedForQualifiedLead(t *testing.T) {
	res, err := New(newLeadMock()).EvaluateLead(context.Background(), leadInput())
	if err != nil {
		t.Fatalf("EvaluateLead error: %v", err)
	}
	ex := res.Explanation
	if ex == nil {
		t.Fatal("expected non-nil explanation")
	}
	if ex.OverallScore != res.OverallScore || ex.CompanyScore != res.CompanyScore || ex.PeopleScore != res.PeopleScore {
		t.Errorf("explanation scores must mirror the result: %+v", ex)
	}
	if strings.TrimSpace(ex.WhyCompanyQualifies) == "" {
		t.Error("expected why_company_qualifies")
	}
	if strings.TrimSpace(ex.WhyPersonSelected) == "" {
		t.Error("expected why_person_selected (LLM or deterministic fallback)")
	}
	if ex.BestContact != "Jane Founder" {
		t.Errorf("expected best contact Jane Founder, got %q", ex.BestContact)
	}
	// Company buying signals (hiring, expansion) must surface deterministically.
	joined := strings.ToLower(strings.Join(ex.BuyingSignals, ","))
	if !strings.Contains(joined, "hiring") || !strings.Contains(joined, "expansion") {
		t.Errorf("expected company buying signals in explanation, got %v", ex.BuyingSignals)
	}
	if strings.TrimSpace(ex.SuggestedOutreachAngle) == "" {
		t.Error("expected a suggested outreach angle")
	}
}

// §5 - even a rejected lead gets a structured explanation (risk factors, missing
// info), never just a number, and people scoring is skipped.
func TestExplanation_PopulatedForRejectedLead(t *testing.T) {
	m := llm.NewMockProvider()
	m.Responses["You are the Lead Qualification Engine for an AI lead generation platform"] = `{
		"decision": "REJECT", "confidence": 80,
		"buying_signals": [], "negative_signals": ["captcha page"],
		"reasoning": "Junk page."
	}`

	res, err := New(m).EvaluateLead(context.Background(), leadInput())
	if err != nil {
		t.Fatalf("EvaluateLead error: %v", err)
	}
	if res.Explanation == nil {
		t.Fatal("expected explanation even for rejected lead")
	}
	if res.PeopleScore != 0 {
		t.Errorf("people scoring should be skipped for reject, got %d", res.PeopleScore)
	}
	joined := strings.ToLower(strings.Join(res.Explanation.RiskFactors, ","))
	if !strings.Contains(joined, "captcha") {
		t.Errorf("expected negative signal in risk factors, got %v", res.Explanation.RiskFactors)
	}
}
