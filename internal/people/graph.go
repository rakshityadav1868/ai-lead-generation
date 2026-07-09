package people

import (
	"strings"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

const engineVersion = "2.0.0"

// GraphStats reports what an ApplyToGraph overlay added.
type GraphStats struct {
	Persons  int
	Roles    int
	Evidence int
	Signals  int
	Rels     int
}

// ApplyToGraph overlays discovered people onto the knowledge graph as a
// first-class people graph (spec §1):
//
//	Company ──HAS_CONTACT──► Person
//	Person  ──WORKS_AT─────► Company
//	Person  ──HAS_ROLE─────► Role
//	Person  ──HAS_EVIDENCE─► Evidence
//	Person  ──HAS_SIGNAL───► Signal
//
// People are Person nodes (not generic contact nodes) with a stable ID,
// canonical name, source list, confidence, timestamps and relationships. The
// overlay is INCREMENTAL and idempotent: Person/Role/Signal/Evidence nodes are
// keyed by deterministic IDs, so re-applying merges (via graph.AddNode) instead
// of duplicating, and relationships dedup on (source,target,type).
func ApplyToGraph(g *graph.KnowledgeGraph, result *PeopleResult, modelName string) (nodesAdded, relsAdded int) {
	stats := ApplyToGraphStats(g, result, modelName)
	return stats.Persons + stats.Roles + stats.Evidence + stats.Signals, stats.Rels
}

// ApplyToGraphStats is ApplyToGraph with a detailed node breakdown.
func ApplyToGraphStats(g *graph.KnowledgeGraph, result *PeopleResult, modelName string) GraphStats {
	var stats GraphStats
	if g == nil || result == nil {
		return stats
	}
	now := time.Now().UTC()
	trace := graph.TraceInfo{
		ExtractionID:    "people_" + now.Format("20060102_150405"),
		PromptVersion:   "people-engine-v2",
		Model:           modelName,
		SourceExtractor: "people-engine",
	}

	addRel := func(srcID, tgtID string, t graph.RelationType, conf int) {
		if g.GetNode(srcID) == nil || g.GetNode(tgtID) == nil {
			return
		}
		if err := g.AddRelationship(&graph.Relationship{
			ID:         graph.GenerateRelationshipID(srcID, tgtID, t),
			SourceID:   srcID,
			TargetID:   tgtID,
			Type:       t,
			Confidence: conf,
			Trace:      trace,
			CreatedAt:  now,
		}); err == nil {
			stats.Rels++
		}
	}

	for _, cp := range result.Companies {
		candidateID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, cp.CompanyID)
		companyExists := g.GetNode(candidateID) != nil

		for _, p := range cp.People {
			// ── Person node ──────────────────────────────────────────────────
			created, updated := p.CreatedAt, p.UpdatedAt
			if created.IsZero() {
				created = now
			}
			if updated.IsZero() {
				updated = now
			}
			person := &graph.Node{
				ID:            p.ID,
				Type:          graph.NodeTypePerson,
				Value:         p.Name,
				CanonicalName: p.Name,
				Confidence:    p.Confidence,
				Evidence:      graphEvidence(p.Evidence),
				Properties:    personProperties(p),
				Trace:         trace,
				CreatedAt:     created,
				UpdatedAt:     updated,
			}
			g.AddNode(person)
			stats.Persons++

			// ── Company ↔ Person ────────────────────────────────────────────
			if companyExists {
				addRel(candidateID, p.ID, graph.RelTypeHasContact, p.Confidence)
				addRel(p.ID, candidateID, graph.RelTypeWorksAt, p.Confidence)
			}

			// ── Person → Role ───────────────────────────────────────────────
			if title := strings.TrimSpace(p.Title); title != "" {
				roleID := graph.GenerateNodeID(graph.NodeTypeRole, title)
				g.AddNode(&graph.Node{
					ID:            roleID,
					Type:          graph.NodeTypeRole,
					Value:         title,
					CanonicalName: title,
					Confidence:    p.Confidence,
					Trace:         trace,
					CreatedAt:     now,
					UpdatedAt:     now,
				})
				stats.Roles++
				addRel(p.ID, roleID, graph.RelTypeHasRole, p.Confidence)
			}

			// ── Person → Evidence (first-class evidence nodes) ──────────────
			for _, ev := range p.Evidence {
				evID := graph.GenerateNodeID(graph.NodeTypeEvidence,
					p.ID+"|"+ev.Source+"|"+ev.URL+"|"+ev.MatchedText)
				g.AddNode(&graph.Node{
					ID:            evID,
					Type:          graph.NodeTypeEvidence,
					Value:         ev.MatchedText,
					CanonicalName: ev.Type + " evidence",
					Confidence:    ev.Confidence,
					Properties: map[string]string{
						"source":         ev.Source,
						"evidence_type":  ev.Type,
						"url":            ev.URL,
						"matched_text":   ev.MatchedText,
						"parser_version": ev.ParserVersion,
						"extracted_at":   ev.ExtractedAt.Format(time.RFC3339),
					},
					Trace:     trace,
					CreatedAt: now,
					UpdatedAt: now,
				})
				stats.Evidence++
				person.EvidenceIDs = appendUniqueStr(person.EvidenceIDs, evID)
				addRel(p.ID, evID, graph.RelTypeHasEvidence, ev.Confidence)
			}

			// ── Person → Signal ─────────────────────────────────────────────
			for _, sig := range p.Signals {
				sigID := graph.GenerateNodeID(graph.NodeTypeSignal, string(sig.Kind)+":"+sig.Label)
				g.AddNode(&graph.Node{
					ID:            sigID,
					Type:          graph.NodeTypeSignal,
					Value:         sig.Label,
					CanonicalName: string(sig.Kind) + ":" + sig.Label,
					Confidence:    p.Confidence,
					Properties:    map[string]string{"kind": string(sig.Kind), "label": sig.Label},
					Trace:         trace,
					CreatedAt:     now,
					UpdatedAt:     now,
				})
				stats.Signals++
				addRel(p.ID, sigID, graph.RelTypeHasSignal, p.Confidence)
			}
		}
	}
	return stats
}

// graphEvidence projects person evidence into the graph's backward-compatible
// inline Evidence shape (kept on the node in addition to first-class Evidence
// nodes).
func graphEvidence(ev []PersonEvidence) []graph.Evidence {
	out := make([]graph.Evidence, 0, len(ev))
	for _, e := range ev {
		out = append(out, graph.Evidence{
			PageURL:    e.URL,
			PageType:   e.Type,
			Snippet:    e.MatchedText,
			Confidence: e.Confidence,
		})
	}
	return out
}

func personProperties(p Person) map[string]string {
	props := map[string]string{
		"source":            "people-engine",
		"company_id":        p.CompanyID,
		"title":             p.Title,
		"linkedin":          p.LinkedIn,
		"website":           p.Website,
		"sources":           strings.Join(p.Sources, ","),
		"reason_discovered": p.ReasonDiscovered,
	}
	if len(p.Contacts) > 0 {
		props["contacts"] = contactSummary(p.Contacts)
	}
	if p.ConfidenceBreakdown != nil {
		props["confidence_reasons"] = strings.Join(p.ConfidenceBreakdown.Reasons, " | ")
	}
	if e := p.Enrichment; e != nil {
		props["role"] = e.Role
		props["headline"] = e.Headline
		props["current_company"] = e.CurrentCompany
		props["location"] = e.Location
		props["payment_mentions"] = strings.Join(e.PaymentMentions, ",")
		props["technology_mentions"] = strings.Join(e.TechnologyMentions, ",")
		props["expansion_mentions"] = strings.Join(e.ExpansionMentions, ",")
		props["hiring_signals"] = strings.Join(e.HiringSignals, ",")
	}
	return props
}

// contactSummary renders contacts as "type=value(status)" pairs for the node.
func contactSummary(cs []ContactMethod) string {
	parts := make([]string, 0, len(cs))
	for _, c := range cs {
		parts = append(parts, string(c.Type)+"="+c.Value+"("+string(c.Status)+")")
	}
	return strings.Join(parts, "; ")
}

func appendUniqueStr(list []string, item string) []string {
	for _, x := range list {
		if x == item {
			return list
		}
	}
	return append(list, item)
}

// StampMetadata updates graph metadata for the people-enrichment pass.
func StampMetadata(g *graph.KnowledgeGraph, modelName string) {
	g.Metadata.EngineVersion = engineVersion
	g.Metadata.ModelName = modelName
	g.Metadata.UpdatedAt = time.Now().UTC()
}
