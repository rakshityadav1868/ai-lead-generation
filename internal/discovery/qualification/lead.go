package qualification

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
)

// This file implements Phase 5 — the AI Qualification stage that scores a
// company together with its discovered people, picks the best contact, and
// produces outreach context. It reuses EvaluateCompany for the company
// dimension and adds ONE budget-capped LLM call for the people dimension.

// LeadInput is the AI Qualification stage's input: a company (with discovery
// evidence) plus the deterministically-enriched people found for it.
type LeadInput struct {
	BusinessDescription string                      `json:"business_description"`
	ICP                 types.CustomerUnderstanding `json:"icp"`
	Company             CompanySummary              `json:"company"`
	Evidence            []Evidence                  `json:"evidence"`
	People              []people.PersonView         `json:"people"`
}

// LeadResult is the scored, contact-picked lead written to qualified-leads.json.
type LeadResult struct {
	Company *QualificationResult `json:"company"`

	CompanyScore int `json:"company_score"`
	PeopleScore  int `json:"people_score"`
	OverallScore int `json:"overall_score"`

	BestContact *people.PersonView `json:"best_contact,omitempty"`

	// Qualitative dimensions from the people-scoring LLM call.
	DecisionMakerQuality string `json:"decision_maker_quality,omitempty"`
	PaymentComplexity    string `json:"payment_complexity,omitempty"`
	Urgency              string `json:"urgency,omitempty"`
	Expansion            string `json:"expansion,omitempty"`
	Hiring               string `json:"hiring,omitempty"`
	Funding              string `json:"funding,omitempty"`

	Reasoning       string `json:"reasoning"`
	OutreachContext string `json:"outreach_context"`
	AISummary       string `json:"ai_summary"` // the summary the enrichment stage deliberately skipped
}

// peopleScoreResponse is the JSON the people-scoring LLM call returns.
type peopleScoreResponse struct {
	PeopleScore          int    `json:"people_score"`
	BestContactName      string `json:"best_contact_name"`
	DecisionMakerQuality string `json:"decision_maker_quality"`
	PaymentComplexity    string `json:"payment_complexity"`
	Urgency              string `json:"urgency"`
	Expansion            string `json:"expansion"`
	Hiring               string `json:"hiring"`
	Funding              string `json:"funding"`
	Reasoning            string `json:"reasoning"`
	OutreachContext      string `json:"outreach_context"`
	AISummary            string `json:"ai_summary"`
}

const peopleQualificationSystemPrompt = `You are the People Fit stage of an AI lead qualification engine.
You are given: the user's business description, the Ideal Customer Profile, a target company, and a list of decision makers discovered at that company (with deterministically-scraped detail — no field was AI-generated).

Your job is to judge how good these PEOPLE are as a route into the account, and to pick the single best contact to reach out to.

Rules:
- Use ONLY the provided people/company data. Do NOT invent people, titles, or facts.
- best_contact_name MUST be one of the provided people's exact names, or "" if none are usable.
- people_score is 0-100: higher when the discovered people include senior, relevant decision makers (founder/CTO/VP Eng/Head of Payments, etc.) with signals matching the ICP.
- Keep qualitative fields short (a few words): decision_maker_quality, payment_complexity, urgency, expansion, hiring, funding.
- outreach_context: 1-2 sentences a rep could use to personalize a first message, grounded in the data.
- ai_summary: 1-2 sentence summary of the account + people.

Output MUST be a single valid JSON object:
{
  "people_score": 0-100,
  "best_contact_name": "string",
  "decision_maker_quality": "string",
  "payment_complexity": "string",
  "urgency": "string",
  "expansion": "string",
  "hiring": "string",
  "funding": "string",
  "reasoning": "string",
  "outreach_context": "string",
  "ai_summary": "string"
}
DO NOT wrap output in markdown code blocks. Return raw JSON text only.`

// EvaluateLead runs the full Phase-5 qualification: the company dimension
// (reusing EvaluateCompany) plus a people-fit LLM call, combined into a single
// scored LeadResult. When a company fails the company gate it is returned
// without spending the people-scoring LLM call. This is the bundled entry point
// used by the standalone cmd/lead-qualification.
func (l *LeadQualificationEngine) EvaluateLead(ctx context.Context, input LeadInput) (*LeadResult, error) {
	companyResult, err := l.EvaluateCompany(ctx, QualificationInput{
		BusinessDescription: input.BusinessDescription,
		ICP:                 input.ICP,
		Company:             input.Company,
		Evidence:            input.Evidence,
	})
	if err != nil {
		return nil, err
	}
	return l.ScoreLead(ctx, companyResult, input), nil
}

// ScoreLead blends an already-computed company qualification with the people
// dimension. The streaming pipeline uses this (rather than EvaluateLead) so it
// can gate people discovery + people scoring behind the company qualification —
// never spending that budget on a rejected company. companyResult must be the
// result of EvaluateCompany for the same company.
func (l *LeadQualificationEngine) ScoreLead(ctx context.Context, companyResult *QualificationResult, input LeadInput) *LeadResult {
	res := &LeadResult{
		Company:      companyResult,
		CompanyScore: companyResult.QualificationScore,
		Reasoning:    companyResult.Reasoning,
	}

	// Don't spend the people-scoring budget on companies that failed the gate.
	if !companyResult.ShouldResearch() {
		res.OverallScore = companyResult.QualificationScore
		return res
	}

	ppl := l.scorePeople(ctx, input)
	res.PeopleScore = ppl.PeopleScore
	res.DecisionMakerQuality = ppl.DecisionMakerQuality
	res.PaymentComplexity = ppl.PaymentComplexity
	res.Urgency = ppl.Urgency
	res.Expansion = ppl.Expansion
	res.Hiring = ppl.Hiring
	res.Funding = ppl.Funding
	res.OutreachContext = ppl.OutreachContext
	res.AISummary = ppl.AISummary
	if ppl.Reasoning != "" {
		res.Reasoning = strings.TrimSpace(companyResult.Reasoning + " | People: " + ppl.Reasoning)
	}
	res.BestContact = pickBestContact(input.People, ppl.BestContactName)

	// Overall = deterministic blend: 60% company, 40% people.
	res.OverallScore = (res.CompanyScore*6 + res.PeopleScore*4) / 10

	return res
}

// scorePeople runs the single people-fit LLM call, degrading to a deterministic
// fallback (no crash) when the provider is nil, errors, or returns unparsable
// output.
func (l *LeadQualificationEngine) scorePeople(ctx context.Context, input LeadInput) peopleScoreResponse {
	fallback := peopleScoreResponse{
		PeopleScore:     deterministicPeopleScore(input.People),
		BestContactName: topPersonName(input.People),
		Reasoning:       "deterministic fallback (no LLM people-fit available)",
	}
	if l.provider == nil || len(input.People) == 0 {
		return fallback
	}

	inputBytes, _ := json.Marshal(input)
	resp, err := l.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: peopleQualificationSystemPrompt,
		UserPrompt:   string(inputBytes),
		MaxTokens:    1200,
		Temperature:  0.2,
	})
	if err != nil {
		return fallback
	}
	content := stripCodeFence(resp.Content)
	var parsed peopleScoreResponse
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		return fallback
	}
	if parsed.PeopleScore < 0 {
		parsed.PeopleScore = 0
	} else if parsed.PeopleScore > 100 {
		parsed.PeopleScore = 100
	}
	return parsed
}

// pickBestContact resolves the LLM-named best contact back to a PersonView by
// exact (case-insensitive) name, falling back to the highest-confidence person.
func pickBestContact(views []people.PersonView, name string) *people.PersonView {
	if len(views) == 0 {
		return nil
	}
	if name != "" {
		for i := range views {
			if strings.EqualFold(strings.TrimSpace(views[i].Name), strings.TrimSpace(name)) {
				v := views[i]
				return &v
			}
		}
	}
	best := 0
	for i := range views {
		if views[i].Confidence > views[best].Confidence {
			best = i
		}
	}
	v := views[best]
	return &v
}

// deterministicPeopleScore is the no-LLM people score: driven by how many people
// were found and their discovery confidence.
func deterministicPeopleScore(views []people.PersonView) int {
	if len(views) == 0 {
		return 0
	}
	best := 0
	for _, v := range views {
		if v.Confidence > best {
			best = v.Confidence
		}
	}
	// Bonus for having multiple decision makers, capped.
	countBonus := (len(views) - 1) * 5
	if countBonus > 20 {
		countBonus = 20
	}
	score := best + countBonus
	if score > 100 {
		score = 100
	}
	return score
}

func topPersonName(views []people.PersonView) string {
	if len(views) == 0 {
		return ""
	}
	best := 0
	for i := range views {
		if views[i].Confidence > views[best].Confidence {
			best = i
		}
	}
	return views[best].Name
}

func stripCodeFence(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	return strings.TrimSpace(s)
}

// SaveLeads writes the AI Qualification output to qualified-leads.json.
func SaveLeads(path string, leads []*LeadResult) error {
	data, err := json.MarshalIndent(leads, "", "  ")
	if err != nil {
		return fmt.Errorf("qualification: marshaling leads: %w", err)
	}
	return os.WriteFile(path, data, 0644)
}
