// Package intake converts the Discovery Graph into typed CompanyDossiers and
// applies the admission filter: only companies Discovery's qualification
// screen marked worth researching enter the funnel.
package intake

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	ltypes "github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/market/evidence"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
)

// AdmissionDecision records the full outcome of the intake gate for one
// candidate. Every candidate — admitted or rejected — receives one.
type AdmissionDecision struct {
	CandidateID   string   `json:"candidate_id"`
	CandidateName string   `json:"candidate_name"`
	Admitted      bool     `json:"admitted"`
	Stage         string   `json:"stage"`
	Reasons       []string `json:"reasons"`
	Missing       []string `json:"missing,omitempty"`
}

// LoadPlannerStrategy reads the Discovery checkpoint that holds the ICP.
// It is treated strictly read-only.
func LoadPlannerStrategy(path string) (*ltypes.PlannerStrategy, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("intake: read planner strategy: %w", err)
	}
	var plan ltypes.PlannerStrategy
	if err := json.Unmarshal(data, &plan); err != nil {
		return nil, fmt.Errorf("intake: parse planner strategy: %w", err)
	}
	return &plan, nil
}

// LoadGraph reads a knowledge graph JSON file.
func LoadGraph(path string) (*graph.KnowledgeGraph, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var g graph.KnowledgeGraph
	if err := json.Unmarshal(data, &g); err != nil {
		return nil, err
	}
	if g.Nodes == nil {
		g.Nodes = make(map[string]*graph.Node)
	}
	return &g, nil
}

// discoveryFingerprints loads company fingerprints from the Discovery
// incremental state when present. Missing state is not an error.
func discoveryFingerprints(path string) map[string]string {
	out := make(map[string]string)
	data, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	var state struct {
		Companies map[string]struct {
			Fingerprint string `json:"fingerprint"`
		} `json:"companies"`
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return out
	}
	for id, c := range state.Companies {
		out[id] = c.Fingerprint
	}
	return out
}

// BuildDossiers extracts every candidate_company node into a typed dossier,
// wiring in signals, discovery evidence, decision, and fingerprint.
func BuildDossiers(g *graph.KnowledgeGraph, discoveryStatePath string) []research.CompanyDossier {
	fingerprints := discoveryFingerprints(discoveryStatePath)

	var dossiers []research.CompanyDossier
	for _, node := range g.GetNodesByType(graph.NodeTypeCandidateCompany) {
		p := node.Properties
		if p == nil {
			p = map[string]string{}
		}

		d := research.CompanyDossier{
			CandidateNodeID: node.ID,
			Name:            firstNonEmpty(p["name"], node.CanonicalName, node.Value),
			Website:         p["website"],
			WebsiteDomain:   firstNonEmpty(p["website_domain"], cleanDomain(p["website"])),
			LinkedInURL:     p["linkedin_url"],
			About:           p["about"],
			Description:     p["description"],
			Industry:        p["industry"],
			EmployeeCount:   p["employee_count"],
			Location:        firstNonEmpty(p["location"], p["headquarters"]),
			Founded:         p["founded"],
			CompanyType:     p["company_type"],
			Specialities:    splitList(p["specialities"]),
		}
		d.ID = merge.ResolveStableID(merge.CandidateCompany{LinkedInURL: d.LinkedInURL, Website: d.Website})
		_, _ = fmt.Sscanf(p["confidence_score"], "%d", &d.DiscoveryConfidence)
		if d.DiscoveryConfidence == 0 {
			d.DiscoveryConfidence = node.Confidence
		}
		d.DiscoveryFingerprint = fingerprints[d.ID]

		// Signals and discovery evidence live on connected nodes.
		for _, rel := range g.GetRelationshipsFrom(node.ID) {
			target := g.GetNode(rel.TargetID)
			if target == nil {
				continue
			}
			switch {
			case rel.Type == graph.RelTypeHasSignal && target.Type == graph.NodeTypeDiscoverySignal:
				d.Signals = append(d.Signals, target.Value)
			case rel.Type == graph.RelTypeHasEvidence && target.Type == graph.NodeTypeEvidence:
				d.DiscoveryEvidence = append(d.DiscoveryEvidence, evidenceFromNode(target))
			}
		}
		d.DiscoveryDecision = parseDecision(d.Signals)

		dossiers = append(dossiers, d)
	}
	return dossiers
}

// Admit filters dossiers by the discovery qualification decision.
// Deprecated: prefer AdmitWithReasons for full observability.
func Admit(dossiers []research.CompanyDossier, admitDecisions []string) []research.CompanyDossier {
	admitted, _ := AdmitWithReasons(dossiers, admitDecisions)
	return admitted
}

// AdmitWithReasons filters dossiers by the discovery qualification decision
// and returns a full AdmissionDecision for every candidate — admitted or not.
// The gate logic is identical to the old Admit; only the observability is new.
func AdmitWithReasons(dossiers []research.CompanyDossier, admitDecisions []string) ([]research.CompanyDossier, []AdmissionDecision) {
	allowed := make(map[string]bool, len(admitDecisions))
	for _, dec := range admitDecisions {
		allowed[strings.ToUpper(strings.TrimSpace(dec))] = true
	}

	var admitted []research.CompanyDossier
	decisions := make([]AdmissionDecision, 0, len(dossiers))

	for _, d := range dossiers {
		dec := explainAdmission(d, allowed)
		decisions = append(decisions, dec)
		if dec.Admitted {
			admitted = append(admitted, d)
		}
	}
	return admitted, decisions
}

// explainAdmission performs the admission check for a single dossier and
// returns a fully-populated AdmissionDecision. The gate is: discovery
// decision must be in the allowed set (HOT_LEAD | QUALIFIED by default).
func explainAdmission(d research.CompanyDossier, allowed map[string]bool) AdmissionDecision {
	dec := AdmissionDecision{
		CandidateID:   d.ID,
		CandidateName: d.Name,
		Stage:         "DiscoveryDecisionGate",
	}

	// ── Collect missing fields ───────────────────────────────────────────────
	var missing []string
	if strings.TrimSpace(d.Website) == "" && strings.TrimSpace(d.WebsiteDomain) == "" {
		missing = append(missing, "website")
	}
	if strings.TrimSpace(d.LinkedInURL) == "" {
		missing = append(missing, "linkedin_url")
	}
	if strings.TrimSpace(d.Industry) == "" {
		missing = append(missing, "industry")
	}
	if strings.TrimSpace(d.EmployeeCount) == "" {
		missing = append(missing, "employee_count")
	}
	dec.Missing = missing

	// ── Decision check (the actual gate — unchanged) ─────────────────────────
	decision := strings.ToUpper(strings.TrimSpace(d.DiscoveryDecision))

	if decision == "" {
		dec.Admitted = false
		dec.Reasons = append(dec.Reasons, "No discovery decision signal found in graph")
		if len(missing) > 0 {
			dec.Reasons = append(dec.Reasons, "Missing fields: "+strings.Join(missing, ", "))
		}
		return dec
	}

	if allowed[decision] {
		dec.Admitted = true
		dec.Reasons = append(dec.Reasons, "Discovery decision '"+d.DiscoveryDecision+"' is in the admit list")
		return dec
	}

	// Rejected — explain why the decision fails the gate.
	dec.Admitted = false
	switch decision {
	case "REJECT":
		dec.Reasons = append(dec.Reasons, "Discovery screened this company as REJECT")
	case "LOW_PRIORITY":
		dec.Reasons = append(dec.Reasons, "Discovery screened this company as LOW_PRIORITY (below admission threshold)")
	case "DISQUALIFIED":
		dec.Reasons = append(dec.Reasons, "Discovery explicitly disqualified this company")
	default:
		dec.Reasons = append(dec.Reasons, "Discovery decision '"+d.DiscoveryDecision+"' is not in the admit list "+formatAllowed(allowed))
	}

	if len(missing) > 0 {
		dec.Reasons = append(dec.Reasons, "Missing fields: "+strings.Join(missing, ", "))
	}

	return dec
}

// formatAllowed renders the allowed set as a human-readable list.
func formatAllowed(allowed map[string]bool) string {
	keys := make([]string, 0, len(allowed))
	for k := range allowed {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return "[" + strings.Join(keys, ", ") + "]"
}

// RejectionStats buckets rejected AdmissionDecisions by their primary reason
// category. The returned map keys are human-readable category labels suitable
// for direct printing. Only rejected decisions contribute to the counts.
func RejectionStats(decisions []AdmissionDecision) map[string]int {
	counts := make(map[string]int)
	for _, d := range decisions {
		if d.Admitted {
			continue
		}
		// Categorise by first reason keyword.
		categorised := false
		for _, r := range d.Reasons {
			rl := strings.ToLower(r)
			switch {
			case strings.Contains(rl, "reject"):
				counts["Discovery: REJECT"]++
				categorised = true
			case strings.Contains(rl, "low_priority"):
				counts["Discovery: LOW_PRIORITY"]++
				categorised = true
			case strings.Contains(rl, "disqualified"):
				counts["Discovery: DISQUALIFIED"]++
				categorised = true
			case strings.Contains(rl, "no discovery decision"):
				counts["No Decision Signal"]++
				categorised = true
			case strings.Contains(rl, "not in the admit list"):
				counts["Decision Not Admitted"]++
				categorised = true
			}
			if categorised {
				break
			}
		}
		if !categorised {
			counts["Other"]++
		}

		// Additionally bucket missing-field sub-counts.
		for _, m := range d.Missing {
			switch m {
			case "website":
				counts["Missing: website"]++
			case "linkedin_url":
				counts["Missing: linkedin_url"]++
			case "industry":
				counts["Missing: industry"]++
			case "employee_count":
				counts["Missing: employee_count"]++
			}
		}
	}
	return counts
}

// MostCommonRejection returns the highest-count category from RejectionStats,
// ignoring the "Missing:*" sub-buckets so the primary reason is surfaced.
func MostCommonRejection(decisions []AdmissionDecision) string {
	stats := RejectionStats(decisions)
	best, bestN := "unknown", 0
	for k, n := range stats {
		if strings.HasPrefix(k, "Missing:") {
			continue // sub-bucket
		}
		if n > bestN {
			best, bestN = k, n
		}
	}
	return best
}

// SaveIntakeReport writes all AdmissionDecisions to path as a JSON array.
// The directory is created if it does not exist.
func SaveIntakeReport(path string, decisions []AdmissionDecision) error {
	if err := os.MkdirAll(dirOf(path), 0755); err != nil {
		return fmt.Errorf("intake: mkdir for intake report: %w", err)
	}
	data, err := json.MarshalIndent(decisions, "", "  ")
	if err != nil {
		return fmt.Errorf("intake: marshal intake report: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("intake: write intake report: %w", err)
	}
	return nil
}

// dirOf returns the directory component of a file path.
func dirOf(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' || path[i] == '\\' {
			return path[:i]
		}
	}
	return "."
}

// parseDecision extracts the qualification decision Discovery embedded in signals.
func parseDecision(signals []string) string {
	for _, s := range signals {
		if strings.HasPrefix(s, "[Decision] ") {
			return strings.TrimSpace(strings.TrimPrefix(s, "[Decision] "))
		}
	}
	return ""
}

// evidenceFromNode adapts a Discovery evidence node (LinkedIn post) into a
// Tier-1 research evidence record at zero cost.
func evidenceFromNode(node *graph.Node) research.EvidenceRecord {
	p := node.Properties
	if p == nil {
		p = map[string]string{}
	}
	url := firstNonEmpty(p["post_url"], node.Value)
	retrieved := time.Now().UTC()
	if ts, err := time.Parse(time.RFC3339, p["timestamp"]); err == nil {
		retrieved = ts
	}
	return research.EvidenceRecord{
		ID:          "ev_disc_" + shortID(node.ID),
		URL:         url,
		Domain:      "linkedin.com",
		Title:       node.CanonicalName,
		Snippet:     p["text"],
		SourceType:  evidence.SourceTypeProfessionalNetwork,
		Tier:        research.Tier1,
		TaskID:      "discovery",
		RetrievedAt: retrieved,
		ContentHash: shortID(node.ID),
	}
}

func shortID(s string) string {
	s = strings.ReplaceAll(s, ":", "_")
	if len(s) > 24 {
		return s[len(s)-24:]
	}
	return s
}

func splitList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func cleanDomain(website string) string {
	d := strings.ToLower(strings.TrimSpace(website))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	d = strings.TrimPrefix(d, "www.")
	if idx := strings.Index(d, "/"); idx >= 0 {
		d = d[:idx]
	}
	return d
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
