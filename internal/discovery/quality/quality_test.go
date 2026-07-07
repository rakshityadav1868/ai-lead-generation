package quality

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/merge"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
)

func richCandidate(name, url, site string) merge.CandidateCompany {
	return merge.CandidateCompany{
		Name: name, LinkedInURL: url, Website: site, WebsiteDomain: "acme.io",
		Description: "desc", Industry: "Software", EmployeeCount: "51-200",
		Followers: "1000", Headquarters: "SF", Location: "SF",
		CompanyType: "Privately Held", Specialities: []string{"x"},
		Evidence: []merge.Evidence{{Confidence: 90}, {Confidence: 70}},
		Signals:  []string{"[Decision] QUALIFIED", "hiring"},
	}
}

func TestCompletenessFullAndSparse(t *testing.T) {
	if s, missing := Completeness(richCandidate("Acme", "https://linkedin.com/company/acme", "https://acme.io")); s != 100 || len(missing) != 0 {
		t.Errorf("full candidate: score=%d missing=%v want 100/none", s, missing)
	}
	sparse := merge.CandidateCompany{Name: "Acme"}
	if s, missing := Completeness(sparse); s >= 30 || len(missing) == 0 {
		t.Errorf("sparse: score=%d missing=%v", s, missing)
	}
}

func TestDeriveConfidenceEvidenceAware(t *testing.T) {
	strong := richCandidate("Acme", "https://linkedin.com/company/acme", "https://acme.io")
	weak := merge.CandidateCompany{Name: "Weak", LinkedInURL: "https://linkedin.com/company/weak"}

	sc, reasons := DeriveConfidence(strong)
	wc, _ := DeriveConfidence(weak)
	if sc <= wc {
		t.Errorf("strong candidate confidence %d should exceed weak %d", sc, wc)
	}
	if len(reasons) == 0 {
		t.Error("confidence must carry reasons")
	}
	// Missing metadata reduces but does not zero confidence when evidence exists.
	thinButEvidenced := merge.CandidateCompany{
		Name: "Evidenced", LinkedInURL: "https://linkedin.com/company/e",
		Evidence: []merge.Evidence{{Confidence: 95}},
	}
	if c, _ := DeriveConfidence(thinButEvidenced); c == 0 {
		t.Error("strong evidence should keep confidence above zero despite thin metadata")
	}
}

func TestQualityScoreOrdering(t *testing.T) {
	strong := QualityScore(richCandidate("Acme", "https://linkedin.com/company/acme", "https://acme.io"))
	weak := QualityScore(merge.CandidateCompany{Name: "W", LinkedInURL: "https://linkedin.com/company/w"})
	if strong <= weak {
		t.Errorf("strong quality %d should exceed weak %d", strong, weak)
	}
}

func TestValidateRejectsInvalidAndDuplicates(t *testing.T) {
	cands := []merge.CandidateCompany{
		richCandidate("Acme", "https://www.linkedin.com/company/acme", "https://acme.io"),
		// Duplicate LinkedIn URL (different casing / trailing slash).
		richCandidate("Acme Inc", "https://linkedin.com/company/acme/", "https://acme.io"),
		// Placeholder name.
		{Name: "LinkedIn", LinkedInURL: "https://linkedin.com/company/x"},
		// Not a company URL (a person).
		{Name: "Somebody", LinkedInURL: "https://linkedin.com/in/somebody"},
		// Missing URL.
		{Name: "NoURL"},
	}
	accepted, rejected := ValidateCandidates(cands, DefaultThresholds())

	if len(accepted) != 1 || accepted[0].Name == "" {
		t.Fatalf("expected 1 accepted unique company, got %d", len(accepted))
	}
	reasons := map[RejectReason]int{}
	for _, r := range rejected {
		reasons[r.Reason]++
		if r.Reason == "" {
			t.Error("every rejection needs a reason")
		}
	}
	if reasons[ReasonInvalidName] == 0 {
		t.Error("expected an invalid_name rejection")
	}
	if reasons[ReasonNotCompanyURL] == 0 {
		t.Error("expected a not_company_url rejection")
	}
	if reasons[ReasonMissingURL] == 0 {
		t.Error("expected a missing_linkedin_url rejection")
	}
	if reasons[ReasonDuplicateURL]+reasons[ReasonDuplicateName]+reasons[ReasonDuplicateWebsite] == 0 {
		t.Error("expected a duplicate rejection")
	}
}

func TestValidateStrongEvidenceRescuesThinMetadata(t *testing.T) {
	thin := merge.CandidateCompany{
		Name: "Evidenced Co", LinkedInURL: "https://linkedin.com/company/evidenced",
		Evidence: []merge.Evidence{{Confidence: 95}},
	}
	accepted, rejected := ValidateCandidates([]merge.CandidateCompany{thin}, DefaultThresholds())
	if len(accepted) != 1 {
		t.Fatalf("strong evidence should rescue thin metadata, got rejected=%v", rejected)
	}
}

func TestValidateDeterministicDedupWinner(t *testing.T) {
	// Higher-quality duplicate must win regardless of input order.
	high := richCandidate("Acme", "https://linkedin.com/company/acme", "https://acme.io")
	low := merge.CandidateCompany{Name: "Acme", LinkedInURL: "https://linkedin.com/company/acme"}

	a1, _ := ValidateCandidates([]merge.CandidateCompany{low, high}, DefaultThresholds())
	a2, _ := ValidateCandidates([]merge.CandidateCompany{high, low}, DefaultThresholds())
	if len(a1) != 1 || len(a2) != 1 {
		t.Fatal("expected single dedup winner")
	}
	if QualityScore(a1[0]) != QualityScore(a2[0]) || QualityScore(a1[0]) != QualityScore(high) {
		t.Error("dedup winner must be the higher-quality candidate, order-independent")
	}
}

func TestReports(t *testing.T) {
	accepted := []merge.CandidateCompany{
		richCandidate("Acme", "https://linkedin.com/company/acme", "https://acme.io"),
		{Name: "Beta", LinkedInURL: "https://linkedin.com/company/beta", Website: "https://beta.io",
			Industry: "SaaS", Evidences: []graph.Evidence{{Confidence: 80}}, Signals: []string{"funding"}},
	}
	rejected := []RejectedCandidate{{Name: "X", Reason: ReasonInvalidName}, {Name: "Y", Reason: ReasonDuplicateURL}}
	outcomes := []ParseOutcome{{OK: true}, {OK: true}, {OK: false, ErrCode: "login_wall"}}

	rep := BuildReport(outcomes, len(accepted)+len(rejected), accepted, rejected)

	if rep.Parser.PagesParsed != 3 || rep.Parser.Succeeded != 2 || rep.Parser.Failed != 1 {
		t.Errorf("parser report wrong: %+v", rep.Parser)
	}
	if rep.Parser.FailureByCode["login_wall"] != 1 {
		t.Error("parser report should count login_wall failure")
	}
	if rep.Metadata.Coverage["name"] != 1.0 {
		t.Errorf("name coverage should be 1.0, got %v", rep.Metadata.Coverage["name"])
	}
	if rep.Metadata.Coverage["website"] != 1.0 {
		t.Errorf("website coverage should be 1.0, got %v", rep.Metadata.Coverage["website"])
	}
	if rep.Graph.Accepted != 2 || rep.Graph.Rejected != 2 {
		t.Errorf("graph report counts wrong: %+v", rep.Graph)
	}
	if rep.Graph.RejectionByReason["invalid_name"] != 1 {
		t.Error("graph report should tally invalid_name")
	}
	if rep.Signals.TotalSignals == 0 || rep.Signals.EvidenceBacked == 0 {
		t.Errorf("signal report should count evidence-backed signals: %+v", rep.Signals)
	}
	// Histogram buckets should sum to accepted count.
	sum := 0
	for _, v := range rep.Graph.CompletenessHistogram {
		sum += v
	}
	if sum != len(accepted) {
		t.Errorf("histogram sums to %d, want %d", sum, len(accepted))
	}
}

// TestValidateRepairsLegacyRecords covers the exact corrupted records found in
// the production discovery state: title-artifact names and shortener websites.
func TestValidateRepairsLegacyRecords(t *testing.T) {
	legacy := []merge.CandidateCompany{
		{
			Name:        "(3) Sicapo: Posts | LinkedIn",
			LinkedInURL: "https://www.linkedin.com/company/sicapo",
			Website:     "https://sicapo.io",
			Industry:    "Software",
		},
		{
			Name:          "Amber",
			LinkedInURL:   "https://www.linkedin.com/company/amber",
			Website:       "https://shorturl.at/gFHIY",
			WebsiteDomain: "shorturl.at",
			Industry:      "SaaS",
		},
		{
			// A different company that also stored a shorturl.at link must NOT
			// be deduped against Amber via the shared shortener domain.
			Name:          "Bolt",
			LinkedInURL:   "https://www.linkedin.com/company/bolt",
			Website:       "https://shorturl.at/xYzAB",
			WebsiteDomain: "shorturl.at",
			Industry:      "Fintech",
		},
	}

	accepted, rejected := ValidateCandidates(legacy, DefaultThresholds())
	if len(accepted) != 3 {
		t.Fatalf("expected all 3 legacy records repaired and accepted, got %d (rejected: %+v)", len(accepted), rejected)
	}
	names := map[string]bool{}
	for _, c := range accepted {
		names[c.Name] = true
		if c.WebsiteDomain == "shorturl.at" {
			t.Errorf("%s: shortener domain must never be stored as canonical website domain", c.Name)
		}
	}
	if !names["Sicapo"] {
		t.Errorf("legacy title artifacts should be repaired to bare name, got %v", names)
	}
}

func TestTopReasons(t *testing.T) {
	got := TopReasons(map[string]int{"a": 5, "b": 2, "c": 9}, 2)
	if len(got) != 2 || got[0] != "c (9)" || got[1] != "a (5)" {
		t.Errorf("TopReasons = %v", got)
	}
}

func TestValidateGraphBeforeExport(t *testing.T) {
	// Construct a valid graph first
	g := &graph.KnowledgeGraph{
		Nodes: make(map[string]*graph.Node),
	}

	compNode := &graph.Node{
		ID:            "comp_acme",
		Type:          graph.NodeTypeCandidateCompany,
		Value:         "https://linkedin.com/company/acme",
		CanonicalName: "Acme Analytics",
		Confidence:    85,
		Properties: map[string]string{
			"name":                   "Acme Analytics",
			"linkedin_url":           "https://linkedin.com/company/acme",
			"website":                "https://acme.io",
			"employees":              "51-200",
			"industry":               "Software",
			"description":            "B2B SaaS Analytics",
			"name_provenance":        `{"source_url":"https://linkedin.com/company/acme","confidence":95}`,
			"website_provenance":     `{"source_url":"https://linkedin.com/company/acme","confidence":95}`,
			"employees_provenance":   `{"source_url":"https://linkedin.com/company/acme","confidence":95}`,
			"industry_provenance":    `{"source_url":"https://linkedin.com/company/acme","confidence":95}`,
			"description_provenance": `{"source_url":"https://linkedin.com/company/acme","confidence":95}`,
		},
	}
	g.AddNode(compNode)
	compNode.SourceCount = 1

	evNode := &graph.Node{
		ID:            "ev_name_hash",
		Type:          graph.NodeTypeEvidence,
		Value:         "https://linkedin.com/company/acme",
		CanonicalName: "Name: Acme Analytics",
		Confidence:    95,
		Properties: map[string]string{
			"url":         "https://linkedin.com/company/acme",
			"domain":      "linkedin.com",
			"field":       "name",
			"value":       "Acme Analytics",
			"extractor":   "voyager",
			"source_tier": "Tier 1",
			"timestamp":   "2026-07-07T00:00:00Z",
		},
	}
	g.AddNode(evNode)
	evNode.SourceCount = 1

	relID := graph.GenerateRelationshipID(compNode.ID, evNode.ID, graph.RelTypeHasEvidence)
	rel := &graph.Relationship{
		ID:         relID,
		SourceID:   compNode.ID,
		TargetID:   evNode.ID,
		Type:       graph.RelTypeHasEvidence,
		Confidence: 95,
	}
	_ = g.AddRelationship(rel)

	// Populate EvidenceIDs and Relationships correctly to start
	compNode.EvidenceIDs = []string{evNode.ID}
	compNode.Relationships = []string{relID}
	evNode.Relationships = []string{relID}

	report := ValidateGraphIntegrity(g)
	if !report.Passed {
		t.Fatalf("expected initial valid graph to pass validation, got errors: %v", report.Errors)
	}

	// 1. Induce error: empty canonical name
	compNode.CanonicalName = ""
	report = ValidateGraphIntegrity(g)
	if report.Passed {
		t.Error("expected failure with empty canonical name")
	}
	compNode.CanonicalName = "Acme Analytics" // restore

	// 2. Induce error: nil evidence_ids
	compNode.EvidenceIDs = nil
	report = ValidateGraphIntegrity(g)
	if report.Passed {
		t.Error("expected failure when evidence_ids is nil")
	}
	compNode.EvidenceIDs = []string{evNode.ID} // restore

	// 3. Induce error: duplicate evidence_ids
	compNode.EvidenceIDs = []string{evNode.ID, evNode.ID}
	report = ValidateGraphIntegrity(g)
	if report.Passed {
		t.Error("expected failure with duplicate evidence_ids")
	}
	compNode.EvidenceIDs = []string{evNode.ID} // restore

	// 4. Induce error: nonexistent evidence ID
	compNode.EvidenceIDs = []string{"ev_does_not_exist"}
	report = ValidateGraphIntegrity(g)
	if report.Passed {
		t.Error("expected failure with nonexistent Evidence ID")
	}
	compNode.EvidenceIDs = []string{evNode.ID} // restore

	// 5. Induce error: missing HAS_EVIDENCE relationship
	g.Relationships = nil
	report = ValidateGraphIntegrity(g)
	if report.Passed {
		t.Error("expected failure when relationship is missing")
	}
}

func TestCandidateCompanyMergePreservesEvidence(t *testing.T) {
	c1 := merge.CandidateCompany{
		Name:          "Acme",
		LinkedInURL:   "https://www.linkedin.com/company/acme",
		EvidenceIDs:   []string{"ev1"},
		Relationships: []string{"rel1"},
	}
	c2 := merge.CandidateCompany{
		Name:          "Acme Analytics",
		LinkedInURL:   "https://www.linkedin.com/company/acme",
		EvidenceIDs:   []string{"ev2"},
		Relationships: []string{"rel2"},
	}

	merged := merge.Merge([]merge.CandidateCompany{c1, c2})
	if len(merged) != 1 {
		t.Fatalf("expected 1 merged company, got %d", len(merged))
	}
	m := merged[0]
	if len(m.EvidenceIDs) != 2 || !testContains(m.EvidenceIDs, "ev1") || !testContains(m.EvidenceIDs, "ev2") {
		t.Errorf("merged evidence_ids mismatch: %v", m.EvidenceIDs)
	}
	if len(m.Relationships) != 2 || !testContains(m.Relationships, "rel1") || !testContains(m.Relationships, "rel2") {
		t.Errorf("merged relationships mismatch: %v", m.Relationships)
	}
}

func testContains(arr []string, s string) bool {
	for _, item := range arr {
		if item == s {
			return true
		}
	}
	return false
}
