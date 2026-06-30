package qualifier

import (
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/deduplicator"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/planner"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

type PriorityType string

const (
	PriorityHigh   PriorityType = "HIGH"
	PriorityMedium PriorityType = "MEDIUM"
	PriorityLow    PriorityType = "LOW"
	PriorityReject PriorityType = "REJECT"
)

type TraceEvidence struct {
	Value       string `json:"value"`
	MatchedFrom string `json:"matched_from"`
	Evidence    string `json:"evidence"`
}

type ScoreBreakdown struct {
	IndustryMatch         int `json:"industry_match"`
	ICPMatch              int `json:"icp_match"`
	CapabilityMatch       int `json:"capability_match"`
	BuyingTriggerMatch    int `json:"buying_trigger_match"`
	TechnologyMatch       int `json:"technology_match"`
	MetadataQuality       int `json:"metadata_quality"`
	ProviderConfidence    int `json:"provider_confidence"`
	CompetitorPenalty     int `json:"competitor_penalty"`
	NegativeTargetPenalty int `json:"negative_target_penalty"`
}

type CandidateClassification struct {
	CandidateType            string `json:"candidate_type"`
	ClassificationConfidence int    `json:"classification_confidence"`
	ClassificationEvidence   string `json:"classification_evidence"`
	ClassificationReason     string `json:"classification_reason"`
}

type IndustryTaxonomy struct {
	Industry      string `json:"industry"`
	Confidence    int    `json:"confidence"`
	Evidence      string `json:"evidence"`
	MatchedSource string `json:"matched_source"`
}

type DetailedConfidence struct {
	CandidateConfidence int      `json:"candidate_confidence"`
	MetadataScore       int      `json:"metadata_score"`
	AuthorityScore      int      `json:"authority_score"`
	ConsistencyScore    int      `json:"consistency_score"`
	CoverageScore       int      `json:"coverage_score"`
	SourceCount         int      `json:"source_count"`
	MissingChecklist    []string `json:"missing_checklist"`
}

type QualificationResult struct {
	OpportunityScore     int                     `json:"opportunity_score"`
	ScoreBreakdown       ScoreBreakdown          `json:"score_breakdown"`
	CandidateConfidence  int                     `json:"candidate_confidence"`
	Priority             PriorityType            `json:"priority"`
	Status               string                  `json:"discovery_status"`
	QualificationVersion string                  `json:"qualification_version"`
	Classification       CandidateClassification `json:"classification"`
	PrimaryIndustry      string                  `json:"primary_industry"`
	SecondaryIndustries  []string                `json:"secondary_industries"`
	IndustryConfidence   int                     `json:"industry_confidence"`
	IndustryEvidence     []IndustryTaxonomy      `json:"industry_evidence"`
	ConfidenceDetails    DetailedConfidence      `json:"confidence_details"`
	ResearchDifficulty   string                  `json:"research_difficulty"`
	IndustryMatch        int                     `json:"industry_match"`
	ICPMatch             int                     `json:"icp_match"`
	CapabilityMatch      int                     `json:"capability_match"`
	TechnologyMatch      int                     `json:"technology_match"`
	BuyingTriggerMatch   int                     `json:"buying_trigger_match"`
	MetadataQuality      int                     `json:"metadata_quality"`
	ProviderConfidence   int                     `json:"provider_confidence"`
	MatchedCapabilities  []TraceEvidence         `json:"matched_capabilities"`
	MatchedBuyingTriggers []TraceEvidence        `json:"matched_buying_triggers"`
	MatchedTechnologies  []TraceEvidence         `json:"matched_technologies"`
	MatchedIndustries    []string                `json:"matched_industries"`
	MatchedICPDimensions []string                `json:"matched_icp_dimensions"`
	NegativeMatches      []string                `json:"negative_matches"`
	MissingInformation   []string                `json:"missing_information"`
	SelectionReasons     []string                `json:"selection_reasons"`
	RejectionReasons     []string                `json:"rejection_reasons"`
}

func Qualify(c deduplicator.DeduplicatedCompany, profile planner.ResearchProfile, g *graph.KnowledgeGraph, targetDomain string) QualificationResult {
	res := QualificationResult{
		Status:               "QUEUED_FOR_RESEARCH",
		QualificationVersion: "v1.0",
		MatchedCapabilities:  []TraceEvidence{},
		MatchedBuyingTriggers: []TraceEvidence{},
		MatchedTechnologies:  []TraceEvidence{},
		MatchedIndustries:    []string{},
		MatchedICPDimensions: []string{},
		NegativeMatches:      []string{},
		MissingInformation:   []string{},
		SelectionReasons:     []string{},
		RejectionReasons:     []string{},
	}

	// 1. Build aggregated searchable text blob
	var textParts []string
	if c.Name != "" {
		textParts = append(textParts, "Company: "+c.Name)
	}
	if c.Description != "" {
		textParts = append(textParts, "Description: "+c.Description)
	}
	if c.Industry != "" {
		textParts = append(textParts, "Industry: "+c.Industry)
	}
	if c.Funding != "" {
		textParts = append(textParts, "Funding: "+c.Funding)
	}
	if c.Employees != "" {
		textParts = append(textParts, "Employees: "+c.Employees)
	}
	if c.Location != "" {
		textParts = append(textParts, "Location: "+c.Location)
	}
	textBlob := strings.Join(textParts, " | ")
	textBlobLower := strings.ToLower(textBlob)

	// Candidate Type Classification
	res.Classification = classifyCandidate(c, textBlob, textBlobLower)

	// Fine-Grained Industry Taxonomy Mapping
	res.IndustryEvidence = classifyIndustryTaxonomy(c, textBlob, textBlobLower)
	if len(res.IndustryEvidence) > 0 {
		maxIdx := 0
		for idx, tax := range res.IndustryEvidence {
			if tax.Confidence > res.IndustryEvidence[maxIdx].Confidence {
				maxIdx = idx
			}
		}
		res.PrimaryIndustry = res.IndustryEvidence[maxIdx].Industry
		res.IndustryConfidence = res.IndustryEvidence[maxIdx].Confidence
		for idx, tax := range res.IndustryEvidence {
			if idx != maxIdx {
				res.SecondaryIndustries = append(res.SecondaryIndustries, tax.Industry)
			}
		}
	}

	// Helper to find match and return match source
	findMatch := func(term string) (bool, string, string) {
		if term == "" {
			return false, "", ""
		}
		termLower := strings.ToLower(term)
		if idx := strings.Index(textBlobLower, termLower); idx >= 0 {
			// Extract context snippet
			start := idx - 45
			if start < 0 {
				start = 0
			}
			end := idx + len(term) + 45
			if end > len(textBlob) {
				end = len(textBlob)
			}
			snippet := textBlob[start:end]
			if start > 0 {
				snippet = "..." + snippet
			}
			if end < len(textBlob) {
				snippet = snippet + "..."
			}

			// Decide source
			matchedFrom := "description"
			if strings.Contains(strings.ToLower(c.Name), termLower) {
				matchedFrom = "company_name"
			} else if strings.Contains(strings.ToLower(c.Industry), termLower) {
				matchedFrom = "industry"
			}
			return true, matchedFrom, strings.TrimSpace(snippet)
		}
		return false, "", ""
	}

	// ── 2. Industry Match (20%) ────────────────────────────────────────────────
	indScore := 0
	matchedInds := make(map[string]bool)

	// Compare against profile primary industries
	for _, ind := range profile.PrimaryIndustries {
		if ind == "" {
			continue
		}
		indLower := strings.ToLower(ind)
		candIndLower := strings.ToLower(c.Industry)
		if strings.Contains(candIndLower, indLower) ||
			strings.Contains(indLower, candIndLower) ||
			strings.Contains(textBlobLower, indLower) {
			if !matchedInds[ind] {
				matchedInds[ind] = true
				res.MatchedIndustries = append(res.MatchedIndustries, ind)
				indScore += 50
			}
		}
	}
	// Compare against profile secondary industries
	for _, ind := range profile.SecondaryIndustries {
		if ind == "" {
			continue
		}
		indLower := strings.ToLower(ind)
		candIndLower := strings.ToLower(c.Industry)
		if strings.Contains(candIndLower, indLower) ||
			strings.Contains(indLower, candIndLower) ||
			strings.Contains(textBlobLower, indLower) {
			if !matchedInds[ind] {
				matchedInds[ind] = true
				res.MatchedIndustries = append(res.MatchedIndustries, ind)
				indScore += 25
			}
		}
	}
	// Direct industry nodes from graph
	for _, node := range g.GetNodesByType(graph.NodeTypeIndustry) {
		if node.Value == "" {
			continue
		}
		nodeValLower := strings.ToLower(node.Value)
		candIndLower := strings.ToLower(c.Industry)
		if strings.Contains(candIndLower, nodeValLower) ||
			strings.Contains(nodeValLower, candIndLower) ||
			strings.Contains(textBlobLower, nodeValLower) {
			if !matchedInds[node.Value] {
				matchedInds[node.Value] = true
				res.MatchedIndustries = append(res.MatchedIndustries, node.Value)
				indScore += 50
			}
		}
	}
	if indScore > 100 {
		indScore = 100
	}
	res.IndustryMatch = indScore
	if indScore >= 50 {
		res.SelectionReasons = append(res.SelectionReasons, "Matches target industry")
	}

	// ── 3. ICP Match (25%) ────────────────────────────────────────────────────
	icpScore := 0
	// Employee Size Match
	sizeMatched := false
	if c.Employees != "" {
		for _, rangeStr := range profile.EmployeeSizeRanges {
			if strings.Contains(c.Employees, rangeStr) || strings.Contains(rangeStr, c.Employees) {
				sizeMatched = true
				break
			}
		}
	}
	if sizeMatched {
		icpScore += 30
		res.MatchedICPDimensions = append(res.MatchedICPDimensions, "employee_size")
	} else if c.Employees == "" {
		res.MissingInformation = append(res.MissingInformation, "Unknown employee count")
	}

	// Funding Stage Match
	fundingMatched := false
	if c.Funding != "" {
		for _, f := range profile.BuyingTriggerHints {
			if strings.Contains(strings.ToLower(c.Funding), strings.ToLower(f)) {
				fundingMatched = true
				break
			}
		}
		if strings.Contains(strings.ToLower(c.Funding), "seed") ||
			strings.Contains(strings.ToLower(c.Funding), "series") ||
			strings.Contains(strings.ToLower(c.Funding), "venture") {
			fundingMatched = true
		}
	}
	if fundingMatched {
		icpScore += 25
		res.MatchedICPDimensions = append(res.MatchedICPDimensions, "funding_stage")
	} else if c.Funding == "" {
		res.MissingInformation = append(res.MissingInformation, "Unknown funding stage")
	}

	// Business Model Match
	modelMatched := false
	hasSaaSHint := false
	for _, bm := range profile.BusinessModels {
		if strings.Contains(strings.ToLower(bm), "saas") || strings.Contains(strings.ToLower(bm), "b2b") {
			hasSaaSHint = true
			break
		}
	}
	if len(profile.BusinessModels) > 0 {
		for _, bm := range profile.BusinessModels {
			if bm == "" {
				continue
			}
			if strings.Contains(textBlobLower, strings.ToLower(bm)) {
				modelMatched = true
				break
			}
		}
	}
	// Fallback/implicit SaaS matcher
	if !modelMatched && (hasSaaSHint || len(profile.BusinessModels) == 0) {
		saasTerms := []string{"saas", "software", "api", "platform", "service", "tool", "sdk", "developer", "startup", "b2b"}
		for _, term := range saasTerms {
			if strings.Contains(textBlobLower, term) {
				modelMatched = true
				break
			}
		}
	}
	if modelMatched {
		icpScore += 25
		res.MatchedICPDimensions = append(res.MatchedICPDimensions, "business_model")
	}

	// Region / Location Match
	regionMatched := false
	if c.Location != "" {
		for _, r := range profile.Regions {
			rLower := strings.ToLower(r)
			locLower := strings.ToLower(c.Location)
			if strings.Contains(locLower, rLower) {
				regionMatched = true
				break
			}
			// Mapping North America
			if rLower == "north america" || rLower == "us" || rLower == "usa" || rLower == "united states" {
				naTerms := []string{"united states", "usa", "us", "sf", "ca", "san francisco", "new york", "ny", "canada"}
				for _, nat := range naTerms {
					if strings.Contains(locLower, nat) {
						regionMatched = true
						break
					}
				}
			}
			// Mapping Europe
			if rLower == "europe" || rLower == "eu" || rLower == "uk" || rLower == "united kingdom" {
				euTerms := []string{"europe", "eu", "uk", "united kingdom", "germany", "france", "london", "berlin", "paris"}
				for _, eut := range euTerms {
					if strings.Contains(locLower, eut) {
						regionMatched = true
						break
					}
				}
			}
			if regionMatched {
				break
			}
		}
	}
	if regionMatched {
		icpScore += 20
		res.MatchedICPDimensions = append(res.MatchedICPDimensions, "region")
	} else if c.Location == "" {
		res.MissingInformation = append(res.MissingInformation, "Unknown region")
	}

	if icpScore > 100 {
		icpScore = 100
	}
	res.ICPMatch = icpScore
	if icpScore >= 75 {
		res.SelectionReasons = append(res.SelectionReasons, "Matches primary ICP dimensions")
	}

	// ── 4. Capability Match (20%) ─────────────────────────────────────────────
	capScore := 0
	capabilities := g.GetNodesByType(graph.NodeTypeCapability)
	matchedCaps := make(map[string]bool)

	for _, capNode := range capabilities {
		if ok, source, evidence := findMatch(capNode.Value); ok {
			matchedCaps[strings.ToLower(capNode.Value)] = true
			res.MatchedCapabilities = append(res.MatchedCapabilities, TraceEvidence{
				Value:       capNode.Value,
				MatchedFrom: source,
				Evidence:    evidence,
			})
			capScore += 25
		}
	}
	// Also match against profile keywords
	for _, kw := range profile.Keywords {
		if kw == "" || matchedCaps[strings.ToLower(kw)] {
			continue
		}
		if ok, source, evidence := findMatch(kw); ok {
			matchedCaps[strings.ToLower(kw)] = true
			res.MatchedCapabilities = append(res.MatchedCapabilities, TraceEvidence{
				Value:       kw,
				MatchedFrom: source,
				Evidence:    evidence,
			})
			capScore += 25
		}
	}
	if capScore > 100 {
		capScore = 100
	}
	res.CapabilityMatch = capScore
	if capScore >= 50 {
		res.SelectionReasons = append(res.SelectionReasons, "Strong capability overlap")
	}

	// ── 5. Buying Trigger Match (15%) ─────────────────────────────────────────
	triggerScore := 0
	triggers := g.GetNodesByType(graph.NodeTypeBuyingTrigger)
	matchedTriggers := make(map[string]bool)

	for _, trigNode := range triggers {
		if ok, source, evidence := findMatch(trigNode.Value); ok {
			matchedTriggers[strings.ToLower(trigNode.Value)] = true
			res.MatchedBuyingTriggers = append(res.MatchedBuyingTriggers, TraceEvidence{
				Value:       trigNode.Value,
				MatchedFrom: source,
				Evidence:    evidence,
			})
			triggerScore += 35
		}
	}
	// Also match against profile buying trigger hints
	for _, hint := range profile.BuyingTriggerHints {
		if hint == "" || matchedTriggers[strings.ToLower(hint)] {
			continue
		}
		// 1. Direct phrase match
		if ok, source, evidence := findMatch(hint); ok {
			matchedTriggers[strings.ToLower(hint)] = true
			res.MatchedBuyingTriggers = append(res.MatchedBuyingTriggers, TraceEvidence{
				Value:       hint,
				MatchedFrom: source,
				Evidence:    evidence,
			})
			triggerScore += 35
			continue
		}
		// 2. Sub-term semantic fallback checks (e.g. "Tavily", "hiring", "funding")
		hintLower := strings.ToLower(hint)
		keyTerms := []string{"tavily", "hiring", "hire", "funding", "seed", "series", "replace", "build", "api"}
		for _, term := range keyTerms {
			if strings.Contains(hintLower, term) && strings.Contains(textBlobLower, term) {
				// Find matching snippet containing the term
				if ok, source, evidence := findMatch(term); ok {
					matchedTriggers[strings.ToLower(hint)] = true
					res.MatchedBuyingTriggers = append(res.MatchedBuyingTriggers, TraceEvidence{
						Value:       hint,
						MatchedFrom: source,
						Evidence:    evidence,
					})
					triggerScore += 35
					break
				}
			}
		}
	}
	if triggerScore > 100 {
		triggerScore = 100
	}
	res.BuyingTriggerMatch = triggerScore
	if triggerScore >= 35 {
		res.SelectionReasons = append(res.SelectionReasons, "Active buying triggers detected")
	}

	// ── 6. Technology Match (10%) ─────────────────────────────────────────────
	techScore := 0
	techs := g.GetNodesByType(graph.NodeTypeTechnology)
	matchedTechs := make(map[string]bool)

	for _, techNode := range techs {
		if ok, source, evidence := findMatch(techNode.Value); ok {
			matchedTechs[strings.ToLower(techNode.Value)] = true
			res.MatchedTechnologies = append(res.MatchedTechnologies, TraceEvidence{
				Value:       techNode.Value,
				MatchedFrom: source,
				Evidence:    evidence,
			})
			techScore += 25
		}
	}
	// Also match profile technologies
	for _, tech := range profile.Technologies {
		if tech == "" || matchedTechs[strings.ToLower(tech)] {
			continue
		}
		if ok, source, evidence := findMatch(tech); ok {
			matchedTechs[strings.ToLower(tech)] = true
			res.MatchedTechnologies = append(res.MatchedTechnologies, TraceEvidence{
				Value:       tech,
				MatchedFrom: source,
				Evidence:    evidence,
			})
			techScore += 25
		}
	}
	// Fallback/standard tech stack matches if graph has none
	if len(techs) == 0 && len(profile.Technologies) == 0 {
		stdTechs := []string{"OpenAI", "Anthropic", "LangGraph", "CrewAI", "Supabase", "Pinecone", "Milvus", "Qdrant"}
		for _, st := range stdTechs {
			if ok, source, evidence := findMatch(st); ok {
				res.MatchedTechnologies = append(res.MatchedTechnologies, TraceEvidence{
					Value:       st,
					MatchedFrom: source,
					Evidence:    evidence,
				})
				techScore += 25
			}
		}
	}
	if techScore > 100 {
		techScore = 100
	}
	res.TechnologyMatch = techScore
	if len(res.MatchedTechnologies) == 0 {
		res.MissingInformation = append(res.MissingInformation, "Unknown technology stack")
	} else if techScore >= 50 {
		res.SelectionReasons = append(res.SelectionReasons, "Uses compatible modern AI technologies")
	}

	// ── 7. Metadata Quality (5%) ──────────────────────────────────────────────
	metaScore := 0
	if c.Website != "" {
		metaScore += 20
	}
	if c.Description != "" {
		metaScore += 20
	}
	if c.Industry != "" {
		metaScore += 15
	}
	if c.Employees != "" {
		metaScore += 15
	}
	if c.Funding != "" {
		metaScore += 15
	}
	if c.Location != "" {
		metaScore += 15
	}
	res.MetadataQuality = metaScore

	// ── 8. Provider Confidence (5%) ───────────────────────────────────────────
	res.ProviderConfidence = int(c.Confidence * 100)

	// ── 9. Competitor & Negative Target Checks ────────────────────────────────
	isCompetitor := false
	cleanTargetName := strings.ToLower(c.Name)

	// Direct targetDomain matching
	cleanTargetDomain := strings.ToLower(strings.TrimPrefix(targetDomain, "www."))
	cleanCandidateWebsite := strings.ToLower(strings.TrimPrefix(c.Website, "https://"))
	cleanCandidateWebsite = strings.ToLower(strings.TrimPrefix(cleanCandidateWebsite, "http://"))
	cleanCandidateWebsite = strings.ToLower(strings.TrimPrefix(cleanCandidateWebsite, "www."))

	if cleanCandidateWebsite != "" && strings.HasPrefix(cleanCandidateWebsite, cleanTargetDomain) {
		isCompetitor = true
		res.RejectionReasons = append(res.RejectionReasons, "Matches target vendor domain ("+targetDomain+")")
	}

	// Iterate through graph companies to find competitor nodes
	hasReplacementTriggers := false
	for _, trig := range triggers {
		trigVal := strings.ToLower(trig.Value)
		if strings.Contains(trigVal, "replace") || strings.Contains(trigVal, "versus") ||
			strings.Contains(trigVal, "vs") || strings.Contains(trigVal, "alternative") ||
			strings.Contains(trigVal, "migrate") || strings.Contains(trigVal, "switching") {
			hasReplacementTriggers = true
		}
	}

	for _, node := range g.Nodes {
		if node.Type == graph.NodeTypeCompany {
			nodeVal := strings.ToLower(node.Value)
			nodeDomain := strings.ToLower(strings.TrimPrefix(node.Properties["website"], "https://"))
			nodeDomain = strings.ToLower(strings.TrimPrefix(nodeDomain, "http://"))
			nodeDomain = strings.ToLower(strings.TrimPrefix(nodeDomain, "www."))

			if node.Properties["inference_type"] == "competitor" || node.Properties["inferred"] == "true" {
				if (nodeDomain != "" && cleanCandidateWebsite != "" && strings.Contains(cleanCandidateWebsite, nodeDomain)) ||
					(cleanTargetName != "" && strings.Contains(cleanTargetName, nodeVal)) ||
					(nodeVal != "" && strings.Contains(nodeVal, cleanTargetName)) {
					isCompetitor = true
					break
				}
			}
		}
	}

	competitorPenalty := 0
	if isCompetitor {
		if hasReplacementTriggers {
			competitorPenalty = -25
			res.SelectionReasons = append(res.SelectionReasons, "Direct competitor replacement opportunity detected")
		} else {
			competitorPenalty = -50
			res.RejectionReasons = append(res.RejectionReasons, "Identified as direct competitor")
		}
	}

	hasNegativeMatch := false
	negativeCategories := []string{"government", "agency", "university", "school", "college", "bank", "consultancy", "consulting", "recruitment", "recruiter", "staffing"}
	for _, negCat := range negativeCategories {
		if strings.Contains(textBlobLower, negCat) {
			hasNegativeMatch = true
			res.NegativeMatches = append(res.NegativeMatches, negCat)
		}
	}

	negatives := g.GetNodesByType(graph.NodeTypeNegativeTarget)
	for _, negNode := range negatives {
		if strings.Contains(textBlobLower, strings.ToLower(negNode.Value)) {
			hasNegativeMatch = true
			res.NegativeMatches = append(res.NegativeMatches, negNode.Value)
		}
	}

	negativeTargetPenalty := 0
	if hasNegativeMatch {
		negativeTargetPenalty = -50
		res.RejectionReasons = append(res.RejectionReasons, "Matches ICP negative targets: "+strings.Join(res.NegativeMatches, ", "))
	}

	// ── 10. Score Breakdown & clamp ───────────────────────────────────────────
	indWeight := int(float64(res.IndustryMatch) * 0.20)
	icpWeight := int(float64(res.ICPMatch) * 0.25)
	capWeight := int(float64(res.CapabilityMatch) * 0.20)
	trigWeight := int(float64(res.BuyingTriggerMatch) * 0.15)
	techWeight := int(float64(res.TechnologyMatch) * 0.10)
	metaWeight := int(float64(res.MetadataQuality) * 0.05)
	provWeight := int(float64(res.ProviderConfidence) * 0.05)

	res.ScoreBreakdown = ScoreBreakdown{
		IndustryMatch:         indWeight,
		ICPMatch:              icpWeight,
		CapabilityMatch:       capWeight,
		BuyingTriggerMatch:    trigWeight,
		TechnologyMatch:       techWeight,
		MetadataQuality:       metaWeight,
		ProviderConfidence:    provWeight,
		CompetitorPenalty:     competitorPenalty,
		NegativeTargetPenalty: negativeTargetPenalty,
	}

	res.OpportunityScore = indWeight + icpWeight + capWeight + trigWeight + techWeight + metaWeight + provWeight + competitorPenalty + negativeTargetPenalty
	if res.OpportunityScore < 0 {
		res.OpportunityScore = 0
	}
	if res.OpportunityScore > 100 {
		res.OpportunityScore = 100
	}

	// ── 11. Candidate Confidence Scoring (Step 3) ─────────────────────────────
	srcCount := len(c.Providers)
	diversityScore := srcCount * 15
	if diversityScore > 45 {
		diversityScore = 45
	}

	// Metadata Completeness
	metaCompScore := 0
	hasPricingCues := strings.Contains(textBlobLower, "pricing") || strings.Contains(textBlobLower, "subscription") || strings.Contains(textBlobLower, "plans") || strings.Contains(textBlobLower, "$") || strings.Contains(textBlobLower, "dollars")
	hasCustomerCues := strings.Contains(textBlobLower, "customer") || strings.Contains(textBlobLower, "client") || strings.Contains(textBlobLower, "case study") || strings.Contains(textBlobLower, "use case") || strings.Contains(textBlobLower, "product") || strings.Contains(textBlobLower, "features")

	if c.Website != "" {
		metaCompScore += 10
	}
	if c.Description != "" {
		metaCompScore += 10
	}
	if c.Employees != "" {
		metaCompScore += 10
	}
	if c.Funding != "" {
		metaCompScore += 10
	}
	if c.Location != "" {
		metaCompScore += 10
	}
	if hasPricingCues {
		metaCompScore += 15
	}
	if c.Industry != "" {
		metaCompScore += 15
	}
	if hasCustomerCues {
		metaCompScore += 20
	}

	// Authority Score
	authorityScore := 30 // Fallback/Blog
	for _, prov := range c.Providers {
		auth := 60 // Google snippet
		switch strings.ToLower(prov) {
		case "crunchbase":
			auth = 95
		case "yc", "ycombinator":
			auth = 95
		case "linkedin":
			auth = 90
		case "github":
			auth = 90
		case "product hunt", "producthunt":
			auth = 85
		}
		if auth > authorityScore {
			authorityScore = auth
		}
	}
	if c.Website != "" {
		authorityScore = 100 // Direct website has maximum authority
	}

	// Consistency Score
	consistencyScore := 100
	if srcCount > 1 {
		if len(c.Aliases) > 1 {
			consistencyScore -= 15
		}
	}

	coverageScore := metaCompScore

	weightedConf := (float64(diversityScore) * 0.45) +
		(float64(metaCompScore) * 0.25) +
		(float64(authorityScore) * 0.20) +
		(float64(consistencyScore) * 0.10)

	res.CandidateConfidence = int(weightedConf)
	if res.CandidateConfidence < 0 {
		res.CandidateConfidence = 0
	}
	if res.CandidateConfidence > 100 {
		res.CandidateConfidence = 100
	}

	// Checklist
	var checklist []string
	if c.Funding == "" {
		checklist = append(checklist, "Unknown funding")
		res.MissingInformation = append(res.MissingInformation, "Unknown funding")
	}
	if c.Employees == "" {
		checklist = append(checklist, "Unknown employee count")
		res.MissingInformation = append(res.MissingInformation, "Unknown employee count")
	}
	if !hasPricingCues {
		checklist = append(checklist, "Unknown pricing")
		res.MissingInformation = append(res.MissingInformation, "Unknown pricing")
	}
	if !hasCustomerCues {
		checklist = append(checklist, "Unknown customers")
		res.MissingInformation = append(res.MissingInformation, "Unknown customers")
	}
	if len(res.MatchedTechnologies) == 0 {
		checklist = append(checklist, "Unknown integrations")
		res.MissingInformation = append(res.MissingInformation, "Unknown integrations")
	}

	res.ConfidenceDetails = DetailedConfidence{
		CandidateConfidence: res.CandidateConfidence,
		MetadataScore:       metaCompScore,
		AuthorityScore:      authorityScore,
		ConsistencyScore:    consistencyScore,
		CoverageScore:       coverageScore,
		SourceCount:         srcCount,
		MissingChecklist:    checklist,
	}

	// ── 12. Research Difficulty Score (Step 5) ────────────────────────────────
	res.ResearchDifficulty = "HARD"
	hasDocsOrPricing := hasPricingCues || strings.Contains(textBlobLower, "documentation") || strings.Contains(textBlobLower, "developer docs") || strings.Contains(textBlobLower, "/docs")
	if c.Website != "" {
		if hasDocsOrPricing && metaCompScore >= 70 {
			res.ResearchDifficulty = "EASY"
		} else if metaCompScore >= 40 {
			res.ResearchDifficulty = "MEDIUM"
		}
	}

	// ── 13. Priority Classification & Type Rejections ──────────────────────────
	// Automatic rejection lists
	isBlockedType := false
	blockedTypes := []string{"Blog", "News Website", "Documentation", "Government", "University", "Community", "Personal Website"}
	for _, bt := range blockedTypes {
		if res.Classification.CandidateType == bt {
			isBlockedType = true
			break
		}
	}

	if isBlockedType {
		res.Priority = PriorityReject
		res.Status = "REJECTED"
		res.RejectionReasons = append(res.RejectionReasons, "Disqualified candidate entity type: "+res.Classification.CandidateType)
	} else {
		if res.OpportunityScore >= 90 {
			res.Priority = PriorityHigh
		} else if res.OpportunityScore >= 75 {
			res.Priority = PriorityMedium
		} else if res.OpportunityScore >= 60 {
			res.Priority = PriorityLow
		} else {
			res.Priority = PriorityReject
			res.Status = "REJECTED"
		}
	}

	return res
}

type QualifiedCompany struct {
	deduplicator.DeduplicatedCompany
	Qualification    QualificationResult `json:"qualification"`
	ResearchPriority int                 `json:"research_priority"`
}

func classifyCandidate(c deduplicator.DeduplicatedCompany, textBlob, textBlobLower string) CandidateClassification {
	type rule struct {
		category string
		keywords []string
		weight   int
		reason   string
	}

	rules := []rule{
		{
			category: "Documentation",
			keywords: []string{"documentation", "developer docs", "api reference", "gitbook", "readme.io", "docs."},
			weight:   40,
			reason:   "Contains developer documentation or API reference keywords",
		},
		{
			category: "Blog",
			keywords: []string{"blog", "newsletter", "article", "post", "journal"},
			weight:   45,
			reason:   "Contains blog, newsletter, or article posting keywords",
		},
		{
			category: "News Website",
			keywords: []string{"news", "press release", "magazine", "media outlet", "daily", "tribune"},
			weight:   45,
			reason:   "Contains news publishing or press release keywords",
		},
		{
			category: "Government",
			keywords: []string{"government", "federal", "state agency", "ministry", "municipal"},
			weight:   90,
			reason:   "Contains municipal, federal, or state government keywords",
		},
		{
			category: "University",
			keywords: []string{"university", "college", "academic", "school of", "harvard", "mit", "stanford", "yale", "berkeley"},
			weight:   90,
			reason:   "Contains academic institution or university keywords",
		},
		{
			category: "Non-Profit",
			keywords: []string{"charity", "non-profit", "foundation", "ngo", "nonprofit"},
			weight:   50,
			reason:   "Contains charity or non-profit foundation keywords",
		},
		{
			category: "Community",
			keywords: []string{"forum", "discord server", "slack channel", "reddit community", "mailing list"},
			weight:   50,
			reason:   "Contains forum, discord, or slack community workspace keywords",
		},
		{
			category: "Comparison Website",
			keywords: []string{"comparison", "versus", "capterra", "g2 crowd", "software directory"},
			weight:   50,
			reason:   "Contains software comparison directory or product ranking keywords",
		},
		{
			category: "Personal Website",
			keywords: []string{"personal homepage", "my portfolio", "personal site", "my blog"},
			weight:   50,
			reason:   "Contains personal portfolio or homepage indicators",
		},
		{
			category: "Recruiting Platform",
			keywords: []string{"recruiting", "recruiter", "job board", "talent acquisition", "careers portal", "staffing"},
			weight:   60,
			reason:   "Contains recruitment, staffing, or job board platform keywords",
		},
		{
			category: "Agency",
			keywords: []string{"development shop", "consulting agency", "outsourcing", "agency", "consulting services"},
			weight:   45,
			reason:   "Contains outsourcing agency or design shop keywords",
		},
		{
			category: "Consultancy",
			keywords: []string{"consultancy", "advisory", "management consulting"},
			weight:   45,
			reason:   "Contains advisory or management consulting keywords",
		},
		{
			category: "Marketplace",
			keywords: []string{"marketplace", "app directory", "plugin store", "integration hub"},
			weight:   55,
			reason:   "Contains app marketplace or integration store keywords",
		},
		{
			category: "API Provider",
			keywords: []string{"api provider", "rest api", "json api", "web service api", "developer api"},
			weight:   50,
			reason:   "Contains developer REST API or web service indicator keywords",
		},
		{
			category: "Data Provider",
			keywords: []string{"data feed", "database api", "dataset", "data provider", "intelligence data"},
			weight:   50,
			reason:   "Contains data intelligence, datasets, or feed provider keywords",
		},
		{
			category: "Open Source Project",
			keywords: []string{"open source", "github repository", "github repo", "mit license", "apache license"},
			weight:   50,
			reason:   "Contains open source license or repository indicators",
		},
		{
			category: "AI Infrastructure",
			keywords: []string{"ai infrastructure", "vector database", "embeddings", "llm api", "gpu cluster", "model fine-tuning"},
			weight:   55,
			reason:   "Contains AI middleware, LLM serving, or vector database infrastructure keywords",
		},
		{
			category: "Developer Tool",
			keywords: []string{"developer tool", "cli", "sdk", "library", "testing framework", "compiler", "linter"},
			weight:   55,
			reason:   "Contains developer tool, SDK, CLI, or library keywords",
		},
		{
			category: "SaaS Company",
			keywords: []string{"saas", "software as a service", "pricing plan", "monthly subscription", "pricing page", "sign up free"},
			weight:   60,
			reason:   "Contains subscription billing, pricing plans, or SaaS keywords",
		},
		{
			category: "Startup",
			keywords: []string{"startup", "seed funding", "series a", "yc company", "y combinator", "venture backed"},
			weight:   45,
			reason:   "Contains startup incubator, seed funding, or YC indicators",
		},
		{
			category: "Enterprise Software",
			keywords: []string{"enterprise software", "on-premises", "on-premise", "erp", "crm solution"},
			weight:   45,
			reason:   "Contains enterprise-grade architecture or on-premise keywords",
		},
	}

	scores := make(map[string]int)
	evidences := make(map[string]string)
	matchedReasons := make(map[string]string)

	// URL checks (highest weight)
	websiteLower := strings.ToLower(c.Website)
	if websiteLower != "" {
		if strings.HasSuffix(websiteLower, ".gov") || strings.HasSuffix(websiteLower, ".gov/") {
			scores["Government"] += 100
			evidences["Government"] = "Domain ends in .gov"
			matchedReasons["Government"] = "Website URL domain suffix matches government registries (.gov)"
		}
		if strings.HasSuffix(websiteLower, ".mil") || strings.HasSuffix(websiteLower, ".mil/") {
			scores["Government"] += 100
			evidences["Government"] = "Domain ends in .mil"
			matchedReasons["Government"] = "Website URL domain suffix matches military registries (.mil)"
		}
		if strings.HasSuffix(websiteLower, ".edu") || strings.HasSuffix(websiteLower, ".edu/") {
			scores["University"] += 100
			evidences["University"] = "Domain ends in .edu"
			matchedReasons["University"] = "Website URL domain suffix matches educational registries (.edu)"
		}
		if strings.Contains(websiteLower, "github.com/") {
			scores["Open Source Project"] += 60
			evidences["Open Source Project"] = "URL contains github.com"
			matchedReasons["Open Source Project"] = "Website URL points to a GitHub repository"
		}
		if strings.Contains(websiteLower, "/docs/") || strings.Contains(websiteLower, "docs.") || strings.Contains(websiteLower, "/documentation/") {
			scores["Documentation"] += 80
			evidences["Documentation"] = "URL matches documentation path"
			matchedReasons["Documentation"] = "Website URL contains standard developer documentation subdirectories"
		}
		if strings.Contains(websiteLower, "/blog/") || strings.Contains(websiteLower, "/news/") {
			scores["Blog"] += 70
			evidences["Blog"] = "URL matches blog/news path"
			matchedReasons["Blog"] = "Website URL contains blog/publication directories"
		}
	}

	// Keyword match scoring
	for _, r := range rules {
		for _, kw := range r.keywords {
			if strings.Contains(textBlobLower, kw) {
				scores[r.category] += r.weight
				// Save evidence (first match context)
				if evidences[r.category] == "" {
					idx := strings.Index(textBlobLower, kw)
					start := idx - 30
					if start < 0 {
						start = 0
					}
					end := idx + len(kw) + 30
					if end > len(textBlob) {
						end = len(textBlob)
					}
					snippet := textBlob[start:end]
					evidences[r.category] = fmt.Sprintf("Matched keyword %q in context: %q", kw, snippet)
					matchedReasons[r.category] = r.reason
				}
			}
		}
	}

	bestCat := "Unknown"
	maxScore := 0
	for cat, score := range scores {
		if score > maxScore {
			maxScore = score
			bestCat = cat
		}
	}

	if maxScore == 0 {
		return CandidateClassification{
			CandidateType:            "Unknown",
			ClassificationConfidence: 20,
			ClassificationEvidence:   "No strong commercial or platform indicator found in description/website metadata",
			ClassificationReason:     "Candidate metadata does not contain matching patterns for known categories",
		}
	}

	conf := maxScore
	if conf > 100 {
		conf = 100
	}

	return CandidateClassification{
		CandidateType:            bestCat,
		ClassificationConfidence: conf,
		ClassificationEvidence:   evidences[bestCat],
		ClassificationReason:     matchedReasons[bestCat],
	}
}

func classifyIndustryTaxonomy(c deduplicator.DeduplicatedCompany, textBlob, textBlobLower string) []IndustryTaxonomy {
	type rule struct {
		industry string
		keywords []string
	}

	rules := []rule{
		{
			industry: "Sales Technology",
			keywords: []string{"sales intelligence", "outreach", "lead generation", "sales enablement", "prospecting", "cold email", "crm for sales"},
		},
		{
			industry: "Developer Tools",
			keywords: []string{"developer tool", "sdk", "cli", "library", "compiler", "linter", "testing framework", "debugging", "code coverage", "git repository"},
		},
		{
			industry: "AI Infrastructure",
			keywords: []string{"ai infrastructure", "vector database", "large language model", "llm api", "gpu cluster", "model training", "inference engine", "prompt engineering", "agent framework", "embeddings"},
		},
		{
			industry: "Search Infrastructure",
			keywords: []string{"search infrastructure", "search api", "web crawler", "web scraping", "neural search", "semantic search", "rag pipeline", "index search", "tavily", "exa.ai", "google search api", "serp api"},
		},
		{
			industry: "Knowledge Management",
			keywords: []string{"knowledge base", "notion", "confluence", "wiki", "document search", "enterprise search", "knowledge management", "internal docs"},
		},
		{
			industry: "Data Infrastructure",
			keywords: []string{"data pipeline", "etl", "data warehouse", "snowflake", "databricks", "database connector", "airbyte", "data synchronization", "data lake"},
		},
		{
			industry: "Business Intelligence",
			keywords: []string{"business intelligence", "dashboards", "tableau", "looker", "bi reporting", "data visualization"},
		},
		{
			industry: "Recruiting",
			keywords: []string{"recruiting", "talent acquisition", "applicant tracking", "ats", "hiring platform", "job board", "headhunter"},
		},
		{
			industry: "HR Tech",
			keywords: []string{"payroll", "hr tech", "human resources", "employee benefits", "performance management", "workforce planning"},
		},
		{
			industry: "CRM",
			keywords: []string{"crm", "customer relationship", "hubspot", "salesforce crm", "pipeline management", "contacts database"},
		},
		{
			industry: "Customer Support",
			keywords: []string{"customer support", "helpdesk", "zendesk", "intercom", "ticketing system", "customer success", "chatbot support"},
		},
		{
			industry: "Marketing Tech",
			keywords: []string{"marketing automation", "seo tool", "adtech", "email marketing", "social media management", "campaign tracker", "marketing attribution"},
		},
		{
			industry: "FinTech",
			keywords: []string{"fintech", "banking infrastructure", "lending platform", "wealth management", "robo advisor", "personal finance", "ledger"},
		},
		{
			industry: "Cybersecurity",
			keywords: []string{"cybersecurity", "vulnerability scanner", "iam", "authentication", "sso", "security compliance", "firewall", "encryption", "threat detection"},
		},
		{
			industry: "Healthcare AI",
			keywords: []string{"clinical ai", "healthcare ai", "medical imaging", "emr software", "digital health", "patient care", "biotech"},
		},
		{
			industry: "Legal AI",
			keywords: []string{"legaltech", "contract analysis", "e-discovery", "legal ai", "document review for lawyers", "compliance audit"},
		},
		{
			industry: "Education",
			keywords: []string{"edtech", "learning management system", "lms", "online course", "classroom tool", "tutoring platform"},
		},
		{
			industry: "Productivity",
			keywords: []string{"productivity", "task manager", "project management", "calendar scheduler", "todo list", "trello", "jira", "asana"},
		},
		{
			industry: "Analytics",
			keywords: []string{"analytics", "web analytics", "product analytics", "amplitude", "mixpanel", "user tracking", "clickstream"},
		},
		{
			industry: "Cloud Infrastructure",
			keywords: []string{"cloud infrastructure", "aws", "gcp", "azure", "serverless", "kubernetes", "cloud hosting", "virtual machine"},
		},
		{
			industry: "DevOps",
			keywords: []string{"devops", "ci/cd", "continuous integration", "deployment pipeline", "terraform", "monitoring dashboard", "datadog", "prometheus", "sentry"},
		},
		{
			industry: "Enterprise Software",
			keywords: []string{"enterprise software", "erp system", "sap", "oracle enterprise", "on-premise deployment", "corporate software"},
		},
		{
			industry: "Automation",
			keywords: []string{"automation", "zapier", "make.com", "workflow automation", "rpa", "robotic process automation"},
		},
		{
			industry: "Vertical SaaS",
			keywords: []string{"vertical saas", "software for restaurants", "dental software", "construction software", "niche saas"},
		},
		{
			industry: "Consumer AI",
			keywords: []string{"consumer ai", "chatbot assistant", "writing assistant", "image generator", "midjourney", "chatgpt"},
		},
		{
			industry: "E-commerce",
			keywords: []string{"e-commerce", "shopify", "shopping cart", "retail store", "online merchant", "storefront"},
		},
		{
			industry: "Payments",
			keywords: []string{"stripe", "payment gateway", "merchant processing", "billing system", "subscription management", "invoicing"},
		},
		{
			industry: "Logistics",
			keywords: []string{"logistics", "supply chain", "fleet management", "tracking delivery", "warehouse operations", "shipping carrier"},
		},
		{
			industry: "Manufacturing",
			keywords: []string{"manufacturing", "inventory management", "plm", "mes", "factory automation", "hardware production"},
		},
		{
			industry: "Real Estate",
			keywords: []string{"real estate", "proptech", "mortgage portal", "property management", "zillow alternative", "real estate directory"},
		},
		{
			industry: "Media",
			keywords: []string{"media", "video streaming", "podcast platform", "content creation", "audio editing", "digital publishing"},
		},
	}

	var results []IndustryTaxonomy

	// Also directly check candidate's parsed Industry field using string containment
	candIndLower := strings.ToLower(c.Industry)

	for _, r := range rules {
		matchesCount := 0
		var firstEv string
		var matchedSrc string

		// Check keywords in text blob
		for _, kw := range r.keywords {
			if strings.Contains(textBlobLower, kw) {
				matchesCount++
				if firstEv == "" {
					idx := strings.Index(textBlobLower, kw)
					start := idx - 30
					if start < 0 {
						start = 0
					}
					end := idx + len(kw) + 30
					if end > len(textBlob) {
						end = len(textBlob)
					}
					firstEv = fmt.Sprintf("Matched keyword %q in context: %q", kw, textBlob[start:end])
					matchedSrc = "description"
				}
			}
		}

		// Direct industry match boost
		if candIndLower != "" && (strings.Contains(candIndLower, strings.ToLower(r.industry)) || strings.Contains(strings.ToLower(r.industry), candIndLower)) {
			matchesCount += 2
			if firstEv == "" {
				firstEv = fmt.Sprintf("Candidate explicit industry %q matches taxonomy %q", c.Industry, r.industry)
				matchedSrc = "industry"
			}
		}

		if matchesCount > 0 {
			conf := 40 + matchesCount*15
			if conf > 100 {
				conf = 100
			}
			results = append(results, IndustryTaxonomy{
				Industry:      r.industry,
				Confidence:    conf,
				Evidence:      firstEv,
				MatchedSource: matchedSrc,
			})
		}
	}

	if len(results) == 0 {
		results = append(results, IndustryTaxonomy{
			Industry:      "Developer Tools", // Default generic taxonomy category
			Confidence:    40,
			Evidence:      "No fine-grained industry taxonomy matched; defaulted",
			MatchedSource: "fallback",
		})
	}

	return results
}
