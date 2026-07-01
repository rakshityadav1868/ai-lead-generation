// Package qualifier contains the LLM-based deep evidence reasoner for Stage 5 of the Discovery Engine.
// It takes collected evidence from enriched candidates and reasons about WHY a company is a good match.
package qualifier

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/deduplicator"
)

const reasonerSystemPrompt = `You are a senior B2B sales and market research expert.

You receive a candidate company's collected profile and evidence, and a vendor's GTM profile.

Your task is to reason over the evidence and explain why this company is or is not a good customer match.

CRITICAL RULES:
- Never hallucinate. Only reason based on the evidence provided.
- If the evidence is insufficient to make a confident determination, set "requires_research": true.
- Be specific and cite evidence when making claims.
- Output ONLY valid JSON. No markdown. No explanations outside the JSON.

JSON schema:
{
  "why_matches": "Short explanation of why this company is a good match, citing evidence. Empty if poor match.",
  "potential_use_cases": ["How they could use the vendor's product specifically"],
  "likely_decision_makers": ["e.g. CTO", "Head of Engineering"],
  "likely_pain_points": ["e.g. High Datadog costs", "Reliability issues"],
  "likely_buying_motion": "e.g. product-led, sales-led, self-serve",
  "likely_competitors": ["e.g. Datadog", "Sentry"],
  "confidence": 75,
  "unknowns": ["What information would strengthen this match"],
  "contradictions": ["Any contradictions found in the evidence"],
  "requires_research": false,
  "reasoning_summary": "One-paragraph explanation of the full reasoning"
}`

// EvidenceReasoning is the output of the LLM-based deep evidence reasoning stage.
type EvidenceReasoning struct {
	WhyMatches           string   `json:"why_matches"`
	PotentialUseCases    []string `json:"potential_use_cases"`
	LikelyDecisionMakers []string `json:"likely_decision_makers"`
	LikelyPainPoints     []string `json:"likely_pain_points"`
	LikelyBuyingMotion   string   `json:"likely_buying_motion"`
	LikelyCompetitors    []string `json:"likely_competitors"`
	Confidence           int      `json:"confidence"`
	Unknowns             []string `json:"unknowns"`
	Contradictions       []string `json:"contradictions"`
	RequiresResearch     bool     `json:"requires_research"`
	ReasoningSummary     string   `json:"reasoning_summary"`
}

// Reasoner performs deep evidence-based reasoning over qualified candidates using an LLM.
type Reasoner struct {
	provider llm.Provider
}

// NewReasoner creates a new Reasoner.
func NewReasoner(provider llm.Provider) *Reasoner {
	return &Reasoner{provider: provider}
}

// Reason generates deep evidence reasoning for a candidate company against a GTM profile.
func (r *Reasoner) Reason(ctx context.Context, candidate deduplicator.DeduplicatedCompany, qResult QualificationResult, vendorSummary string) (*EvidenceReasoning, error) {
	candidateSummary := buildCandidateSummary(candidate, qResult)

	userPrompt := fmt.Sprintf(
		"Vendor GTM Profile:\n%s\n\nCandidate Company Evidence:\n%s\n\nReason over whether this candidate is a strong match for the vendor.",
		vendorSummary,
		candidateSummary,
	)

	resp, err := r.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: reasonerSystemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    1500,
		Temperature:  0.3,
	})
	if err != nil {
		return nil, fmt.Errorf("evidence reasoner: LLM complete failed: %w", err)
	}

	reasoning, err := parseReasoning(resp.Content)
	if err != nil {
		// Return a safe default with RESEARCH_REQUIRED instead of failing the pipeline
		return &EvidenceReasoning{
			RequiresResearch: true,
			ReasoningSummary: fmt.Sprintf("Evidence reasoning failed to parse: %v. Raw: %s", err, resp.Content[:min(200, len(resp.Content))]),
		}, nil
	}

	return reasoning, nil
}

func buildCandidateSummary(c deduplicator.DeduplicatedCompany, q QualificationResult) string {
	var sb strings.Builder

	sb.WriteString("Company: " + c.Name + "\n")
	sb.WriteString("Website: " + c.Website + "\n")
	if c.Description != "" {
		sb.WriteString("Description: " + c.Description + "\n")
	}
	if c.Industry != "" {
		sb.WriteString("Industry: " + c.Industry + "\n")
	}
	if c.Employees != "" {
		sb.WriteString("Employees: " + c.Employees + "\n")
	}
	if c.Funding != "" {
		sb.WriteString("Funding: " + c.Funding + "\n")
	}
	if c.Location != "" {
		sb.WriteString("Location: " + c.Location + "\n")
	}

	// Enrichment
	if len(c.Technologies) > 0 {
		sb.WriteString("Detected Technologies: " + strings.Join(c.Technologies, ", ") + "\n")
	}
	if len(c.HiringPages) > 0 {
		sb.WriteString("Hiring Signals: " + strings.Join(c.HiringPages, ", ") + "\n")
	}
	if c.GitHub != "" {
		sb.WriteString("GitHub: " + c.GitHub + "\n")
	}
	if c.Pricing != "" {
		sb.WriteString("Pricing Signal: " + c.Pricing + "\n")
	}
	if len(c.Integrations) > 0 {
		sb.WriteString("Integrations: " + strings.Join(c.Integrations, ", ") + "\n")
	}

	// Qualification evidence
	sb.WriteString(fmt.Sprintf("Opportunity Score: %d/100\n", q.OpportunityScore))
	sb.WriteString(fmt.Sprintf("Primary Industry Match: %s\n", q.PrimaryIndustry))

	if len(q.MatchedCapabilities) > 0 {
		var caps []string
		for _, cap := range q.MatchedCapabilities {
			caps = append(caps, fmt.Sprintf("%s (from: %s)", cap.Value, cap.MatchedFrom))
		}
		sb.WriteString("Matched Capabilities: " + strings.Join(caps, "; ") + "\n")
	}
	if len(q.MatchedBuyingTriggers) > 0 {
		var trigs []string
		for _, t := range q.MatchedBuyingTriggers {
			trigs = append(trigs, t.Value)
		}
		sb.WriteString("Buying Triggers Detected: " + strings.Join(trigs, "; ") + "\n")
	}
	if len(q.MatchedTechnologies) > 0 {
		var techs []string
		for _, t := range q.MatchedTechnologies {
			techs = append(techs, t.Value)
		}
		sb.WriteString("Matched Technologies: " + strings.Join(techs, "; ") + "\n")
	}

	// All collected snippets as raw evidence
	if len(c.Snippets) > 0 {
		sb.WriteString("\nRaw Evidence Snippets:\n")
		for i, s := range c.Snippets {
			if i >= 5 {
				break // Keep context manageable
			}
			sb.WriteString(fmt.Sprintf("  [%d] %s\n", i+1, s))
		}
	}

	return sb.String()
}

func parseReasoning(raw string) (*EvidenceReasoning, error) {
	raw = strings.TrimSpace(raw)
	start := strings.IndexByte(raw, '{')
	if start < 0 {
		return nil, fmt.Errorf("no JSON found in response")
	}

	depth := 0
	inString := false
	escaped := false
	jsonStr := ""
	for i := start; i < len(raw); i++ {
		c := raw[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		if c == '"' {
			inString = !inString
			continue
		}
		if inString {
			continue
		}
		if c == '{' {
			depth++
		} else if c == '}' {
			depth--
			if depth == 0 {
				jsonStr = raw[start : i+1]
				break
			}
		}
	}

	if jsonStr == "" {
		return nil, fmt.Errorf("could not extract JSON object from response")
	}

	var result EvidenceReasoning
	if err := json.Unmarshal([]byte(jsonStr), &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
