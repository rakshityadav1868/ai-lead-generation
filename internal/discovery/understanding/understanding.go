package understanding

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/collector"
)

type SignalItem struct {
	Type        string `json:"type"`
	Description string `json:"description"`
	Date        string `json:"date"`
}

type PostAnalysis struct {
	PublisherCompany   string       `json:"publisher_company"`
	MentionedCompanies []string     `json:"mentioned_companies"`
	Signals            []SignalItem `json:"signals"`
	PainPoints         []string     `json:"pain_points"`
	MigrationEvents    []string     `json:"migration_events"`
	ExpansionEvents    []string     `json:"expansion_events"`
	HiringEvents       []string     `json:"hiring_events"`
	TechnologyMentions []string     `json:"technology_mentions"`
}

type Analyzer struct {
	provider llm.Provider
}

func New(provider llm.Provider) *Analyzer {
	return &Analyzer{
		provider: provider,
	}
}

// Analyze post metadata using deterministic parsing first, falling back to LLM if needed.
func (a *Analyzer) Analyze(ctx context.Context, post collector.PostMetadata) (*PostAnalysis, error) {
	// 1. Try deterministic parsing first
	analysis := a.parseDeterministically(post)

	// If deterministic parsing successfully extracted signals and tech mentions, do NOT call LLM.
	if len(analysis.Signals) > 0 && len(analysis.TechnologyMentions) > 0 {
		return analysis, nil
	}

	// 2. Fallback to LLM
	llmAnalysis, err := a.analyzeWithLLM(ctx, post)
	if err != nil {
		// Return deterministic analysis as fallback rather than failing
		return analysis, nil
	}

	return llmAnalysis, nil
}

var knownTechnologies = []string{
	"Figma", "Canva", "Adobe", "OpenAI", "Feedly", "Visualping",
	"ContentKing", "Distill", "ChangeDetection", "UptimeRobot",
	"Talkwalker", "Mention", "Harvey", "Next.js", "React",
}

func (a *Analyzer) parseDeterministically(post collector.PostMetadata) *PostAnalysis {
	text := post.Text
	lowerText := strings.ToLower(text)

	analysis := &PostAnalysis{
		PublisherCompany: post.Company,
	}

	// Extract mentions from post data or regex
	for _, tech := range knownTechnologies {
		if strings.Contains(strings.ToLower(post.Author), strings.ToLower(tech)) ||
			strings.Contains(strings.ToLower(post.Publisher), strings.ToLower(tech)) {
			analysis.PublisherCompany = tech
		}

		if strings.Contains(lowerText, strings.ToLower(tech)) {
			analysis.TechnologyMentions = append(analysis.TechnologyMentions, tech)
			analysis.MentionedCompanies = append(analysis.MentionedCompanies, tech)
		}
	}

	// Extrapolate signals from hashtags or mentions
	for _, tag := range post.Hashtags {
		for _, tech := range knownTechnologies {
			if strings.EqualFold(tag, tech) {
				analysis.TechnologyMentions = append(analysis.TechnologyMentions, tech)
			}
		}
	}

	// Scan for common hiring/migration/pain signals deterministically
	if strings.Contains(lowerText, "hiring") || strings.Contains(lowerText, "recruit") {
		analysis.HiringEvents = append(analysis.HiringEvents, "Hiring active")
		analysis.Signals = append(analysis.Signals, SignalItem{
			Type:        "Hiring",
			Description: "Active hiring mentioned in post: " + text,
			Date:        post.Timestamp.Format("2006-01-02"),
		})
	}

	if strings.Contains(lowerText, "migrat") || strings.Contains(lowerText, "switch") {
		analysis.MigrationEvents = append(analysis.MigrationEvents, "Migration mentioned")
		analysis.Signals = append(analysis.Signals, SignalItem{
			Type:        "Migration",
			Description: "Tool migration or switching mentioned: " + text,
			Date:        post.Timestamp.Format("2006-01-02"),
		})
	}

	if strings.Contains(lowerText, "bottleneck") || strings.Contains(lowerText, "limit") || strings.Contains(lowerText, "steep") || strings.Contains(lowerText, "expensive") {
		analysis.PainPoints = append(analysis.PainPoints, "Platform friction or pricing pain")
		analysis.Signals = append(analysis.Signals, SignalItem{
			Type:        "Pain Point",
			Description: "Friction, pricing, or tool limitations expressed",
			Date:        post.Timestamp.Format("2006-01-02"),
		})
	}

	// Remove duplicate mentions
	analysis.MentionedCompanies = uniqueStrings(analysis.MentionedCompanies)
	analysis.TechnologyMentions = uniqueStrings(analysis.TechnologyMentions)

	return analysis
}

const analysisSystemPrompt = `You are a sales intelligence post analysis engine.
Analyze the provided LinkedIn post text and metadata, and extract structured B2B signals and events.

Your output MUST be a single, valid JSON object with the following structure:
{
  "publisher_company": "Company publishing the post, or 'Unknown'",
  "mentioned_companies": ["List of competitor or product companies mentioned in the text"],
  "signals": [
    {
      "type": "Hiring | Migration | Expansion | Launch | Pain Point",
      "description": "Short explanation of the signal",
      "date": "Date of event or 'Unknown'"
    }
  ],
  "pain_points": ["Specific friction, limits, or pricing complaints"],
  "migration_events": ["Details of migrating from one tool to another"],
  "expansion_events": ["Details of business expansion or funding"],
  "hiring_events": ["Details of active hiring roles"],
  "technology_mentions": ["Technologies, frameworks, or tools mentioned"]
}

DO NOT wrap output in markdown code blocks like ` + "`" + `json ... ` + "`" + `. Return raw JSON text only.`

func (a *Analyzer) analyzeWithLLM(ctx context.Context, post collector.PostMetadata) (*PostAnalysis, error) {
	userPrompt := fmt.Sprintf("Author: %s\nPublisher: %s\nCompany: %s\nTimestamp: %s\nPost Text:\n%s\n",
		post.Author, post.Publisher, post.Company, post.Timestamp.Format(time.RFC3339), post.Text)

	resp, err := a.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: analysisSystemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    1000,
		Temperature:  0.1,
	})
	if err != nil {
		return nil, fmt.Errorf("analyzer: LLM complete: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var analysis PostAnalysis
	if err := json.Unmarshal([]byte(content), &analysis); err != nil {
		return nil, fmt.Errorf("analyzer: failed to parse JSON: %w (content was: %q)", err, content)
	}

	return &analysis, nil
}

func uniqueStrings(arr []string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, s := range arr {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		lower := strings.ToLower(s)
		if !seen[lower] {
			seen[lower] = true
			out = append(out, s)
		}
	}
	return out
}
