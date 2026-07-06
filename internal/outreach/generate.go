package outreach

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/contacts"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

const (
	generateMaxTokens   = 2048
	maxEvidenceInPrompt = 10
	maxExcerptChars     = 600
)

const generateSystemPrompt = `You write concise, evidence-grounded B2B outreach for a seller.

Rules:
- Use ONLY the supplied research evidence. Never invent facts about the prospect.
- Reference concrete observations (their hiring, posts, product, technology) naturally — no generic flattery.
- "evidence_ids" must list the IDs of every evidence item your draft relies on. Drafts citing no evidence are discarded.
- Keep the email under 150 words, the LinkedIn message under 80 words.
- No pricing promises, no guarantees, no pressure tactics.

Respond with JSON only:
{"subject":"...","email_body":"...","linkedin_message":"...","follow_ups":["...","..."],"personalization_notes":["..."],"talking_points":["..."],"evidence_ids":["..."]}`

// generatedDraft is the raw LLM output before verification.
type generatedDraft struct {
	Subject              string   `json:"subject"`
	EmailBody            string   `json:"email_body"`
	LinkedInMessage      string   `json:"linkedin_message"`
	FollowUps            []string `json:"follow_ups"`
	PersonalizationNotes []string `json:"personalization_notes"`
	TalkingPoints        []string `json:"talking_points"`
	EvidenceIDs          []string `json:"evidence_ids"`
}

// promptEvidence is the token-disciplined evidence view sent to the writer.
type promptEvidence struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Excerpt string `json:"excerpt"`
}

// generateDraft runs the single LLM call for one (company, contact) pair.
func generateDraft(
	ctx context.Context,
	provider llm.Provider,
	vendorSummary string,
	report research.ResearchReport,
	contact contacts.Contact,
) (*generatedDraft, *llm.TokenUsage, error) {
	ev := selectEvidence(report, maxEvidenceInPrompt)
	evJSON, _ := json.MarshalIndent(ev, "", " ")

	signals := make([]string, 0, len(report.BuyingSignals))
	for _, s := range report.BuyingSignals {
		signals = append(signals, fmt.Sprintf("%s (evidence: %s)", s.Statement, strings.Join(s.EvidenceIDs, ", ")))
	}

	var sb strings.Builder
	sb.WriteString("Seller:\n" + vendorSummary + "\n\n")
	sb.WriteString("Prospect company: " + report.CompanyName + "\n")
	sb.WriteString("Research summary: " + report.ExecutiveSummary + "\n\n")
	if len(signals) > 0 {
		sb.WriteString("Verified buying signals:\n- " + strings.Join(signals, "\n- ") + "\n\n")
	}
	sb.WriteString(fmt.Sprintf("Recipient: %s, %s (%s)\n\n", contact.Name, contact.Role, contact.Influence))
	sb.WriteString("Research evidence:\n" + string(evJSON) + "\n\n")
	sb.WriteString("Write the outreach package for this recipient.")

	resp, err := provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: generateSystemPrompt,
		UserPrompt:   sb.String(),
		MaxTokens:    generateMaxTokens,
		Temperature:  0.4,
	})
	if err != nil {
		return nil, nil, fmt.Errorf("outreach: generation call: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var draft generatedDraft
	if err := json.Unmarshal([]byte(content), &draft); err != nil {
		return nil, &resp.Usage, fmt.Errorf("outreach: parse generation response: %w", err)
	}
	return &draft, &resp.Usage, nil
}

// selectEvidence orders report evidence best-first (tier, then content
// richness) and returns at most k prompt views.
func selectEvidence(report research.ResearchReport, k int) []promptEvidence {
	recs := make([]research.EvidenceRecord, len(report.Evidence))
	copy(recs, report.Evidence)
	// Reuse the research engine's ordering philosophy: tier first.
	for i := 0; i < len(recs); i++ {
		for j := i + 1; j < len(recs); j++ {
			if less(recs[j], recs[i]) {
				recs[i], recs[j] = recs[j], recs[i]
			}
		}
	}
	if len(recs) > k {
		recs = recs[:k]
	}
	out := make([]promptEvidence, 0, len(recs))
	for _, r := range recs {
		excerpt := r.Snippet
		if excerpt == "" {
			excerpt = r.Markdown
		}
		if len(excerpt) > maxExcerptChars {
			excerpt = excerpt[:maxExcerptChars]
		}
		out = append(out, promptEvidence{ID: r.ID, URL: r.URL, Excerpt: excerpt})
	}
	return out
}

func less(a, b research.EvidenceRecord) bool {
	if a.Tier != b.Tier {
		return a.Tier < b.Tier
	}
	return len(a.Snippet)+len(a.Markdown) > len(b.Snippet)+len(b.Markdown)
}

// verifyDraft applies the deterministic citation gate: every cited evidence ID
// must exist in the research report; at least one valid citation is required.
// Invalid IDs are struck; a draft left with zero citations is rejected.
func verifyDraft(d *generatedDraft, report research.ResearchReport) ([]EvidenceRef, string) {
	if d == nil {
		return nil, "no draft generated"
	}
	if strings.TrimSpace(d.EmailBody) == "" {
		return nil, "empty email body"
	}

	byID := make(map[string]research.EvidenceRecord, len(report.Evidence))
	for _, r := range report.Evidence {
		byID[r.ID] = r
	}

	var refs []EvidenceRef
	seen := make(map[string]bool)
	for _, id := range d.EvidenceIDs {
		rec, ok := byID[id]
		if !ok || seen[id] {
			continue // struck: not part of the verified research record
		}
		seen[id] = true
		excerpt := rec.Snippet
		if len(excerpt) > maxExcerptChars {
			excerpt = excerpt[:maxExcerptChars]
		}
		refs = append(refs, EvidenceRef{EvidenceID: id, URL: rec.URL, Excerpt: excerpt})
	}
	if len(refs) == 0 {
		return nil, "no verifiable evidence citations — draft discarded"
	}
	return refs, ""
}
