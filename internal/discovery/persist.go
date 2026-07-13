package discovery

// Graph-persistence business logic for discovered/merged companies. This lived in
// the old browser-crawler engine but is not crawler code — the provider-based
// pipeline still calls PersistCandidate to write each qualified company (plus its
// evidence and buying-signal sub-graph) into the knowledge graph. It was lifted
// out intact when the browser crawler was removed; the only thing dropped was the
// crawler-era debug logging / diagnostic counters, which never affected output.

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/parser"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/evidence"
)

// PersistCandidate writes a single discovered/merged company into the knowledge
// graph: the candidate-company node, its field- and post-evidence nodes (via
// AttachEvidence), and its buying-signal nodes and relationships.
func PersistCandidate(g *graph.KnowledgeGraph, c *merge.CandidateCompany) {
	if g == nil || c == nil {
		return
	}

	compID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, c.LinkedInURL)

	compNode := &graph.Node{
		ID:            compID,
		Type:          graph.NodeTypeCandidateCompany,
		Value:         c.LinkedInURL,
		CanonicalName: c.Name,
		Confidence:    c.ExtractionConfidence,
		Properties: map[string]string{
			"name":                  c.Name,
			"linkedin_url":          c.LinkedInURL,
			"website":               c.Website,
			"about":                 c.About,
			"description":           c.Description,
			"industry":              c.Industry,
			"employee_count":        ternaryStr(c.EmployeeCount != "", c.EmployeeCount, "Unknown"),
			"followers":             c.Followers,
			"headquarters":          c.Headquarters,
			"founded":               c.Founded,
			"company_type":          c.CompanyType,
			"specialities":          strings.Join(c.Specialities, ","),
			"signals":               strings.Join(c.Signals, "|"),
			"business_model":        c.BusinessModel,
			"technologies":          strings.Join(c.Technologies, ","),
			"buying_signals":        strings.Join(c.BuyingSignals, "|"),
			"products":              strings.Join(c.Products, ","),
			"services":              strings.Join(c.Services, ","),
			"liveness":              c.Liveness,
			"extraction_confidence": fmt.Sprintf("%d", c.ExtractionConfidence),
			"extraction_timestamp":  c.ExtractionTimestamp,
		},
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}

	// Coverage flags so downstream readers see a consistent schema.
	isBMResolved := c.Description != "" || c.About != ""
	isIndustryResolved := c.Industry != ""
	isEmployeeResolved := c.EmployeeCount != ""
	isGeoResolved := c.Location != "" || c.Headquarters != ""

	compNode.Properties["coverage_business_model"] = ternaryStr(isBMResolved, "Resolved", "Unresolved")
	compNode.Properties["coverage_industry"] = ternaryStr(isIndustryResolved, "Resolved", "Unresolved")
	compNode.Properties["coverage_employee_size"] = ternaryStr(isEmployeeResolved, "Resolved", "Unresolved")
	compNode.Properties["coverage_geography"] = ternaryStr(isGeoResolved, "Resolved", "Unresolved")
	compNode.Properties["coverage_technology"] = ternaryStr(c.Website != "" || len(c.Specialities) > 0, "Resolved", "Unresolved")

	compNode.EvidenceIDs = make([]string, 0)
	compNode.Relationships = make([]string, 0)
	compNode.EvidenceIDs = appendUniqueSlice(compNode.EvidenceIDs, c.EvidenceIDs...)
	compNode.Relationships = appendUniqueSlice(compNode.Relationships, c.Relationships...)

	g.AddNode(compNode)

	// 1. Field evidence nodes and relationships.
	uniqueDomainsMap := make(map[string]bool)
	for fieldName, prov := range c.FieldProvenance {
		fieldVal := getFieldVal(*c, fieldName)
		if fieldVal == "" {
			continue
		}
		uniqueDomainsMap[prov.SourceDomain] = true
		evidenceID := AttachEvidence(g, compNode, fieldName, fieldVal, prov)
		if evidenceID != "" {
			prov.EvidenceID = evidenceID
			c.FieldProvenance[fieldName] = prov
			provJSON, _ := json.Marshal(prov)
			compNode.Properties[fieldName+"_provenance"] = string(provJSON)
		}
	}

	// 2. Post evidence nodes and relationships.
	for _, pe := range c.PostEvidences {
		uniqueDomainsMap[cleanDomain(pe.URL)] = true
		prov := parser.FieldProvenance{
			SourceURL:    pe.URL,
			SourceDomain: cleanDomain(pe.URL),
			Extractor:    "LinkedIn Post Resolution",
			Confidence:   pe.Confidence,
		}
		_ = AttachEvidence(g, compNode, "post_content", pe.Text, prov)
	}

	compNode.SourceCount = len(uniqueDomainsMap)
	compNode.Properties["independent_source_count"] = fmt.Sprintf("%d", len(uniqueDomainsMap))

	// 3. Buying-signal nodes and signal-to-evidence links.
	for _, sig := range c.Signals {
		sigID := graph.GenerateNodeID(graph.NodeTypeDiscoverySignal, sig)
		if _, exists := g.Nodes[sigID]; !exists {
			sigNode := &graph.Node{
				ID:            sigID,
				Type:          graph.NodeTypeDiscoverySignal,
				Value:         sig,
				CanonicalName: sig,
				Confidence:    85,
				CreatedAt:     time.Now().UTC(),
				UpdatedAt:     time.Now().UTC(),
			}
			g.AddNode(sigNode)
		}

		var signalEvIDs []string
		for field, prov := range c.FieldProvenance {
			lowSig := strings.ToLower(sig)
			lowField := strings.ToLower(field)
			if strings.Contains(lowSig, "hiring") && lowField == "specialties" {
				signalEvIDs = append(signalEvIDs, prov.EvidenceID)
			}
			if strings.Contains(lowSig, "tech") && (lowField == "specialties" || lowField == "about" || lowField == "description") {
				signalEvIDs = append(signalEvIDs, prov.EvidenceID)
			}
		}
		for _, pe := range c.PostEvidences {
			postEvID := GenerateDeterministicEvidenceID(pe.URL, "post_content", pe.Text)
			for _, s := range pe.BuyingSignals {
				if strings.EqualFold(s, sig) {
					signalEvIDs = append(signalEvIDs, postEvID)
				}
			}
		}
		if len(signalEvIDs) == 0 {
			if p, ok := c.FieldProvenance["name"]; ok {
				signalEvIDs = append(signalEvIDs, p.EvidenceID)
			}
		}

		relID := graph.GenerateRelationshipID(compID, sigID, graph.RelTypeShowsBuyingSignal)
		_ = g.AddRelationship(&graph.Relationship{
			ID:          relID,
			SourceID:    compID,
			TargetID:    sigID,
			Type:        graph.RelTypeShowsBuyingSignal,
			Confidence:  85,
			EvidenceIDs: signalEvIDs,
			CreatedAt:   time.Now().UTC(),
		})

		hasSigID := graph.GenerateRelationshipID(compID, sigID, graph.RelTypeHasSignal)
		_ = g.AddRelationship(&graph.Relationship{
			ID:          hasSigID,
			SourceID:    compID,
			TargetID:    sigID,
			Type:        graph.RelTypeHasSignal,
			Confidence:  85,
			EvidenceIDs: signalEvIDs,
			CreatedAt:   time.Now().UTC(),
		})
	}
}

// PersistBatch persists every candidate in a DiscoveryBatch into the graph.
func PersistBatch(g *graph.KnowledgeGraph, batch DiscoveryBatch) {
	for i := range batch.Candidates {
		PersistCandidate(g, &batch.Candidates[i].Company)
	}
}

// PruneEmptyCompanyNodes removes candidate company nodes that have zero evidence
// IDs — placeholder nodes created but never enriched. Returns the pruned count.
func PruneEmptyCompanyNodes(g *graph.KnowledgeGraph) int {
	if g == nil {
		return 0
	}
	pruned := 0
	for id, node := range g.Nodes {
		if node.Type == graph.NodeTypeCandidateCompany && len(node.EvidenceIDs) == 0 {
			delete(g.Nodes, id)
			pruned++
		}
	}
	return pruned
}

// AttachEvidence creates (or reuses) an evidence node for one field value and
// links the company to it with a HAS_EVIDENCE relationship. Returns the evidence
// node ID. This is the cleaned version of the crawler's helper — the graph writes
// are identical; only the dev-time debug logging, diagnostic counters, and
// panic-based self-checks were removed.
func AttachEvidence(g *graph.KnowledgeGraph, compNode *graph.Node, field string, value string, prov parser.FieldProvenance) string {
	if g == nil || compNode == nil || value == "" {
		return ""
	}
	if actual, ok := g.Nodes[compNode.ID]; ok {
		compNode = actual
	}

	evidenceID := GenerateDeterministicEvidenceID(prov.SourceURL, field, value)

	if _, exists := g.Nodes[evidenceID]; !exists {
		sourceType, sourceLabel := classifySourceType(prov.SourceURL)
		sourceTier := classifySourceTier(sourceLabel)
		evNode := &graph.Node{
			ID:            evidenceID,
			Type:          graph.NodeTypeEvidence,
			Value:         prov.SourceURL,
			CanonicalName: fmt.Sprintf("%s: %s", strings.Title(field), value),
			Confidence:    prov.Confidence,
			SourceCount:   1,
			Relationships: make([]string, 0),
			Properties: map[string]string{
				"url":         prov.SourceURL,
				"domain":      prov.SourceDomain,
				"field":       field,
				"value":       value,
				"extractor":   prov.Extractor,
				"source_type": string(sourceType),
				"source_tier": sourceTier,
				"timestamp":   time.Now().UTC().Format(time.RFC3339),
			},
			CreatedAt: time.Now().UTC(),
			UpdatedAt: time.Now().UTC(),
		}
		g.AddNode(evNode)
	}

	compNode.EvidenceIDs = appendUniqueSlice(compNode.EvidenceIDs, evidenceID)

	relID := graph.GenerateRelationshipID(compNode.ID, evidenceID, graph.RelTypeHasEvidence)
	exists := false
	for _, r := range g.Relationships {
		if r.ID == relID {
			exists = true
			break
		}
	}
	if !exists {
		_ = g.AddRelationship(&graph.Relationship{
			ID:         relID,
			SourceID:   compNode.ID,
			TargetID:   evidenceID,
			Type:       graph.RelTypeHasEvidence,
			Confidence: prov.Confidence,
			CreatedAt:  time.Now().UTC(),
		})
	}
	compNode.Relationships = appendUniqueSlice(compNode.Relationships, relID)
	if evNode, ok := g.Nodes[evidenceID]; ok {
		evNode.Relationships = appendUniqueSlice(evNode.Relationships, relID)
	}
	return evidenceID
}

// GenerateDeterministicEvidenceID derives a stable evidence-node ID from the
// (url, field, value) triple so the same fact never creates two nodes.
func GenerateDeterministicEvidenceID(url, field, normalizedValue string) string {
	u := strings.TrimSpace(strings.ToLower(url))
	f := strings.TrimSpace(strings.ToLower(field))
	v := strings.TrimSpace(strings.ToLower(normalizedValue))
	h := sha256.Sum256([]byte(u + "|" + f + "|" + v))
	return fmt.Sprintf("ev_%s_%x", f, h[:12])
}

// classifySourceType buckets a source URL into an evidence SourceType + a human
// label, preserving the schema downstream graph readers expect.
func classifySourceType(urlStr string) (evidence.SourceType, string) {
	urlStr = strings.ToLower(urlStr)
	switch {
	case strings.Contains(urlStr, "linkedin.com/company"):
		return evidence.SourceTypeProfessionalNetwork, "LinkedIn About"
	case strings.Contains(urlStr, "linkedin.com/posts") || strings.Contains(urlStr, "linkedin.com/feed"):
		return evidence.SourceTypeProfessionalNetwork, "LinkedIn Post"
	case strings.Contains(urlStr, "careers") || strings.Contains(urlStr, "jobs") || strings.Contains(urlStr, "greenhouse.io") || strings.Contains(urlStr, "lever.co"):
		return evidence.SourceTypeJobBoard, "Careers"
	case strings.Contains(urlStr, "blog") || strings.Contains(urlStr, "medium.com"):
		return evidence.SourceTypeBlog, "Blog"
	case strings.Contains(urlStr, "news") || strings.Contains(urlStr, "press") || strings.Contains(urlStr, "techcrunch") || strings.Contains(urlStr, "venturebeat"):
		return evidence.SourceTypeTechNews, "News"
	default:
		return evidence.SourceTypeOfficialDoc, "Company Website"
	}
}

// classifySourceTier ranks a source label into a confidence tier.
func classifySourceTier(sourceLabel string) string {
	switch sourceLabel {
	case "LinkedIn About", "Company Website":
		return "Tier 1"
	case "Blog", "Careers", "LinkedIn Post", "News":
		return "Tier 2"
	default:
		return "Tier 3"
	}
}

// getFieldVal reads one named firmographic field off a candidate company.
func getFieldVal(c merge.CandidateCompany, fieldName string) string {
	switch fieldName {
	case "name":
		return c.Name
	case "website":
		return c.Website
	case "about":
		return c.About
	case "description":
		return c.Description
	case "industry":
		return c.Industry
	case "employees", "employee_count":
		return c.EmployeeCount
	case "followers":
		return c.Followers
	case "headquarters":
		return c.Headquarters
	case "founded":
		return c.Founded
	case "company_type":
		return c.CompanyType
	case "specialties", "specialities":
		return strings.Join(c.Specialities, ",")
	case "location":
		return c.Location
	}
	return ""
}

func cleanDomain(website string) string {
	if website == "" {
		return ""
	}
	d := strings.ToLower(strings.TrimSpace(website))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	d = strings.TrimPrefix(d, "www.")
	if idx := strings.IndexAny(d, "/?#"); idx >= 0 {
		d = d[:idx]
	}
	return d
}

func ternaryStr(cond bool, t, f string) string {
	if cond {
		return t
	}
	return f
}

func appendUniqueSlice(dest []string, src ...string) []string {
	seen := make(map[string]bool)
	var out []string
	for _, s := range dest {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	for _, s := range src {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
