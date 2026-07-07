package icprules

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

const compilerPromptVersion = "icp-rules-v1"

const compilerSystemPrompt = `You are an ICP Rule Compiler for a B2B research engine.
You receive an Ideal Customer Profile (ICP) written in prose and must compile it into a deterministic, machine-evaluable rule set.
You must NOT invent constraints that are not stated or clearly implied by the ICP. You must NOT relax constraints that are stated.

Compilation rules:
- employee_ranges: parse every employee-size range mentioned (e.g. "11-50, 51-200" → two ranges). Use max=0 for open-ended ("1000+").
- geographies.allow: lowercase location keywords including common variants (e.g. "united states","usa","us","canada","uk","united kingdom","germany"). Leave empty if the ICP has no geographic constraint (e.g. if the targeting is unrestricted, such as "Global", "Worldwide", "International", "Any Geography", "No Geographic Restriction", or "Global, English-speaking").
- geographies.block: locations the ICP explicitly excludes.
- industries.allow / industries.block: lowercase industry keywords from the ICP and negative targets.
- business_models.allow / business_models.block: lowercase business-model keywords. Always include stated exclusions (e.g. "agency","consultancy","university") in block.
- technologies: lowercase technology/integration keywords worth verifying on a candidate.
- funding_stages: lowercase funding stages if the ICP names them.
- negative_keywords: lowercase disqualifying phrases from the negative targets list.
- required_dimensions: subset of ["identity","scale","geography","industry","business_model","technology","pain","buying_signal"] that the ICP actually constrains. Always include "identity" and "business_model".

Your output MUST be a single, valid JSON object with this exact schema:
{
  "employee_ranges": [{"min": 11, "max": 200}],
  "geographies": {"allow": ["string"], "block": ["string"]},
  "industries": {"allow": ["string"], "block": ["string"]},
  "business_models": {"allow": ["string"], "block": ["string"]},
  "technologies": ["string"],
  "funding_stages": ["string"],
  "negative_keywords": ["string"],
  "required_dimensions": ["identity", "business_model"]
}

DO NOT wrap output in markdown code blocks. Return raw JSON text only.`

// Compiler turns the planner ICP into a RuleSet with one cached LLM call.
type Compiler struct {
	provider llm.Provider
}

// NewCompiler creates a Compiler.
func NewCompiler(provider llm.Provider) *Compiler {
	return &Compiler{provider: provider}
}

// Compile returns the RuleSet for the given plan, loading from cache when the
// ICP hash is unchanged. Market-graph negative_target nodes are merged in
// deterministically regardless of what the LLM returns.
func (c *Compiler) Compile(
	ctx context.Context,
	plan *ltypes.PlannerStrategy,
	marketGraph *graph.KnowledgeGraph,
	stateDir string,
) (*RuleSet, bool, error) {
	hash := ICPHash(plan)

	negativeTargets := collectNegativeTargets(marketGraph)

	if cached, err := LoadCached(stateDir, hash); err == nil && cached != nil {
		mergeNegativeTargets(cached, negativeTargets)
		return cached, true, nil
	}

	icpPayload := struct {
		Business        ltypes.BusinessUnderstanding `json:"business_understanding"`
		Customer        ltypes.CustomerUnderstanding `json:"customer_understanding"`
		Dimensions      ltypes.DiscoveryDimensions   `json:"discovery_dimensions"`
		NegativeTargets []string                     `json:"negative_targets"`
	}{plan.BusinessUnderstanding, plan.CustomerUnderstanding, plan.DiscoveryDimensions, negativeTargets}
	userPrompt, _ := json.MarshalIndent(icpPayload, "", "  ")

	resp, err := c.provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: compilerSystemPrompt,
		UserPrompt:   string(userPrompt),
		MaxTokens:    2000,
		Temperature:  0.0,
	})
	if err != nil {
		return nil, false, fmt.Errorf("icprules: compile: %w", err)
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var rs RuleSet
	if err := json.Unmarshal([]byte(content), &rs); err != nil {
		return nil, false, fmt.Errorf("icprules: parse compiled ruleset: %w (content was: %q)", err, content)
	}

	rs.Geographies.Allow = cleanGeographies(rs.Geographies.Allow)

	rs.ICPHash = hash
	rs.CompiledAt = time.Now().UTC()
	rs.PromptVersion = compilerPromptVersion
	rs.Model = resp.Usage.Model
	if len(rs.RequiredDimensions) == 0 {
		rs.RequiredDimensions = []string{"identity", "business_model"}
	}
	mergeNegativeTargets(&rs, negativeTargets)

	if err := rs.Save(stateDir); err != nil {
		return nil, false, fmt.Errorf("icprules: cache ruleset: %w", err)
	}
	return &rs, false, nil
}

// collectNegativeTargets extracts negative_target node values from the Market Graph.
func collectNegativeTargets(marketGraph *graph.KnowledgeGraph) []string {
	if marketGraph == nil {
		return nil
	}
	var out []string
	for _, n := range marketGraph.GetNodesByType(graph.NodeTypeNegativeTarget) {
		v := strings.ToLower(strings.TrimSpace(n.Value))
		if v != "" {
			out = append(out, v)
		}
	}
	return out
}

// mergeNegativeTargets deterministically unions market-graph negative targets
// into the rule set (belt and braces on top of the LLM compilation).
func mergeNegativeTargets(rs *RuleSet, targets []string) {
	seen := make(map[string]bool, len(rs.NegativeKeywords))
	for _, kw := range rs.NegativeKeywords {
		seen[strings.ToLower(kw)] = true
	}
	for _, t := range targets {
		if !seen[t] {
			rs.NegativeKeywords = append(rs.NegativeKeywords, t)
			seen[t] = true
		}
	}
}

// cleanGeographies filters out global/unrestricted keywords from the allowed geography list.
// If the list becomes empty after removing unrestricted keywords, it returns an empty slice,
// allowing all geographies.
func cleanGeographies(allow []string) []string {
	var cleaned []string
	isUnrestricted := false
	for _, rawKw := range allow {
		kw := strings.ToLower(strings.TrimSpace(rawKw))
		if kw == "global" || kw == "worldwide" || kw == "international" || 
			kw == "any geography" || kw == "no geographic restriction" || 
			kw == "any" || kw == "unrestricted" || kw == "english-speaking" {
			isUnrestricted = true
			continue
		}
		cleaned = append(cleaned, rawKw)
	}
	if isUnrestricted && len(cleaned) == 0 {
		return []string{}
	}
	return cleaned
}
