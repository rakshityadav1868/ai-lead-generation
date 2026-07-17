package qualification

import (
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
)

// This file implements the Merge layer that sits between People Enrichment and
// AI Qualification. The AI Qualification stage must evaluate the COMPLETE lead -
// the rich company metadata gathered during Discovery AND the decision makers
// found during People Enrichment - not the people dataset in isolation.
//
// Discovery → People Enrichment → Merge (here) → AI Qualification.
//
// Merge joins the two upstream artifacts by stable company id (the LinkedIn
// URL, which is both the people CompanyID and the Discovery candidate node's
// value), attaching the rich company description/industry/evidence/signals to
// the discovered people so every LeadInput is complete.

// LeadDataset bundles the two upstream artifacts the Merge layer joins: the
// Discovery knowledge graph (rich company metadata + first-class evidence
// nodes) and the People Enrichment output (decision makers). Either may be nil;
// Merge degrades gracefully.
type LeadDataset struct {
	Discovery *graph.KnowledgeGraph
	People    *people.PeopleResult
}

// MergeLeadInputs joins each company with its enriched people into one complete
// LeadInput. It is driven by the People Enrichment companies (the set that
// reached this stage); for each, the rich company summary + evidence are pulled
// from the Discovery graph by matching company id. When Discovery has a company
// that People never processed, it is still emitted (company-only lead) so no
// discovered account is silently dropped.
func MergeLeadInputs(businessDesc string, icp types.CustomerUnderstanding, ds LeadDataset) []LeadInput {
	seen := make(map[string]bool)
	var out []LeadInput

	if ds.People != nil {
		for _, cp := range ds.People.Companies {
			node := lookupCompanyNode(ds.Discovery, cp.CompanyID)
			out = append(out, LeadInput{
				BusinessDescription: businessDesc,
				ICP:                 icp,
				Company:             mergeCompanySummary(cp, node),
				Evidence:            companyEvidenceFromNode(ds.Discovery, node),
				People:              peopleViews(cp.People),
			})
			seen[normalizeCompanyKey(cp.CompanyID)] = true
		}
	}

	// Emit Discovery companies that People Enrichment never covered so a lead is
	// never lost just because people discovery found nobody for it.
	if ds.Discovery != nil {
		for _, node := range ds.Discovery.GetNodesByType(graph.NodeTypeCandidateCompany) {
			key := normalizeCompanyKey(node.Value)
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, LeadInput{
				BusinessDescription: businessDesc,
				ICP:                 icp,
				Company:             mergeCompanySummary(people.CompanyPeople{CompanyID: node.Value}, node),
				Evidence:            companyEvidenceFromNode(ds.Discovery, node),
			})
		}
	}

	return out
}

// lookupCompanyNode resolves the Discovery candidate-company node for a people
// CompanyID (the LinkedIn URL). The node ID is deterministic from that URL.
func lookupCompanyNode(g *graph.KnowledgeGraph, companyID string) *graph.Node {
	if g == nil || strings.TrimSpace(companyID) == "" {
		return nil
	}
	return g.GetNode(graph.GenerateNodeID(graph.NodeTypeCandidateCompany, companyID))
}

// mergeCompanySummary builds the rich CompanySummary from the people record and
// the Discovery candidate-company node. The people record supplies name /
// website / id; the Discovery node supplies the full company picture
// (description, industry, employees, HQ, technologies, buying signals, ...).
func mergeCompanySummary(cp people.CompanyPeople, node *graph.Node) CompanySummary {
	s := CompanySummary{
		Name:        cp.CompanyName,
		Website:     cp.Website,
		LinkedInURL: cp.CompanyID, // CompanyID is the LinkedIn URL (PersistCandidate key)
	}
	if node == nil {
		return s
	}
	p := node.Properties
	if s.Name == "" {
		s.Name = firstNonEmptyStr(p["name"], node.CanonicalName)
	}
	if s.LinkedInURL == "" {
		s.LinkedInURL = firstNonEmptyStr(p["linkedin_url"], node.Value)
	}
	s.About = p["about"]
	s.Description = p["description"]
	s.Industry = p["industry"]
	s.Employees = cleanEmployeeCount(p["employee_count"])
	s.Location = firstNonEmptyStr(p["headquarters"], p["location"])
	s.Founded = p["founded"]
	s.Followers = p["followers"]
	s.CompanyType = p["company_type"]
	s.BusinessModel = p["business_model"]
	s.Specialties = splitList(p["specialities"], ",")
	s.Technologies = splitList(p["technologies"], ",")
	s.Products = splitList(p["products"], ",")
	s.Services = splitList(p["services"], ",")
	s.BuyingSignals = splitList(p["buying_signals"], "|")
	s.Signals = splitList(p["signals"], "|")
	if s.Website == "" {
		s.Website = p["website"]
	}
	return s
}

// companyEvidenceFromNode turns the Discovery candidate-company node's
// first-class evidence nodes into qualification Evidence. Each evidence node's
// canonical_name is a human-readable fact ("Industry: Financial Services",
// "Employees: 51-200") - exactly the grounding the qualification LLM needs, so
// the evidence count is never 0 for an enriched company.
func companyEvidenceFromNode(g *graph.KnowledgeGraph, node *graph.Node) []Evidence {
	if g == nil || node == nil || len(node.EvidenceIDs) == 0 {
		return nil
	}
	out := make([]Evidence, 0, len(node.EvidenceIDs))
	for _, eid := range node.EvidenceIDs {
		ev := g.GetNode(eid)
		if ev == nil {
			continue
		}
		snippet := strings.TrimSpace(ev.CanonicalName)
		if snippet == "" {
			snippet = strings.TrimSpace(ev.Properties["value"])
		}
		if snippet == "" {
			continue
		}
		out = append(out, Evidence{
			PageURL:    firstNonEmptyStr(ev.Properties["url"], ev.Value),
			PageType:   "company",
			Snippet:    snippet,
			Confidence: ev.Confidence,
		})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// peopleViews projects the discovered people into the AI-Qualification-facing
// PersonView shape.
func peopleViews(persons []people.Person) []people.PersonView {
	if len(persons) == 0 {
		return nil
	}
	views := make([]people.PersonView, 0, len(persons))
	for _, p := range persons {
		views = append(views, p.View())
	}
	return views
}

// cleanEmployeeCount drops the "Unknown" sentinel Discovery writes for a missing
// employee count so it reads as empty (missing) downstream.
func cleanEmployeeCount(v string) string {
	if strings.EqualFold(strings.TrimSpace(v), "unknown") {
		return ""
	}
	return strings.TrimSpace(v)
}

// splitList splits a delimiter-joined property value into a trimmed, non-empty
// slice. Discovery joins list properties with "," or "|" (see persist.go).
func splitList(v, sep string) []string {
	v = strings.TrimSpace(v)
	if v == "" {
		return nil
	}
	parts := strings.Split(v, sep)
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// normalizeCompanyKey normalizes a LinkedIn company URL for dedup between the
// People and Discovery driver loops.
func normalizeCompanyKey(url string) string {
	return strings.ToLower(strings.TrimRight(strings.TrimSpace(url), "/"))
}
