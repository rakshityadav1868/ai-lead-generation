package contacts

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/gather"
)

const (
	maxPromptCharsPerPage = 3500
	extractMaxTokens      = 2048
)

// extractedContact is the raw LLM output for one person, before verification.
type extractedContact struct {
	Name       string `json:"name"`
	Role       string `json:"role"`
	ProfileURL string `json:"profile_url,omitempty"`
	Email      string `json:"email,omitempty"`
	SourceURL  string `json:"source_url"`
	Excerpt    string `json:"excerpt"`
}

type extractionResponse struct {
	Contacts []extractedContact `json:"contacts"`
}

const extractSystemPrompt = `You extract people from company web pages for B2B sales research.

Rules:
- Use ONLY information present in the provided pages. Never invent people.
- "excerpt" must be an EXACT quote copied verbatim from the page that names the person (and their role when available). Extraction is rejected if the excerpt is not found verbatim in the page.
- "source_url" must be one of the provided page URLs.
- Include "email" or "profile_url" only when they appear literally in the pages.
- Skip testimonials, customer quotes, and article authors from other companies.

Respond with JSON only:
{"contacts":[{"name":"...","role":"...","profile_url":"","email":"","source_url":"...","excerpt":"..."}]}`

// extractContacts runs the single per-company LLM call over the fetched pages.
func extractContacts(
	ctx context.Context,
	provider llm.Provider,
	companyName string,
	pages []*gather.FetchedPage,
) ([]extractedContact, *llm.TokenUsage, error) {
	var sb strings.Builder
	sb.WriteString("Company: " + companyName + "\n\nPages:\n")
	for _, p := range pages {
		md := p.Markdown
		if len(md) > maxPromptCharsPerPage {
			md = md[:maxPromptCharsPerPage]
		}
		sb.WriteString("\n### " + p.URL + "\n" + md + "\n")
	}
	sb.WriteString("\nExtract every person who works at this company, with their role.")

	resp, err := provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: extractSystemPrompt,
		UserPrompt:   sb.String(),
		MaxTokens:    extractMaxTokens,
		Temperature:  0.0,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("contacts: extraction call: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var parsed extractionResponse
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		return nil, &resp.Usage, fmt.Errorf("contacts: parse extraction response: %w", err)
	}
	return parsed.Contacts, &resp.Usage, nil
}

// verifyContacts applies the deterministic evidence gate: the excerpt must
// appear verbatim (whitespace-normalized, case-insensitive) in a fetched page
// and must actually name the contact. Survivors get influence + confidence;
// failures are preserved as rejections with reasons.
func verifyContacts(
	companyID string,
	raw []extractedContact,
	pages []*gather.FetchedPage,
	targets Targets,
	now time.Time,
) ([]Contact, []RejectedContact) {
	pageText := make(map[string]string, len(pages)) // normalized URL → normalized markdown
	for _, p := range pages {
		pageText[normalizeURL(p.URL)] = normalizeText(p.Markdown)
	}

	var verified []Contact
	var rejected []RejectedContact
	seen := make(map[string]bool)

	for _, rc := range raw {
		name := strings.TrimSpace(rc.Name)
		if name == "" {
			rejected = append(rejected, RejectedContact{Name: rc.Name, Role: rc.Role, Reason: "empty name"})
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue // deterministic dedupe: first occurrence wins
		}

		excerpt := normalizeText(rc.Excerpt)
		if excerpt == "" {
			rejected = append(rejected, RejectedContact{Name: name, Role: rc.Role, Reason: "no supporting excerpt"})
			continue
		}

		// Locate the excerpt: preferred page first, then any fetched page.
		sourceURL := verifyExcerpt(rc.SourceURL, excerpt, pages, pageText)
		if sourceURL == "" {
			rejected = append(rejected, RejectedContact{Name: name, Role: rc.Role, Reason: "excerpt not found verbatim in fetched pages"})
			continue
		}
		if !strings.Contains(excerpt, normalizeText(name)) {
			rejected = append(rejected, RejectedContact{Name: name, Role: rc.Role, Reason: "excerpt does not name the contact"})
			continue
		}

		seen[key] = true
		influence := MapInfluence(rc.Role, targets)
		confidence, reasons := scoreContact(rc, influence)

		verified = append(verified, Contact{
			ID:         graph.GenerateNodeID(graph.NodeTypeContact, companyID+"_"+key),
			CompanyID:  companyID,
			Name:       name,
			Role:       strings.TrimSpace(rc.Role),
			Influence:  influence,
			ProfileURL: strings.TrimSpace(rc.ProfileURL),
			Email:      strings.TrimSpace(rc.Email),
			Confidence: confidence,
			Reasons:    reasons,
			Evidence: []ContactEvidence{{
				URL:         sourceURL,
				Excerpt:     strings.TrimSpace(rc.Excerpt),
				RetrievedAt: now,
			}},
		})
	}
	return verified, rejected
}

// verifyExcerpt returns the URL of the page containing the excerpt, or "".
func verifyExcerpt(claimedURL, normalizedExcerpt string, pages []*gather.FetchedPage, pageText map[string]string) string {
	if text, ok := pageText[normalizeURL(claimedURL)]; ok && strings.Contains(text, normalizedExcerpt) {
		for _, p := range pages {
			if normalizeURL(p.URL) == normalizeURL(claimedURL) {
				return p.URL
			}
		}
	}
	for _, p := range pages {
		if strings.Contains(pageText[normalizeURL(p.URL)], normalizedExcerpt) {
			return p.URL
		}
	}
	return ""
}

// scoreContact computes the deterministic confidence: Tier-1 website evidence
// is the base; role clarity and a cited public profile add on top.
func scoreContact(rc extractedContact, influence BuyingInfluence) (int, []string) {
	confidence := 70 // verified excerpt on the company's own website (Tier 1)
	reasons := []string{"named with verbatim excerpt on company website (tier-1)"}

	if strings.TrimSpace(rc.Role) != "" {
		confidence += 10
		reasons = append(reasons, "role stated: "+strings.TrimSpace(rc.Role))
	}
	if strings.TrimSpace(rc.ProfileURL) != "" {
		confidence += 10
		reasons = append(reasons, "public profile cited")
	}
	if influence == InfluenceDecisionMaker {
		reasons = append(reasons, "role matches ICP decision-maker targets")
	}
	if confidence > 95 {
		confidence = 95
	}
	return confidence, reasons
}

// normalizeText lowercases and collapses whitespace so verbatim matching is
// robust to markdown reflow.
func normalizeText(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}
