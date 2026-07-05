package qualification

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
)

type QualificationDecision string

const (
	HotLead     QualificationDecision = "HOT_LEAD"
	Qualified   QualificationDecision = "QUALIFIED"
	LowPriority QualificationDecision = "LOW_PRIORITY"
	Reject      QualificationDecision = "REJECT"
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
}

func (q *QualificationResult) ShouldResearch() bool {
	return q.Decision == HotLead || q.Decision == Qualified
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

Your output MUST be a single, valid JSON object matching the following JSON schema:
{
  "decision": "HOT_LEAD" | "QUALIFIED" | "LOW_PRIORITY" | "REJECT",
  "confidence": 0-100,
  "buying_signals": [
    "string"
  ],
  "negative_signals": [
    "string"
  ],
  "reasoning": "string",
  "needs_human_review": true | false
}

DO NOT wrap output in markdown code blocks. Return raw JSON text only.`

type llmResponse struct {
	Decision         string   `json:"decision"`
	Confidence       int      `json:"confidence"`
	BuyingSignals    []string `json:"buying_signals"`
	NegativeSignals  []string `json:"negative_signals"`
	Reasoning        string   `json:"reasoning"`
	NeedsHumanReview bool     `json:"needs_human_review"`
}

func (l *LeadQualificationEngine) EvaluateCompany(ctx context.Context, input QualificationInput) (*QualificationResult, error) {
	inputBytes, _ := json.Marshal(input)

	resp, err := l.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: qualificationSystemPrompt,
		UserPrompt:   string(inputBytes),
		MaxTokens:    1500,
		Temperature:  0.1,
	})
	if err != nil {
		return nil, fmt.Errorf("lead qualification engine: LLM complete: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var parsed llmResponse
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		// Fallback decision
		return &QualificationResult{
			Decision:           LowPriority,
			Confidence:          50,
			QualificationScore: 40,
			Reasoning:           fmt.Sprintf("Failed to parse LLM response: %s (raw response: %q)", err.Error(), content),
			NeedsHumanReview:   true,
		}, nil
	}

	// Calculate deterministic QualificationScore in Go
	score := 50 // baseline default
	switch QualificationDecision(parsed.Decision) {
	case HotLead:
		score = 90
	case Qualified:
		score = 75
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

	return &QualificationResult{
		Decision:           QualificationDecision(parsed.Decision),
		Confidence:         parsed.Confidence,
		QualificationScore: score,
		BuyingSignals:      parsed.BuyingSignals,
		NegativeSignals:    parsed.NegativeSignals,
		Reasoning:          parsed.Reasoning,
		NeedsHumanReview:   parsed.NeedsHumanReview,
	}, nil
}
