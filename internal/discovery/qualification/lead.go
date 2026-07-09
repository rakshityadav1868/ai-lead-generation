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

	// Explanation is the structured reasoning bundle (spec §5). It is ALWAYS
	// populated — the qualification stage never returns just a number.
	Explanation *LeadExplanation `json:"explanation"`
}

// LeadExplanation is the structured, human-readable reasoning behind a lead's
// scores (spec §5). It combines deterministic signals (aggregated from the
// people enrichment + company qualification) with LLM reasoning (why the person
// was selected, the outreach angle, risks), so the output is always explainable
// and never a bare score.
type LeadExplanation struct {
	OverallScore int `json:"overall_score"`
	CompanyScore int `json:"company_score"`
	PeopleScore  int `json:"people_score"`
	Confidence   int `json:"confidence"`

	BestContact string `json:"best_contact"`

	WhyCompanyQualifies string `json:"why_company_qualifies"`
	WhyPersonSelected   string `json:"why_person_selected"`

	BuyingSignals     []string `json:"buying_signals"`
	PainPoints        []string `json:"pain_points"`
	ExpansionSignals  []string `json:"expansion_signals"`
	TechnologySignals []string `json:"technology_signals"`

	SuggestedOutreachAngle string   `json:"suggested_outreach_angle"`
	RiskFactors            []string `json:"risk_factors"`
	MissingInformation     []string `json:"missing_information"`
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

	// Structured explainability (spec §5).
	WhyPersonSelected      string   `json:"why_person_selected"`
	SuggestedOutreachAngle string   `json:"suggested_outreach_angle"`
	PainPoints             []string `json:"pain_points"`
	RiskFactors            []string `json:"risk_factors"`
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
- why_person_selected: 1 sentence on WHY best_contact_name is the right person to approach (seniority, relevance, signals).
- suggested_outreach_angle: the single strongest angle to lead with, grounded in the data.
- pain_points: 0-4 concrete pain points this account likely has that the user's business addresses (from the data; do NOT invent).
- risk_factors: 0-4 reasons this lead might not convert (e.g. wrong segment, thin data, no senior contact).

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
  "ai_summary": "string",
  "why_person_selected": "string",
  "suggested_outreach_angle": "string",
  "pain_points": ["string"],
  "risk_factors": ["string"]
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
	// It still gets a structured explanation — never just a number (§5).
	if !companyResult.ShouldResearch() {
		res.OverallScore = companyResult.QualificationScore
		res.Explanation = buildExplanation(res, input, peopleScoreResponse{})
		return res
	}

	// No decision makers discovered: the people dimension is UNAVAILABLE, not a
	// zero signal. Say so explicitly (never a silent 0), and let the overall
	// score fall back to the company score rather than halving a strong company
	// because the people scraper found nobody. The absence is surfaced as a risk
	// factor in buildExplanation.
	if len(input.People) == 0 {
		res.PeopleScore = 0
		res.DecisionMakerQuality = "No decision makers discovered"
		res.OverallScore = res.CompanyScore
		res.Explanation = buildExplanation(res, input, peopleScoreResponse{})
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

	// Overall = deterministic blend: 60% company, 40% people. Derived from BOTH
	// dimensions whenever decision makers were discovered.
	res.OverallScore = (res.CompanyScore*6 + res.PeopleScore*4) / 10

	res.Explanation = buildExplanation(res, input, ppl)
	return res
}

// buildExplanation assembles the structured reasoning bundle (§5) by combining
// deterministic signals (aggregated from the company qualification + the people
// enrichment) with the LLM's people-fit reasoning. It is always non-nil, so the
// stage never returns only a number.
func buildExplanation(res *LeadResult, input LeadInput, ppl peopleScoreResponse) *LeadExplanation {
	company := res.Company

	ex := &LeadExplanation{
		OverallScore:           res.OverallScore,
		CompanyScore:           res.CompanyScore,
		PeopleScore:            res.PeopleScore,
		SuggestedOutreachAngle: firstNonEmptyStr(ppl.SuggestedOutreachAngle, ppl.OutreachContext),
	}

	// Deterministic signal aggregation from the discovered people.
	ex.BuyingSignals = dedupNonEmpty(append(companyBuyingSignals(company), aggregatePeopleField(input.People, fieldPayment)...))
	ex.ExpansionSignals = dedupNonEmpty(aggregatePeopleField(input.People, fieldExpansion))
	ex.TechnologySignals = dedupNonEmpty(aggregatePeopleField(input.People, fieldTechnology))
	ex.PainPoints = dedupNonEmpty(ppl.PainPoints)

	// Risk factors: company negative signals + LLM-identified risks + thin-data.
	var risks []string
	if company != nil {
		risks = append(risks, company.NegativeSignals...)
	}
	risks = append(risks, ppl.RiskFactors...)
	if len(input.People) == 0 {
		risks = append(risks, "no decision makers discovered for this account")
	}
	ex.RiskFactors = dedupNonEmpty(risks)

	// Missing information: company missing dimensions + best-contact gaps.
	var missing []string
	if company != nil {
		missing = append(missing, company.MissingDimensions...)
	}
	missing = append(missing, bestContactGaps(res.BestContact)...)
	ex.MissingInformation = dedupNonEmpty(missing)

	// Why-company / why-person narratives (LLM reasoning, deterministic fallback).
	if company != nil {
		ex.WhyCompanyQualifies = firstNonEmptyStr(company.Reasoning, "Passed the company qualification gate.")
		ex.Confidence = company.Confidence
	}
	ex.BestContact = bestContactName(res.BestContact)
	ex.WhyPersonSelected = firstNonEmptyStr(ppl.WhyPersonSelected, deterministicWhyPerson(res.BestContact))

	return ex
}

// peopleField selects one mention bucket from a PersonView.
type peopleField int

const (
	fieldPayment peopleField = iota
	fieldExpansion
	fieldTechnology
)

func aggregatePeopleField(views []people.PersonView, f peopleField) []string {
	var out []string
	for _, v := range views {
		switch f {
		case fieldPayment:
			out = append(out, v.PaymentMentions...)
		case fieldExpansion:
			out = append(out, v.ExpansionMentions...)
		case fieldTechnology:
			out = append(out, v.TechnologyMentions...)
		}
	}
	return out
}

// companyBuyingSignals returns the company-level buying signals, if any.
func companyBuyingSignals(company *QualificationResult) []string {
	if company == nil {
		return nil
	}
	return company.BuyingSignals
}

// bestContactGaps lists the reachability gaps for the selected contact.
func bestContactGaps(v *people.PersonView) []string {
	if v == nil {
		return nil
	}
	var gaps []string
	hasEmail, hasLinkedIn := false, false
	for _, c := range v.Contacts { // "type:status"
		if strings.HasPrefix(c, "email:") && !strings.HasSuffix(c, ":inferred") {
			hasEmail = true
		}
		if strings.HasPrefix(c, "linkedin:") {
			hasLinkedIn = true
		}
	}
	if v.LinkedIn != "" {
		hasLinkedIn = true
	}
	if !hasEmail {
		gaps = append(gaps, "no verified email for best contact")
	}
	if !hasLinkedIn {
		gaps = append(gaps, "no LinkedIn profile for best contact")
	}
	return gaps
}

func deterministicWhyPerson(v *people.PersonView) string {
	if v == nil {
		return "No usable decision maker was discovered."
	}
	reason := v.Name
	if v.Title != "" {
		reason += " (" + v.Title + ")"
	}
	reason += " is the highest-confidence decision maker discovered"
	if len(v.ConfidenceReasons) > 0 {
		reason += ": " + strings.Join(v.ConfidenceReasons, "; ")
	}
	return reason + "."
}

func bestContactName(v *people.PersonView) string {
	if v == nil {
		return ""
	}
	return v.Name
}

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// dedupNonEmpty removes blanks and case-insensitive duplicates, preserving order.
func dedupNonEmpty(in []string) []string {
	seen := make(map[string]bool, len(in))
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		k := strings.ToLower(s)
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, s)
	}
	return out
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
