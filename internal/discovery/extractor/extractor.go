package extractor

import (
	"context"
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

type SignalExtractor struct{}

func New(provider llm.Provider) *SignalExtractor {
	return &SignalExtractor{}
}

func (se *SignalExtractor) ExtractFromPost(ctx context.Context, post parser.PostEntity) (*ExtractedSignals, error) {
	return se.extractDeterministically(post.PostText), nil
}

func (se *SignalExtractor) ExtractFromCompany(ctx context.Context, comp parser.CompanyEntity) (*ExtractedSignals, error) {
	text := comp.About + " " + comp.Description
	return se.extractDeterministically(text), nil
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
