package prioritization

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
)

type PriorityDecision struct {
	Priority      int    `json:"priority"`
	Confidence    int    `json:"confidence"`
	Reasoning     string `json:"reasoning"`
	NeedsResearch bool   `json:"needs_research"`
}

type Prioritizer struct {
	provider llm.Provider
}

func New(provider llm.Provider) *Prioritizer {
	return &Prioritizer{
		provider: provider,
	}
}

const prioritizerSystemPrompt = `You are a Go-To-Market (GTM) Operations Architect.
Analyze the target business GTM summary and the candidate company's collected LinkedIn metadata, posts, and evidence.
Determine the Prioritization Fit:
- priority (0 to 100): How closely does the candidate match the ideal client profile (ICP) and triggers?
- confidence (0 to 100): How complete and reliable is the evidence collected?
- reasoning: 2-3 sentence explanation of the reasoning.
- needs_research: set to true if priority >= 50, otherwise false.

Your output MUST be a single, valid JSON object matching this structure:
{
  "priority": 87,
  "confidence": 94,
  "reasoning": "Detailed rationale.",
  "needs_research": true
}

DO NOT wrap output in markdown code blocks. Return raw JSON text only.`

func (p *Prioritizer) Score(ctx context.Context, company merge.CandidateCompany, vendorSummary string) (*PriorityDecision, error) {
	compBytes, _ := json.Marshal(company)

	userPrompt := fmt.Sprintf("Vendor GTM Summary:\n%s\n\nCandidate Company Metadata & Evidences:\n%s\n",
		vendorSummary, string(compBytes))

	resp, err := p.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: prioritizerSystemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    1000,
		Temperature:  0.1,
	})
	if err != nil {
		return nil, fmt.Errorf("prioritizer: LLM complete: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var decision PriorityDecision
	if err := json.Unmarshal([]byte(content), &decision); err != nil {
		return &PriorityDecision{
			Priority:      50,
			Confidence:    50,
			Reasoning:     fmt.Sprintf("Failed to parse LLM response: %s", err.Error()),
			NeedsResearch: true,
		}, nil
	}

	return &decision, nil
}
