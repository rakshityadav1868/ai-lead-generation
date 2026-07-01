package buyer

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/deduplicator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/providers"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type BuyerEligibility struct {
	Category              string   `json:"category"`
	BuyingProbability     string   `json:"buying_probability"`
	CommercialFit         int      `json:"commercial_fit"`
	Confidence            int      `json:"confidence"`
	Reason                string   `json:"reason"`
	SupportingEvidence    []string `json:"supporting_evidence"`
	ContradictingEvidence []string `json:"contradicting_evidence"`
	MissingEvidence       []string `json:"missing_evidence"`
	RecommendedResearch   []string `json:"recommended_research"`
	RecommendedAction     string   `json:"recommended_action"`
}

type llmResponse struct {
	Category              string   `json:"category"`
	BuyingProbability     string   `json:"buying_probability"`
	CommercialFit         int      `json:"commercial_fit"`
	Confidence            int      `json:"confidence"`
	Reason                string   `json:"reason"`
	SupportingEvidence    []string `json:"supporting_evidence"`
	ContradictingEvidence []string `json:"contradicting_evidence"`
	MissingEvidence       []string `json:"missing_evidence"`
	RecommendedResearch   []string `json:"recommended_research"`
	RecommendedAction     string   `json:"recommended_action"`
}

func RunEligibilityReasoning(ctx context.Context, provider llm.Provider, vendorGraph *graph.KnowledgeGraph, marketGraph *graph.KnowledgeGraph, c deduplicator.DeduplicatedCompany, candidateType string, negativeTargets []string, targetDomain string) (BuyerEligibility, error) {
	// 1. Automatic Rejections (Deterministic checks bypass LLM)

	// A. Check if website matches the vendor's target domain
	cleanTarget := normalizeDomain(targetDomain)
	cleanCand := normalizeDomain(c.Website)
	if cleanTarget != "" && cleanCand != "" && cleanCand == cleanTarget {
		return BuyerEligibility{
			Category:          "DIRECT_COMPETITOR",
			BuyingProbability: "NO",
			CommercialFit:     0,
			Confidence:        100,
			Reason:            "Candidate website matches target vendor website",
			RecommendedAction: "REJECT",
		}, nil
	}

	// B. Check if candidate exists inside competitor nodes
	isCompetitor := false
	compNames := []string{}
	if vendorGraph != nil {
		for _, n := range vendorGraph.GetNodesByType(graph.NodeTypeCompetitor) {
			compNames = append(compNames, strings.ToLower(n.Value))
		}
	}
	if marketGraph != nil {
		for _, n := range marketGraph.GetNodesByType(graph.NodeTypeCompetitor) {
			compNames = append(compNames, strings.ToLower(n.Value))
		}
	}
	candNameLower := strings.ToLower(c.Name)
	for _, comp := range compNames {
		if candNameLower == comp || strings.Contains(candNameLower, comp) || strings.Contains(comp, candNameLower) {
			isCompetitor = true
			break
		}
	}
	if isCompetitor {
		return BuyerEligibility{
			Category:          "DIRECT_COMPETITOR",
			BuyingProbability: "NO",
			CommercialFit:     0,
			Confidence:        100,
			Reason:            "Candidate matches a known competitor name in business/market graph",
			RecommendedAction: "REJECT",
		}, nil
	}

	// C. Check if candidate is explicitly marked as competitor/comparison
	if candidateType == "Competitor" || candidateType == "Comparison Website" {
		return BuyerEligibility{
			Category:          "DIRECT_COMPETITOR",
			BuyingProbability: "NO",
			CommercialFit:     0,
			Confidence:        95,
			Reason:            "Deterministic qualification classified the candidate as a competitor/comparison site",
			RecommendedAction: "REJECT",
		}, nil
	}

	// D. Check if primary capability equals vendor capability (Competing Product)
	if marketGraph != nil {
		vendorCaps := []string{}
		for _, n := range marketGraph.GetNodesByType(graph.NodeTypeCapability) {
			vendorCaps = append(vendorCaps, strings.ToLower(n.Value))
		}
		candDesc := strings.ToLower(c.Description)
		for _, capVal := range vendorCaps {
			if strings.Contains(candDesc, "provider of "+capVal) || strings.Contains(candDesc, capVal+" service") || strings.Contains(candDesc, capVal+" platform") {
				return BuyerEligibility{
					Category:          "DIRECT_COMPETITOR",
					BuyingProbability: "NO",
					CommercialFit:     0,
					Confidence:        90,
					Reason:            fmt.Sprintf("Candidate primary product matches vendor capability: %s", capVal),
					RecommendedAction: "REJECT",
				}, nil
			}
		}
	}

	// E. Check negative target list from research profile
	for _, nt := range negativeTargets {
		ntLower := strings.ToLower(nt)
		if ntLower != "" && (candNameLower == ntLower || strings.Contains(candNameLower, ntLower) || strings.Contains(ntLower, candNameLower) || (cleanCand != "" && strings.Contains(cleanCand, ntLower))) {
			return BuyerEligibility{
				Category:          "UNKNOWN",
				BuyingProbability: "NO",
				CommercialFit:     0,
				Confidence:        100,
				Reason:            "Matches negative target from research profile: " + nt,
				RecommendedAction: "REJECT",
			}, nil
		}
	}

	// 2. Call LLM for strategic buyer eligibility reasoning
	if provider == nil {
		// Fallback if no LLM provider is available
		return BuyerEligibility{
			Category:          "POTENTIAL_CUSTOMER",
			BuyingProbability: "YES",
			CommercialFit:     80,
			Confidence:        50,
			Reason:            "No LLM provider; default fallback to potential customer",
			RecommendedAction: "SEND_TO_RESEARCH",
		}, nil
	}

	// Extract vendor details
	vendorName := "Vendor"
	vendorDesc := ""
	if vendorGraph != nil {
		for _, n := range vendorGraph.GetNodesByType(graph.NodeTypeCompany) {
			vendorName = n.Value
			if desc := n.Properties["description"]; desc != "" {
				vendorDesc = desc
			}
			break
		}
	}
	vendorCaps := []string{}
	if marketGraph != nil {
		for _, n := range marketGraph.GetNodesByType(graph.NodeTypeCapability) {
			vendorCaps = append(vendorCaps, n.Value)
		}
	}

	timelineStr := formatTimeline(c.Signals)

	systemPrompt := `You are a senior B2B GTM (Go-To-Market) strategist.
Your task is to analyze whether the candidate company is a potential customer for the vendor's product, or if they are a competitor/partner/other.

Vendor Product Details:
- Name: ` + vendorName + `
- Description: ` + vendorDesc + `
- Key Capabilities: ` + strings.Join(vendorCaps, ", ") + `

Candidate Company Details:
- Name: ` + c.Name + `
- Description: ` + c.Description + `
- Official Website: ` + c.Website + `
- Industry: ` + c.Industry + `
- Discovery Sources: ` + strings.Join(c.DiscoverySources, ", ") + `
- Technologies: ` + strings.Join(c.Technologies, ", ") + `
- Chronological Timeline:
` + timelineStr + `

Analyze the commercial relationship and output a JSON object with the following fields:
{
  "category": "POTENTIAL_CUSTOMER" | "DIRECT_COMPETITOR" | "INDIRECT_COMPETITOR" | "PARTNER" | "ADJACENT_COMPANY" | "SUPPLIER" | "SYSTEM_INTEGRATOR" | "UNKNOWN",
  "buying_probability": "YES" | "LIKELY" | "UNCERTAIN" | "NO",
  "commercial_fit": 0-100 (integer representing how likely they are to become a paying customer. Competitors, platforms selling the same, and partners should have 0-10 fit. Real SaaS/tech companies that build apps requiring vendor capabilities but DO NOT sell this capability should have 80-100),
  "confidence": 0-100,
  "reason": "Explain WHY this company is classified this way, citing specific signals from the timeline.",
  "supporting_evidence": ["Evidence 1", "Evidence 2"],
  "contradicting_evidence": ["Contradiction 1"],
  "missing_evidence": ["Missing Info 1"],
  "recommended_research": ["Research Tip 1"],
  "recommended_action": "SEND_TO_RESEARCH" | "RESEARCH_REQUIRED" | "REJECT"
}

Strategic Rules:
1. Similarity does NOT mean Customer. If the candidate sells the same category of product as the vendor (e.g. Auth0 vs Clerk, both sell Auth), they are a competitor (DIRECT_COMPETITOR) and must be REJECTED (commercial_fit = 0).
2. If the candidate builds software that requires the vendor's product but DOES NOT sell this product, they are a POTENTIAL_CUSTOMER and should have buying_probability "YES"/"LIKELY" and commercial_fit >= 80.
3. Be extremely evidence-backed, using the chronology of signals when available (e.g. Hiring followed by Migration/Expansion).
4. Output ONLY valid JSON.`

	userPrompt := fmt.Sprintf("Candidate: %s\nDescription: %s\nSnippet: %s", c.Name, c.Description, strings.Join(c.Snippets, " | "))

	resp, err := provider.Complete(ctx, llm.CompletionRequest{
		SystemPrompt: systemPrompt,
		UserPrompt:   userPrompt,
		MaxTokens:    400,
		Temperature:  0.1,
	})
	if err != nil {
		return BuyerEligibility{}, err
	}

	content := strings.TrimSpace(resp.Content)
	content = strings.TrimPrefix(content, "```json")
	content = strings.TrimPrefix(content, "```")
	content = strings.TrimSuffix(content, "```")
	content = strings.TrimSpace(content)

	var parsed llmResponse
	if err := json.Unmarshal([]byte(content), &parsed); err != nil || (parsed.Category == "" && parsed.RecommendedAction == "") {
		// If unmarshalling fails or is empty, do a best effort fallback
		reasonMsg := "empty or invalid schema"
		if err != nil {
			reasonMsg = err.Error()
		}
		return BuyerEligibility{
			Category:          "UNKNOWN",
			BuyingProbability: "UNCERTAIN",
			CommercialFit:     50,
			Confidence:        20,
			Reason:            "Failed to parse LLM response: " + reasonMsg,
			RecommendedAction: "RESEARCH_REQUIRED",
		}, nil
	}

	// Post-processing overrides/calibration for safety
	catUpper := strings.ToUpper(parsed.Category)
	probUpper := strings.ToUpper(parsed.BuyingProbability)
	actionUpper := strings.ToUpper(parsed.RecommendedAction)

	// Action Mapping overrides based on BuyingProbability
	if probUpper == "YES" || probUpper == "LIKELY" {
		actionUpper = "SEND_TO_RESEARCH"
	} else if probUpper == "UNCERTAIN" {
		actionUpper = "RESEARCH_REQUIRED"
	} else if probUpper == "NO" {
		actionUpper = "REJECT"
		if parsed.CommercialFit > 10 {
			parsed.CommercialFit = 0
		}
	}

	// Ensure direct competitors must be rejected
	if catUpper == "DIRECT_COMPETITOR" || parsed.CommercialFit < 20 || probUpper == "NO" {
		actionUpper = "REJECT"
		if parsed.CommercialFit > 10 {
			parsed.CommercialFit = 0
		}
	}

	return BuyerEligibility{
		Category:              catUpper,
		BuyingProbability:     probUpper,
		CommercialFit:         parsed.CommercialFit,
		Confidence:            parsed.Confidence,
		Reason:                parsed.Reason,
		SupportingEvidence:    parsed.SupportingEvidence,
		ContradictingEvidence: parsed.ContradictingEvidence,
		MissingEvidence:       parsed.MissingEvidence,
		RecommendedResearch:   parsed.RecommendedResearch,
		RecommendedAction:     actionUpper,
	}, nil
}

func normalizeDomain(urlStr string) string {
	s := strings.ToLower(urlStr)
	if idx := strings.Index(s, "://"); idx >= 0 {
		s = s[idx+3:]
	}
	if idx := strings.Index(s, "/"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimPrefix(s, "www.")
	return s
}

func formatTimeline(signals []providers.SignalInfo) string {
	if len(signals) == 0 {
		return "No timeline signals available."
	}
	months := map[string]int{
		"jan": 1, "january": 1, "feb": 2, "february": 2, "mar": 3, "march": 3, "apr": 4, "april": 4,
		"may": 5, "jun": 6, "june": 6, "jul": 7, "july": 7, "aug": 8, "august": 8, "sep": 9, "september": 9,
		"oct": 10, "october": 10, "nov": 11, "november": 11, "dec": 12, "december": 12,
	}
	sort.Slice(signals, func(i, j int) bool {
		valI := getMonthVal(signals[i].Date, months)
		valJ := getMonthVal(signals[j].Date, months)
		return valI < valJ
	})

	var lines []string
	for _, sig := range signals {
		lines = append(lines, fmt.Sprintf("- %s: %s (Type: %s)", sig.Date, sig.Description, sig.Type))
	}
	return strings.Join(lines, "\n")
}

func getMonthVal(dateStr string, months map[string]int) int {
	dateStr = strings.ToLower(dateStr)
	for m, val := range months {
		if strings.Contains(dateStr, m) {
			return val
		}
	}
	return 99
}
