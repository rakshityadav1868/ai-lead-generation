package qualifier

import (
	"fmt"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/buyer"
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

	// Stage 5 Deep Evidence Reasoning (LLM-generated, may be nil if not run)
	EvidenceReasoning *EvidenceReasoning `json:"evidence_reasoning,omitempty"`
}

func Qualify(c deduplicator.DeduplicatedCompany, profile planner.ResearchProfile, g *graph.KnowledgeGraph, targetDomain string) QualificationResult {
	res := QualificationResult{
		Status:               "QUEUED_FOR_RESEARCH",
		QualificationVersion: "v1.1",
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

	// ── 1. Build Aggregated Searchable Text Blob (including enrichment fields) ──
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
	if len(c.Technologies) > 0 {
		textParts = append(textParts, "Technologies: "+strings.Join(c.Technologies, ", "))
	}
	if len(c.HiringPages) > 0 {
		textParts = append(textParts, "Hiring: "+strings.Join(c.HiringPages, ", "))
	}
	if len(c.Snippets) > 0 {
		textParts = append(textParts, "Snippets: "+strings.Join(c.Snippets, " | "))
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

			matchedFrom := "description"
			if strings.Contains(strings.ToLower(c.Name), termLower) {
				matchedFrom = "company_name"
			} else if strings.Contains(strings.ToLower(c.Industry), termLower) {
				matchedFrom = "industry"
			} else if len(c.Technologies) > 0 && containsSubstring(c.Technologies, termLower) {
				matchedFrom = "technologies"
			}
			return true, matchedFrom, strings.TrimSpace(snippet)
		}
		return false, "", ""
	}

	// ── 2. Industry Match (10%) ────────────────────────────────────────────────
	indScore := 0
	matchedInds := make(map[string]bool)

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
				indScore += 60
			}
		}
	}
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
				indScore += 30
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
		res.SelectionReasons = append(res.SelectionReasons, fmt.Sprintf("✓ Matches Target Industry (%s)", res.PrimaryIndustry))
	}

	// ── 3. ICP Match (30%) ────────────────────────────────────────────────────
	icpScore := 0
	
	// Employee Size Range Match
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
		icpScore += 25
		res.MatchedICPDimensions = append(res.MatchedICPDimensions, "employee_size")
		res.SelectionReasons = append(res.SelectionReasons, fmt.Sprintf("✓ Matches Employee Size ICP (%s)", c.Employees))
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
			strings.Contains(strings.ToLower(c.Funding), "venture") ||
			strings.Contains(strings.ToLower(c.Funding), "funded") {
			fundingMatched = true
		}
	}
	if fundingMatched {
		icpScore += 25
		res.MatchedICPDimensions = append(res.MatchedICPDimensions, "funding_stage")
		res.SelectionReasons = append(res.SelectionReasons, fmt.Sprintf("✓ Matches Funding ICP (%s)", c.Funding))
	} else if c.Funding == "" {
		res.MissingInformation = append(res.MissingInformation, "Unknown funding stage")
	}

	// Business Model Match
	modelMatched := false
	for _, bm := range profile.BusinessModels {
		if bm != "" && strings.Contains(textBlobLower, strings.ToLower(bm)) {
			modelMatched = true
			break
		}
	}
	if !modelMatched {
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
		res.SelectionReasons = append(res.SelectionReasons, "✓ Matches Commercial SaaS/B2B ICP")
	}

	// Geography / Region Match
	regionMatched := false
	if c.Location != "" {
		for _, r := range profile.Regions {
			rLower := strings.ToLower(r)
			locLower := strings.ToLower(c.Location)
			if strings.Contains(locLower, rLower) {
				regionMatched = true
				break
			}
			if rLower == "north america" || rLower == "us" || rLower == "usa" || rLower == "united states" {
				naTerms := []string{"united states", "usa", "us", "sf", "ca", "san francisco", "new york", "ny", "canada"}
				for _, nat := range naTerms {
					if strings.Contains(locLower, nat) {
						regionMatched = true
						break
					}
				}
			}
			if rLower == "europe" || rLower == "eu" || rLower == "uk" || rLower == "united kingdom" {
				euTerms := []string{"europe", "eu", "uk", "united kingdom", "germany", "france", "london", "berlin", "paris"}
				for _, eut := range euTerms {
					if strings.Contains(locLower, eut) {
						regionMatched = true
						break
					}
				}
			}
		}
	}
	if regionMatched {
		icpScore += 25
		res.MatchedICPDimensions = append(res.MatchedICPDimensions, "region")
	} else if c.Location == "" {
		res.MissingInformation = append(res.MissingInformation, "Unknown region")
	}

	if icpScore > 100 {
		icpScore = 100
	}
	res.ICPMatch = icpScore

	// ── 4. Buying Trigger Signals (30%) ───────────────────────────────────────
	triggerScore := 0
	triggers := g.GetNodesByType(graph.NodeTypeBuyingTrigger)
	matchedTriggers := make(map[string]bool)

	// Signal checks from textBlob
	signals := map[string][]string{
		"Hiring relevant engineers": {"hiring", "careers", "jobs", "join us", "software engineer", "infrastructure engineer", "platform engineer", "reliability engineer", "devops"},
		"Recent funding":            {"funding", "seed", "series a", "series b", "series c", "raised", "capital", "venture"},
		"Infrastructure growth":     {"scaling", "kubernetes", "infra", "architecture", "multi-region", "clusters"},
		"New AI products":           {"agent", "artificial intelligence", "large language model", "llm", "rag", "neural search", "gpt"},
		"Enterprise launch":         {"enterprise plan", "enterprise security", "soc2", "compliance", "single sign-on", "sso"},
	}

	for signalName, keywords := range signals {
		for _, kw := range keywords {
			if strings.Contains(textBlobLower, kw) {
				if ok, source, evidence := findMatch(kw); ok {
					if !matchedTriggers[signalName] {
						matchedTriggers[signalName] = true
						res.MatchedBuyingTriggers = append(res.MatchedBuyingTriggers, TraceEvidence{
							Value:       signalName,
							MatchedFrom: source,
							Evidence:    evidence,
						})
						triggerScore += 25
						res.SelectionReasons = append(res.SelectionReasons, fmt.Sprintf("✓ Active Buying Signal: %s", signalName))
					}
				}
			}
		}
	}

	for _, trigNode := range triggers {
		trigValLower := strings.ToLower(trigNode.Value)
		if ok, source, evidence := findMatch(trigNode.Value); ok {
			if !matchedTriggers[trigValLower] {
				matchedTriggers[trigValLower] = true
				res.MatchedBuyingTriggers = append(res.MatchedBuyingTriggers, TraceEvidence{
					Value:       trigNode.Value,
					MatchedFrom: source,
					Evidence:    evidence,
				})
				triggerScore += 25
			}
		}
	}

	if triggerScore > 100 {
		triggerScore = 100
	}
	res.BuyingTriggerMatch = triggerScore

	// ── 5. Technology Signals (25%) ───────────────────────────────────────────
	techScore := 0
	techs := g.GetNodesByType(graph.NodeTypeTechnology)
	matchedTechs := make(map[string]bool)

	// List of first-class technologies to detect
	firstClassTechs := []string{
		"Kubernetes", "OpenAI", "Anthropic", "AWS", "GCP", "Azure", "LangChain", 
		"Pinecone", "Supabase", "Postgres", "Vector DB", "OpenTelemetry", "Redis", 
		"Kafka", "Snowflake", "Datadog", "Sentry", "New Relic",
	}

	for _, tech := range firstClassTechs {
		if ok, source, evidence := findMatch(tech); ok {
			techLower := strings.ToLower(tech)
			if !matchedTechs[techLower] {
				matchedTechs[techLower] = true
				res.MatchedTechnologies = append(res.MatchedTechnologies, TraceEvidence{
					Value:       tech,
					MatchedFrom: source,
					Evidence:    evidence,
				})
				techScore += 25
				res.SelectionReasons = append(res.SelectionReasons, fmt.Sprintf("✓ Uses %s", tech))
			}
		}
	}

	for _, techNode := range techs {
		techValLower := strings.ToLower(techNode.Value)
		if ok, source, evidence := findMatch(techNode.Value); ok {
			if !matchedTechs[techValLower] {
				matchedTechs[techValLower] = true
				res.MatchedTechnologies = append(res.MatchedTechnologies, TraceEvidence{
					Value:       techNode.Value,
					MatchedFrom: source,
					Evidence:    evidence,
				})
				techScore += 20
			}
		}
	}
	if techScore > 100 {
		techScore = 100
	}
	res.TechnologyMatch = techScore

	// ── 6. Competitor Usage check (Boost or Penalty displacement) ─────────────
	competitorsList := []string{
		"Datadog", "Sentry", "New Relic", "Splunk", "Tavily", "SerpAPI", "Firecrawl", "Exa",
	}
	competitorPenalty := 0
	for _, comp := range competitorsList {
		if ok, _, _ := findMatch(comp); ok {
			// If matching a competitor (for replacement), it serves as a strong positive buying trigger.
			res.SelectionReasons = append(res.SelectionReasons, fmt.Sprintf("✓ Uses Competitor (%s) — Displacement Opportunity", comp))
			triggerScore += 30
			if triggerScore > 100 {
				triggerScore = 100
			}
			res.BuyingTriggerMatch = triggerScore
		}
	}

	isCompetitorSelf := false
	cleanTargetDomain := strings.ToLower(strings.TrimPrefix(targetDomain, "www."))
	cleanCandidateWebsite := strings.ToLower(strings.TrimPrefix(c.Website, "https://"))
	cleanCandidateWebsite = strings.ToLower(strings.TrimPrefix(cleanCandidateWebsite, "http://"))
	cleanCandidateWebsite = strings.ToLower(strings.TrimPrefix(cleanCandidateWebsite, "www."))

	if cleanCandidateWebsite != "" && strings.HasPrefix(cleanCandidateWebsite, cleanTargetDomain) {
		isCompetitorSelf = true
		res.RejectionReasons = append(res.RejectionReasons, "Matches target vendor domain ("+targetDomain+")")
	}

	if isCompetitorSelf {
		competitorPenalty = -100
	}

	// ── 7. Capability / Keyword Match (5%) ────────────────────────────────────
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

	// ── 8. Metadata Quality & Provider Confidence (10%) ───────────────────────
	metaScore := 0
	if c.Website != "" {
		metaScore += 40
	}
	if c.Description != "" {
		metaScore += 40
	}
	if c.Location != "" {
		metaScore += 20
	}
	res.MetadataQuality = metaScore
	res.ProviderConfidence = int(c.Confidence * 100)

	// ── 9. Weighted Score Calibrations ────────────────────────────────────────
	indWeight := int(float64(res.IndustryMatch) * 0.10)
	icpWeight := int(float64(res.ICPMatch) * 0.30)
	trigWeight := int(float64(res.BuyingTriggerMatch) * 0.30)
	techWeight := int(float64(res.TechnologyMatch) * 0.20)
	capWeight := int(float64(res.CapabilityMatch) * 0.05)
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
		NegativeTargetPenalty: 0,
	}

	res.OpportunityScore = indWeight + icpWeight + capWeight + trigWeight + techWeight + metaWeight + provWeight + competitorPenalty
	if res.OpportunityScore < 0 {
		res.OpportunityScore = 0
	}
	if res.OpportunityScore > 100 {
		res.OpportunityScore = 100
	}

	// ── 10. Candidate Confidence Scoring ──────────────────────────────────────
	srcCount := len(c.Providers)
	diversityScore := srcCount * 15
	if diversityScore > 45 {
		diversityScore = 45
	}
	metaCompScore := 0
	hasPricingCues := strings.Contains(textBlobLower, "pricing") || strings.Contains(textBlobLower, "subscription") || strings.Contains(textBlobLower, "plans") || strings.Contains(textBlobLower, "$")
	hasCustomerCues := strings.Contains(textBlobLower, "customer") || strings.Contains(textBlobLower, "client") || strings.Contains(textBlobLower, "case study") || strings.Contains(textBlobLower, "use case")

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
	if hasPricingCues {
		metaCompScore += 20
	}
	if hasCustomerCues {
		metaCompScore += 20
	}
	if c.Industry != "" {
		metaCompScore += 20
	}

	authorityScore := 30
	for _, prov := range c.Providers {
		auth := 60
		switch strings.ToLower(prov) {
		case "crunchbase", "yc", "ycombinator":
			auth = 95
		case "linkedin", "github":
			auth = 90
		case "product hunt", "producthunt":
			auth = 85
		}
		if auth > authorityScore {
			authorityScore = auth
		}
	}
	if c.Website != "" {
		authorityScore = 100
	}

	weightedConf := (float64(diversityScore) * 0.45) +
		(float64(metaCompScore) * 0.25) +
		(float64(authorityScore) * 0.20) +
		(float64(100) * 0.10)

	res.CandidateConfidence = int(weightedConf)
	if res.CandidateConfidence > 100 {
		res.CandidateConfidence = 100
	}

	res.ConfidenceDetails = DetailedConfidence{
		CandidateConfidence: res.CandidateConfidence,
		MetadataScore:       metaCompScore,
		AuthorityScore:      authorityScore,
		ConsistencyScore:    100,
		CoverageScore:       metaCompScore,
		SourceCount:         srcCount,
	}

	res.ResearchDifficulty = "HARD"
	hasDocsOrPricing := hasPricingCues || strings.Contains(textBlobLower, "documentation") || strings.Contains(textBlobLower, "developer docs") || strings.Contains(textBlobLower, "/docs")
	if c.Website != "" {
		if hasDocsOrPricing && metaCompScore >= 70 {
			res.ResearchDifficulty = "EASY"
		} else if metaCompScore >= 40 {
			res.ResearchDifficulty = "MEDIUM"
		}
	}

	// ── 11. Priority Classification & Rejections ─────────────────────────────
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
		// Strict scoring qualifications
		if res.OpportunityScore >= 80 {
			res.Priority = PriorityHigh
		} else if res.OpportunityScore >= 65 {
			res.Priority = PriorityMedium
		} else if res.OpportunityScore >= 50 {
			res.Priority = PriorityLow
		} else {
			res.Priority = PriorityReject
			res.Status = "REJECTED"
		}
	}

	return res
}

func containsSubstring(arr []string, sub string) bool {
	for _, s := range arr {
		if strings.Contains(strings.ToLower(s), sub) {
			return true
		}
	}
	return false
}

type QualifiedCompany struct {
	deduplicator.DeduplicatedCompany
	Qualification    QualificationResult    `json:"qualification"`
	ResearchPriority int                    `json:"research_priority"`
	BuyerEligibility *buyer.BuyerEligibility `json:"buyer_eligibility,omitempty"`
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
