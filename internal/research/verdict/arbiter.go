// Package verdict holds the single per-company LLM touchpoint (the
// investment-committee arbiter) and the deterministic citation verifier that
// polices its output. No claim survives without verifiable evidence.
package verdict

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

const arbiterPromptVersion = "committee-v1"

const arbiterSystemPrompt = `You are an investment committee reviewing whether a company matches an Ideal Customer Profile (ICP).

Rules you must follow:
- The ICP provided is the single source of truth. Never redefine, extend, or relax it.
- Use ONLY the evidence records provided. Every claim you make MUST cite evidence ids from the provided list.
- Required dimensions are: Business model, Industry, Employee size (scale), and Geography. If these required dimensions match the ICP and no disqualifying/negative evidence exists, you should recommend APPROVE.
- Optional dimensions are: Website, Technologies, Recent hiring, Funding, Blog, Leadership, and Posts. Missing evidence for these optional dimensions should NOT block approval or cause a REJECT recommendation. If evidence is missing for optional dimensions, mark them as 'unknown' and continue.
- A missing website alone should NEVER reject a company or cause a REJECT recommendation.
- Never output confidence numbers or scores. You provide arguments and citations; the system computes confidence.
- Default recommendation is REJECT if there is a mismatch on required dimensions or hard negative evidence. Recommend APPROVE if the required dimensions are satisfied, fit is strong, and there is no disqualifying/negative evidence.

Your output MUST be a single, valid JSON object with this exact schema:
{
  "executive_summary": "3-5 sentence analyst summary of who this company is and whether they fit",
  "dimension_assessments": [
    {"dimension": "identity|scale|geography|industry|business_model|technology|pain|buying_signal",
     "assessment": "aligned|misaligned|unknown",
     "claim": "one sentence",
     "evidence_ids": ["ev_..."]}
  ],
  "buying_signals": [{"statement": "string", "evidence_ids": ["ev_..."]}],
  "negative_signals": [{"statement": "string", "evidence_ids": ["ev_..."]}],
  "risks": ["string"],
  "open_questions": ["string"],
  "rejection_arguments": [{"statement": "string", "evidence_ids": ["ev_..."]}],
  "approval_argument": {"statement": "string", "evidence_ids": ["ev_..."]},
  "recommendation": "REJECT" | "APPROVE"
}

Omit "approval_argument" entirely when recommending REJECT.
DO NOT wrap output in markdown code blocks. Return raw JSON text only.`

// Assessment is the parsed committee output.
type Assessment struct {
	ExecutiveSummary     string                      `json:"executive_summary"`
	DimensionAssessments []DimensionClaim            `json:"dimension_assessments"`
	BuyingSignals        []research.CitedStatement   `json:"buying_signals"`
	NegativeSignals      []research.CitedStatement   `json:"negative_signals"`
	Risks                []string                    `json:"risks"`
	OpenQuestions        []string                    `json:"open_questions"`
	RejectionArguments   []research.CitedStatement   `json:"rejection_arguments"`
	ApprovalArgument     *research.CitedStatement    `json:"approval_argument,omitempty"`
	Recommendation       string                      `json:"recommendation"`
	Usage                llm.TokenUsage              `json:"-"`
}

// DimensionClaim is a per-dimension committee judgement.
type DimensionClaim struct {
	Dimension   string   `json:"dimension"`
	Assessment  string   `json:"assessment"`
	Claim       string   `json:"claim"`
	EvidenceIDs []string `json:"evidence_ids"`
}

// Arbiter is the committee seam - the only per-company LLM call.
type Arbiter interface {
	Assess(ctx context.Context, d research.CompanyDossier, icp ltypes.PlannerStrategy,
		findings []research.Finding, topEvidence []research.EvidenceRecord) (*Assessment, error)
}

// LLMArbiter is the production Arbiter.
type LLMArbiter struct {
	provider llm.Provider
}

// NewLLMArbiter creates an LLMArbiter.
func NewLLMArbiter(provider llm.Provider) *LLMArbiter {
	return &LLMArbiter{provider: provider}
}

// Assess runs the committee over the dossier, ICP, findings, and evidence.
func (a *LLMArbiter) Assess(
	ctx context.Context,
	d research.CompanyDossier,
	icp ltypes.PlannerStrategy,
	findings []research.Finding,
	topEvidence []research.EvidenceRecord,
) (*Assessment, error) {
	payload := struct {
		ICP struct {
			Business ltypes.BusinessUnderstanding `json:"business_understanding"`
			Customer ltypes.CustomerUnderstanding `json:"customer_understanding"`
		} `json:"icp"`
		Company  research.CompanyDossier    `json:"company"`
		Findings []research.Finding         `json:"deterministic_findings"`
		Evidence []promptEvidence           `json:"evidence"`
	}{}
	payload.ICP.Business = icp.BusinessUnderstanding
	payload.ICP.Customer = icp.CustomerUnderstanding
	payload.Company = slimDossier(d)
	payload.Findings = findings
	payload.Evidence = toPromptEvidence(topEvidence)

	userPrompt, _ := json.Marshal(payload)

	resp, err := a.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: arbiterSystemPrompt,
		UserPrompt:   string(userPrompt),
		MaxTokens:    3000,
		Temperature:  0.1,
	})
	if err != nil {
		return nil, fmt.Errorf("verdict: committee call: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var assessment Assessment
	if err := json.Unmarshal([]byte(content), &assessment); err != nil {
		return nil, fmt.Errorf("verdict: parse committee response: %w (content was: %q)", err, content)
	}
	assessment.Usage = resp.Usage
	return &assessment, nil
}

// promptEvidence is the token-disciplined evidence view sent to the committee.
type promptEvidence struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Tier    int    `json:"tier"`
	Title   string `json:"title,omitempty"`
	Excerpt string `json:"excerpt"`
}

const maxExcerpt = 1200

func toPromptEvidence(ev []research.EvidenceRecord) []promptEvidence {
	out := make([]promptEvidence, 0, len(ev))
	for _, rec := range ev {
		excerpt := rec.Markdown
		if excerpt == "" {
			excerpt = rec.Snippet
		}
		if len(excerpt) > maxExcerpt {
			excerpt = excerpt[:maxExcerpt]
		}
		out = append(out, promptEvidence{ID: rec.ID, URL: rec.URL, Tier: int(rec.Tier), Title: rec.Title, Excerpt: excerpt})
	}
	return out
}

// slimDossier strips bulky evidence from the dossier for the prompt.
func slimDossier(d research.CompanyDossier) research.CompanyDossier {
	d.DiscoveryEvidence = nil
	return d
}

// RankEvidence orders evidence best-first (tier, then richer content) and
// returns at most k records - the committee's token budget.
func RankEvidence(ev []research.EvidenceRecord, k int) []research.EvidenceRecord {
	sorted := make([]research.EvidenceRecord, len(ev))
	copy(sorted, ev)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].Tier != sorted[j].Tier {
			return sorted[i].Tier < sorted[j].Tier
		}
		return len(sorted[i].Markdown) > len(sorted[j].Markdown)
	})
	if k > 0 && len(sorted) > k {
		sorted = sorted[:k]
	}
	return sorted
}
