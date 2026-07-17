package qualification

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

var debugCounter int64

type QualificationDecision string

const (
	HotLead     QualificationDecision = "HOT_LEAD"
	Qualified   QualificationDecision = "QUALIFIED"
	LowPriority QualificationDecision = "LOW_PRIORITY"
	Reject      QualificationDecision = "REJECT"
	// NeedsEnrichment means the company is not disqualified but lacks enough
	// metadata to decide. It must be enriched (e.g. from its website) and
	// re-evaluated - never rejected outright for missing data.
	NeedsEnrichment QualificationDecision = "NEEDS_ENRICHMENT"
)

type CompanySummary struct {
	Name        string   `json:"name"`
	LinkedInURL string   `json:"linkedin_url"`
	Website     string   `json:"website"`
	About       string   `json:"about"`
	Description string   `json:"description"`
	Industry    string   `json:"industry"`
	Employees   string   `json:"employees"`
	Location    string   `json:"location"`
	Specialties []string `json:"specialties"`

	// Rich company context carried over from Discovery. These give the LLM the
	// full company picture (never "Business description length: 0") so scores
	// separate strong companies from sparse ones instead of collapsing to a
	// single value. All are optional - populated when Discovery resolved them.
	Founded       string   `json:"founded,omitempty"`
	Followers     string   `json:"followers,omitempty"`
	CompanyType   string   `json:"company_type,omitempty"`
	BusinessModel string   `json:"business_model,omitempty"`
	Technologies  []string `json:"technologies,omitempty"`
	BuyingSignals []string `json:"buying_signals,omitempty"`
	Products      []string `json:"products,omitempty"`
	Services      []string `json:"services,omitempty"`
	Signals       []string `json:"signals,omitempty"`
}

// hasSubstance reports whether the company carries enough Discovery metadata to
// judge fit. When false - no description/about, no industry, and no evidence -
// there is nothing for the LLM to reason over, so the qualification stage
// short-circuits to NEEDS_ENRICHMENT rather than spending an LLM call to guess.
func (c CompanySummary) hasSubstance(evidence []Evidence) bool {
	if strings.TrimSpace(c.Description) != "" || strings.TrimSpace(c.About) != "" {
		return true
	}
	if strings.TrimSpace(c.Industry) != "" {
		return true
	}
	return len(evidence) > 0
}

type Evidence struct {
	PageURL    string `json:"page_url"`
	PageType   string `json:"page_type"` // "company" | "post"
	Snippet    string `json:"snippet"`
	Confidence int    `json:"confidence"`
}

type QualificationInput struct {
	BusinessDescription string                      `json:"business_description"`
	ICP                 types.CustomerUnderstanding `json:"icp"`
	Company             CompanySummary              `json:"company"`
	Evidence            []Evidence                  `json:"evidence"`
}

type QualificationResult struct {
	Decision           QualificationDecision `json:"decision"`
	Confidence         int                   `json:"confidence"`
	QualificationScore int                   `json:"qualification_score"`
	BuyingSignals      []string              `json:"buying_signals"`
	NegativeSignals    []string              `json:"negative_signals"`
	Reasoning          string                `json:"reasoning"`
	NeedsHumanReview   bool                  `json:"needs_human_review"`

	// Evidence-driven explainability (spec §7). Matched/failed dimensions come
	// from the LLM when provided; MissingDimensions is computed deterministically
	// from the company metadata so a decision always explains what it lacked.
	MatchedDimensions []string `json:"matched_dimensions,omitempty"`
	FailedDimensions  []string `json:"failed_dimensions,omitempty"`
	MissingDimensions []string `json:"missing_dimensions,omitempty"`
	EvidenceIDs       []string `json:"evidence_ids,omitempty"`
}

func (q *QualificationResult) ShouldResearch() bool {
	return q.Decision == HotLead || q.Decision == Qualified
}

// missingDimensions returns the ICP-relevant metadata fields absent from the
// company summary. Used to explain NEEDS_ENRICHMENT and to reduce (not zero)
// confidence when data is thin.
func missingDimensions(c CompanySummary) []string {
	var missing []string
	add := func(present bool, name string) {
		if !present {
			missing = append(missing, name)
		}
	}
	add(strings.TrimSpace(c.Industry) != "", "industry")
	add(strings.TrimSpace(c.Employees) != "", "employees")
	add(strings.TrimSpace(c.Website) != "", "website")
	add(strings.TrimSpace(c.Location) != "", "location")
	add(strings.TrimSpace(c.Description) != "" || strings.TrimSpace(c.About) != "", "description")
	return missing
}

// reconcile applies the never-reject-on-missing-metadata rule deterministically
// (spec §7). A REJECT with NO disqualifying signals is not a real
// disqualification - if the company has a website (an enrichment handle) it is
// downgraded to NEEDS_ENRICHMENT rather than dropped. Companies with actual
// negative signals keep their REJECT. The result's MissingDimensions is always
// populated so the decision is explainable.
func reconcile(result *QualificationResult, input QualificationInput) {
	result.MissingDimensions = missingDimensions(input.Company)

	if result.Decision != Reject {
		return
	}
	// A genuine disqualification cites a negative signal; a data-poverty
	// rejection does not.
	if len(result.NegativeSignals) > 0 {
		return
	}
	hasEnrichmentHandle := strings.TrimSpace(input.Company.Website) != ""
	if !hasEnrichmentHandle {
		return
	}
	result.Decision = NeedsEnrichment
	if result.QualificationScore < 45 {
		result.QualificationScore = 45
	}
	result.Reasoning = strings.TrimSpace(result.Reasoning +
		" [reconciled: no disqualifying signals and metadata is incomplete; enrich from website before rejecting]")
}

type LeadQualificationEngine struct {
	provider llm.Provider
}

func New(provider llm.Provider) *LeadQualificationEngine {
	return &LeadQualificationEngine{
		provider: provider,
	}
}

const qualificationSystemPrompt = `You are the Lead Qualification Engine for an AI lead generation platform.
Your job is NOT to research the company deeply.
Your job is to decide whether this discovered company is worth sending to the Research Engine.

You will receive:
1. User Business Description
2. Ideal Customer Profile (ICP)
3. Company Information collected during Discovery
4. Evidence collected during Discovery

Your task:
- Understand what the user's business sells.
- Compare the discovered company against the ICP.
- Analyze the evidence.
- Look for buying signals.
- Look for disqualifying/negative signals.
- Decide whether this company deserves deeper research.

Do NOT invent information. Only use the provided evidence.

- CRITICAL: Differentiate between a target buyer (customer) and a competitor/supplier/enabler. 
  For example, if the user sells a "payment orchestration platform" (which integrates Stripe/PayPal/Paysafe), target buyers are merchants/SaaS/e-commerce companies who *use* payments. Providers like Stripe, PayPal, or Paysafe are partners/competitors, NOT target buyers, and should be evaluated as REJECT or LOW_PRIORITY.
  Always evaluate if the candidate company actually *needs to buy* the user's solution as a customer, rather than providing a similar/competing service themselves.

Consider signals such as:
- Industry relevance
- Company type
- Business model
- Product fit
- Company maturity
- Hiring activity
- Growth signals
- Funding signals
- Technology stack (if available)
- Market fit
- Website quality
- Confidence of available data

DECISION RULES (evidence-driven, recall-first - Research performs final rejection):
- Choose QUALIFIED (or HOT_LEAD if extremely high fit) for all valid companies.
- DO NOT choose REJECT or LOW_PRIORITY because of ICP mismatch, wrong industry, wrong employee count/size, wrong geography/location, or wrong business model. Leave all such filtration decisions to the downstream Research Engine.
- Choose REJECT only for obvious junk pages (e.g. captcha pages, login walls, or placeholder/deleted pages).
- NEVER reject solely because metadata is missing or incomplete. Missing employee count, industry, or description reduces confidence - it does not disqualify.
- Use NEEDS_ENRICHMENT when the company is NOT disqualified but you lack enough metadata to judge fit (and a website exists to enrich from). It will be enriched and re-evaluated.
- List matched_dimensions and failed_dimensions (ICP dimensions such as industry, company_size, geography, technology, business_model) that drove your decision.

Your output MUST be a single, valid JSON object matching the following JSON schema:
{
  "decision": "HOT_LEAD" | "QUALIFIED" | "NEEDS_ENRICHMENT" | "LOW_PRIORITY" | "REJECT",
  "confidence": 0-100,
  "buying_signals": [
    "string"
  ],
  "negative_signals": [
    "string"
  ],
  "matched_dimensions": [
    "string"
  ],
  "failed_dimensions": [
    "string"
  ],
  "reasoning": "string",
  "needs_human_review": true | false
}

DO NOT wrap output in markdown code blocks. Return raw JSON text only.`

type llmResponse struct {
	Decision          string   `json:"decision"`
	Confidence        int      `json:"confidence"`
	BuyingSignals     []string `json:"buying_signals"`
	NegativeSignals   []string `json:"negative_signals"`
	Reasoning         string   `json:"reasoning"`
	NeedsHumanReview  bool     `json:"needs_human_review"`
	MatchedDimensions []string `json:"matched_dimensions"`
	FailedDimensions  []string `json:"failed_dimensions"`
}

func (l *LeadQualificationEngine) EvaluateCompany(ctx context.Context, input QualificationInput) (*QualificationResult, error) {
	// Validation gate (spec Phase 6): a company with no description/about, no
	// industry, and no evidence has nothing to qualify on. If there is a website
	// to enrich from, return NEEDS_ENRICHMENT deterministically instead of
	// wasting an LLM request guessing from an empty payload.
	if !input.Company.hasSubstance(input.Evidence) && strings.TrimSpace(input.Company.Website) != "" {
		result := &QualificationResult{
			Decision:           NeedsEnrichment,
			Confidence:         30,
			QualificationScore: 45,
			Reasoning:          "No description, industry, or evidence available from Discovery; enrich from website before evaluating fit.",
			NeedsHumanReview:   false,
		}
		reconcile(result, input)
		return result, nil
	}

	currCount := atomic.AddInt64(&debugCounter, 1)
	shouldLog := currCount <= 3

	if shouldLog {
		icpBytes, _ := json.Marshal(input.ICP)
		fmt.Printf("\n==================================================\n")
		fmt.Printf("[DEBUG LEAD EVALUATION #%d]\n", currCount)
		fmt.Printf("Company name: %s\n", input.Company.Name)
		fmt.Printf("Business description length: %d\n", len(input.BusinessDescription))
		fmt.Printf("Company description length: %d\n", len(input.Company.Description)+len(input.Company.About))
		fmt.Printf("Company industry: %q\n", input.Company.Industry)
		fmt.Printf("ICP length: %d\n", len(icpBytes))
		fmt.Printf("Evidence count: %d\n", len(input.Evidence))
	}

	inputBytes, _ := json.Marshal(input)

	resp, err := l.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: qualificationSystemPrompt,
		UserPrompt:   string(inputBytes),
		MaxTokens:    1500,
		Temperature:  0.1,
	})
	if err != nil {
		if shouldLog {
			fmt.Printf("LLM provider error: %v\n", err)
			fmt.Printf("==================================================\n\n")
		}
		return nil, fmt.Errorf("lead qualification engine: LLM complete: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	if shouldLog {
		fmt.Printf("Raw LLM response: %s\n", content)
	}

	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var parsed llmResponse
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		if shouldLog {
			fmt.Printf("Parsing error: %v\n", err)
			fmt.Printf("==================================================\n\n")
		}
		// Fallback decision
		return &QualificationResult{
			Decision:           LowPriority,
			Confidence:         50,
			QualificationScore: 40,
			Reasoning:          fmt.Sprintf("Failed to parse LLM response: %s (raw response: %q)", err.Error(), content),
			NeedsHumanReview:   true,
		}, nil
	}

	if shouldLog {
		fmt.Printf("Parsed decision: %s\n", parsed.Decision)
		fmt.Printf("Parsed confidence: %d\n", parsed.Confidence)
		fmt.Printf("Buying signals count: %d\n", len(parsed.BuyingSignals))
		fmt.Printf("Negative signals count: %d\n", len(parsed.NegativeSignals))
	}

	// Calculate deterministic QualificationScore in Go
	score := 50 // baseline default
	switch QualificationDecision(parsed.Decision) {
	case HotLead:
		score = 90
	case Qualified:
		score = 75
	case NeedsEnrichment:
		score = 45
	case LowPriority:
		score = 40
	case Reject:
		score = 10
	}

	// Adjust by BuyingSignals (+3 each, max +15)
	buyingBonus := len(parsed.BuyingSignals) * 3
	if buyingBonus > 15 {
		buyingBonus = 15
	}
	score += buyingBonus

	// Adjust by NegativeSignals (-5 each, max -20)
	negativePenalty := len(parsed.NegativeSignals) * 5
	if negativePenalty > 20 {
		negativePenalty = 20
	}
	score -= negativePenalty

	// Clamp between 0 and 100
	if score < 0 {
		score = 0
	} else if score > 100 {
		score = 100
	}

	result := &QualificationResult{
		Decision:           QualificationDecision(parsed.Decision),
		Confidence:         parsed.Confidence,
		QualificationScore: score,
		BuyingSignals:      parsed.BuyingSignals,
		NegativeSignals:    parsed.NegativeSignals,
		Reasoning:          parsed.Reasoning,
		NeedsHumanReview:   parsed.NeedsHumanReview,
		MatchedDimensions:  parsed.MatchedDimensions,
		FailedDimensions:   parsed.FailedDimensions,
	}
	// Deterministic reconciliation: never reject solely for missing metadata.
	reconcile(result, input)

	if shouldLog {
		fmt.Printf("Final decision after reconcile(): %s\n", result.Decision)
		fmt.Printf("Final qualification score: %d\n", result.QualificationScore)
		fmt.Printf("==================================================\n\n")
	}

	return result, nil
}
