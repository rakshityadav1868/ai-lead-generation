package extractor

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
)

type ExtractedSignals struct {
	BuyingSignals []string `json:"buying_signals"`
	PainPoints    []string `json:"pain_points"`
	Technologies  []string `json:"technologies"`
	Hiring        []string `json:"hiring"`
	Growth        []string `json:"growth"`
	Competitors   []string `json:"competitors"`
	UseCases      []string `json:"use_cases"`
}

type SignalExtractor struct {
	provider llm.Provider
}

func New(provider llm.Provider) *SignalExtractor {
	return &SignalExtractor{
		provider: provider,
	}
}

func (se *SignalExtractor) ExtractFromPost(ctx context.Context, post parser.PostEntity) (*ExtractedSignals, error) {
	// Try deterministic parsing first
	signals := se.extractDeterministically(post.PostText)

	// If deterministic got some signals & tech, skip LLM
	if len(signals.BuyingSignals) > 0 && len(signals.Technologies) > 0 {
		return signals, nil
	}

	// Fallback to LLM
	llmSignals, err := se.extractWithLLM(ctx, post.PostText)
	if err != nil {
		return signals, nil // fallback
	}
	return llmSignals, nil
}

func (se *SignalExtractor) ExtractFromCompany(ctx context.Context, comp parser.CompanyEntity) (*ExtractedSignals, error) {
	text := comp.About + " " + comp.Description
	signals := se.extractDeterministically(text)

	// Fallback to LLM for rich company descriptions
	if len(signals.BuyingSignals) == 0 {
		llmSignals, err := se.extractWithLLM(ctx, text)
		if err == nil {
			return llmSignals, nil
		}
	}
	return signals, nil
}

var techKeywords = []string{
	"Figma", "Canva", "Adobe", "OpenAI", "Feedly", "Visualping",
	"ContentKing", "Distill", "ChangeDetection", "UptimeRobot",
	"Talkwalker", "Mention", "Harvey", "Next.js", "React",
}

func (se *SignalExtractor) extractDeterministically(text string) *ExtractedSignals {
	low := strings.ToLower(text)
	signals := &ExtractedSignals{}

	for _, tech := range techKeywords {
		if strings.Contains(low, strings.ToLower(tech)) {
			signals.Technologies = append(signals.Technologies, tech)
		}
	}

	if strings.Contains(low, "hiring") || strings.Contains(low, "recruit") || strings.Contains(low, "job") {
		signals.Hiring = append(signals.Hiring, "Active recruitment mentioned")
		signals.BuyingSignals = append(signals.BuyingSignals, "Hiring new roles")
	}

	if strings.Contains(low, "migrat") || strings.Contains(low, "switch") || strings.Contains(low, "transfer") {
		signals.BuyingSignals = append(signals.BuyingSignals, "System/Tool Migration")
	}

	if strings.Contains(low, "limit") || strings.Contains(low, "bottleneck") || strings.Contains(low, "steep") || strings.Contains(low, "expensive") || strings.Contains(low, "noisy") {
		signals.PainPoints = append(signals.PainPoints, "Platform friction, limitations or noise")
	}

	if strings.Contains(low, "grow") || strings.Contains(low, "funding") || strings.Contains(low, "expand") || strings.Contains(low, "seed") || strings.Contains(low, "series") {
		signals.Growth = append(signals.Growth, "Business expansion triggers")
	}

	return signals
}

const extractorSystemPrompt = `You are a sales intelligence signal extractor.
Analyze the text and extract key indicators.
Output MUST be raw JSON matching:
{
  "buying_signals": ["e.g. Migrating to Figma"],
  "pain_points": ["e.g. Canva is too slow"],
  "technologies": ["Figma", "Canva"],
  "hiring": ["Hiring first product designer"],
  "growth": ["Scaling team"],
  "competitors": ["Canva"],
  "use_cases": ["PR crisis alerts"]
}
DO NOT wrap in code blocks.`

func (se *SignalExtractor) extractWithLLM(ctx context.Context, text string) (*ExtractedSignals, error) {
	resp, err := se.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: extractorSystemPrompt,
		UserPrompt:   text,
		MaxTokens:    1000,
		Temperature:  0.1,
	})
	if err != nil {
		return nil, err
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var signals ExtractedSignals
	if err := json.Unmarshal([]byte(content), &signals); err != nil {
		return nil, err
	}
	return &signals, nil
}
