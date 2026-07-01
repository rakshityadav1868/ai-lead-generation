package fit

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
)

type FitDecision struct {
	DiscoveryFit           int      `json:"discovery_fit"`
	Confidence             int      `json:"confidence"`
	PositiveSignals        []string `json:"positive_signals"`
	NegativeSignals        []string `json:"negative_signals"`
	MissingInformation     []string `json:"missing_information"`
	Reasoning              string   `json:"reasoning"`
	RecommendedForResearch bool     `json:"recommended_for_research"`
}

type Scorer struct {
	provider llm.Provider
}

func New(provider llm.Provider) *Scorer {
	return &Scorer{
		provider: provider,
	}
}

const fitSystemPrompt = `You are a Go-To-Market (GTM) Operations Architect.
Analyze the provided target business model, market constraints, and the candidate company's collected LinkedIn metadata, posts, and evidence.
Determine the Discovery Fit:
- discovery_fit (0 to 100): How closely does the candidate match the ideal client profile (ICP) and triggers?
- confidence (0 to 100): How complete and reliable is the evidence collected?
- positive_signals: list of triggers or attributes that indicate a strong fit.
- negative_signals: list of deal-breakers or mismatching attributes.
- missing_information: important fields (e.g. employee count, website) that were unknown or empty.
- reasoning: 2-3 sentence explanation of the reasoning.
- recommended_for_research: set to true if fit score >= 50, otherwise false.

Your output MUST be a single, valid JSON object matching this structure:
{
  "discovery_fit": 87,
  "confidence": 94,
  "positive_signals": ["Hiring design roles", "Active migration from competitor"],
  "negative_signals": ["Agency business model", "Out of target region"],
  "missing_information": ["Missing funding stage"],
  "reasoning": "Detailed technical rationale.",
  "recommended_for_research": true
}

DO NOT wrap output in markdown code blocks like ` + "`" + `json ... ` + "`" + `. Return raw JSON text only.`

func (s *Scorer) Score(ctx context.Context, company merge.CandidateCompany, vendorSummary string) (*FitDecision, error) {
	compBytes, _ := json.Marshal(company)

	userPrompt := fmt.Sprintf("Vendor GTM Summary:\n%s\n\nCandidate Company Metadata & Evidences:\n%s\n",
		vendorSummary, string(compBytes))

	resp, err := s.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: fitSystemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    1000,
		Temperature:  0.1,
	})
	if err != nil {
		return nil, fmt.Errorf("fit scorer: LLM complete: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var decision FitDecision
	if err := json.Unmarshal([]byte(content), &decision); err != nil {
		// Fallback decision on parsing error to prevent hard failures
		return &FitDecision{
			DiscoveryFit:           50,
			Confidence:             50,
			PositiveSignals:        []string{"Data collected"},
			NegativeSignals:        nil,
			MissingInformation:     []string{"LLM JSON parse error"},
			Reasoning:              fmt.Sprintf("Failed to parse LLM response: %s", err.Error()),
			RecommendedForResearch: true,
		}, nil
	}

	return &decision, nil
}
