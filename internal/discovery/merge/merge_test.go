package merge

import (
	"fmt"
	"testing"
	"time"
)

func TestEntityResolutionTiers(t *testing.T) {
	// Case 1: Same LinkedIn URL -> Merged immediately
	c1 := CandidateCompany{
		Name:        "OpenAI Inc.",
		LinkedInURL: "https://www.linkedin.com/company/openai?trk=abc",
		Website:     "https://openai.com",
	}
	c2 := CandidateCompany{
		Name:        "OpenAI LLC",
		LinkedInURL: "linkedin.com/company/openai/",
		Website:     "https://www.openai.com",
	}
	merged1 := Merge([]CandidateCompany{c1, c2})
	if len(merged1) != 1 {
		t.Errorf("Expected OpenAI to be merged based on URL/Website, got %d companies", len(merged1))
	}

	// Case 2: Website Mismatch -> Must NOT merge
	c3 := CandidateCompany{
		Name:        "Graphiti",
		LinkedInURL: "",
		Website:     "https://graphiti.io",
	}
	c4 := CandidateCompany{
		Name:        "Graphiti Labs",
		LinkedInURL: "",
		Website:     "https://graphitilabs.com",
	}
	merged2 := Merge([]CandidateCompany{c3, c4})
	if len(merged2) != 2 {
		t.Errorf("Expected different websites to remain separate, got %d", len(merged2))
	}

	// Case 3: Normalized name exact match without website/linkedin
	c5 := CandidateCompany{
		Name:     "Graphiti Inc",
		Industry: "Design Software",
	}
	c6 := CandidateCompany{
		Name:     "Graphiti™",
		Industry: "Design Software",
	}
	merged3 := Merge([]CandidateCompany{c5, c6})
	if len(merged3) != 1 {
		t.Errorf("Expected normalized names with matching industry to merge, got %d", len(merged3))
	}

	// Case 4: Stable ID priority resolution
	c7 := CandidateCompany{
		Name:        "Valere: Overview",
		LinkedInURL: "https://linkedin.com/company/valereglobal/",
	}
	id := ResolveStableID(c7)
	if id != "valereglobal" {
		t.Errorf("Expected stable ID to be 'valereglobal', got %q", id)
	}
}

func TestConfidenceScoreAndExplainability(t *testing.T) {
	// Case 1: 10 Hiring signals -> Confidence around 47 (approx 50)
	c1 := CandidateCompany{
		Name: "HiringSpree Inc",
	}
	now := time.Now()
	for i := 0; i < 10; i++ {
		c1.Evidence = append(c1.Evidence, Evidence{
			Type:        EvidenceTypeHiring,
			Source:      "Signal Extractor",
			Timestamp:   now,
			Description: fmt.Sprintf("Active hiring for SDRs position %d", i),
		})
	}
	c1.Rebuild()
	if c1.Confidence < 40 || c1.Confidence > 55 {
		t.Errorf("Expected confidence for 10 hiring signals to be around 50, got %d", c1.Confidence)
	}
	hasHiringReason := false
	for _, reason := range c1.ConfidenceReasons {
		if reason == "✓ Hiring" {
			hasHiringReason = true
			break
		}
	}
	if !hasHiringReason {
		t.Error("Expected '✓ Hiring' in confidence reasons")
	}

	// Case 2: Diverse signals (Hiring, Funding, FounderPost, Technology, Competitor) -> Confidence around 90+
	c2 := CandidateCompany{
		Name: "Diverse Tech",
	}
	c2.Evidence = []Evidence{
		{Type: EvidenceTypeWebsite, Source: "Website", Timestamp: now, Description: "Website verified"},
		{Type: EvidenceTypeHiring, Source: "Signal Extractor", Timestamp: now, Description: "Hiring developers"},
		{Type: EvidenceTypeFunding, Source: "Signal Extractor", Timestamp: now, Description: "Raised $10M Series A"},
		{Type: EvidenceTypeFounderPost, Source: "LinkedIn Post", Timestamp: now, Description: "Post by Founder"},
		{Type: EvidenceTypeTechnology, Source: "Signal Extractor", Timestamp: now, Description: "Uses HubSpot"},
		{Type: EvidenceTypeCompetitor, Source: "Signal Extractor", Timestamp: now, Description: "Mentions competitor Clerk"},
	}
	c2.Rebuild()
	if c2.Confidence < 85 {
		t.Errorf("Expected high confidence for diverse evidence stack, got %d", c2.Confidence)
	}

	// Check reasons checklist
	expectedReasons := []string{"✓ Website Verified", "✓ Hiring", "✓ Funding", "✓ Founder discussing AI/pain points", "✓ Verified Technology stack", "✓ Competitor mentions detected"}
	for _, expected := range expectedReasons {
		found := false
		for _, r := range c2.ConfidenceReasons {
			if r == expected {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Missing expected confidence reason: %q", expected)
		}
	}
}

func TestQueryLineageClassificationAndTimeline(t *testing.T) {
	fetchedTime := time.Date(2026, 7, 3, 12, 0, 0, 0, time.UTC)

	// Discovered via Planner Query
	c1 := CandidateCompany{
		Name:                  "Planner Target",
		DiscoveredFromQueries: []string{"developer auth startup"},
		ParentQuery:           "",
		ExpansionType:         "",
		FirstSeen:             fetchedTime.Format(time.RFC3339),
	}
	merged1 := Merge([]CandidateCompany{c1})
	if len(merged1) != 1 {
		t.Fatalf("expected 1 company")
	}
	m1 := merged1[0]
	if len(m1.PlannerQueries) != 1 || m1.PlannerQueries[0] != "developer auth startup" {
		t.Errorf("Expected planner query to be stored, got %v", m1.PlannerQueries)
	}
	if len(m1.ExpandedQueries) != 0 {
		t.Errorf("Expected no expanded queries, got %v", m1.ExpandedQueries)
	}

	// Discovered via Expanded Query
	c2 := CandidateCompany{
		Name:                  "Expanded Target",
		DiscoveredFromQueries: []string{"Clerk authentication alternatives"},
		ParentQuery:           "developer auth startup",
		ExpansionType:         "competitor_alternatives",
		FirstSeen:             fetchedTime.Format(time.RFC3339),
	}
	merged2 := Merge([]CandidateCompany{c2})
	m2 := merged2[0]
	if len(m2.ExpandedQueries) != 1 || m2.ExpandedQueries[0] != "Clerk authentication alternatives" {
		t.Errorf("Expected expanded query to be stored, got %v", m2.ExpandedQueries)
	}
	if len(m2.PlannerQueries) != 0 {
		t.Errorf("Expected no planner queries, got %v", m2.PlannerQueries)
	}
}

func TestRepeatedDiscoveriesEnrichment(t *testing.T) {
	t1 := time.Date(2026, 7, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 7, 2, 11, 0, 0, 0, time.UTC)
	t3 := time.Date(2026, 7, 3, 12, 0, 0, 0, time.UTC)

	// Day 1: Hiring
	c1 := CandidateCompany{
		Name:                  "Enriched Corp",
		LinkedInURL:           "linkedin.com/company/enrichedcorp",
		Website:               "enrichedcorp.com",
		DiscoverySources:      []string{"LinkedIn Company Search"},
		DiscoveredFromQueries: []string{"gtm tools"},
		Signals:               []string{"[Hiring Event] Hiring first SDR"},
		FirstSeen:             t1.Format(time.RFC3339),
		LastSeen:              t1.Format(time.RFC3339),
	}

	// Day 2: Funding
	c2 := CandidateCompany{
		Name:                  "Enriched Corp",
		LinkedInURL:           "linkedin.com/company/enrichedcorp",
		Website:               "enrichedcorp.com",
		DiscoverySources:      []string{"LinkedIn Post Search"},
		DiscoveredFromQueries: []string{"enrichedcorp funding"},
		Signals:               []string{"[Growth Event] Series A $10M"},
		FirstSeen:             t2.Format(time.RFC3339),
		LastSeen:              t2.Format(time.RFC3339),
	}

	// Day 3: Founder Post
	c3 := CandidateCompany{
		Name:                  "Enriched Corp",
		LinkedInURL:           "linkedin.com/company/enrichedcorp",
		Website:               "enrichedcorp.com",
		DiscoverySources:      []string{"LinkedIn Post Search"},
		DiscoveredFromQueries: []string{"enrichedcorp founder post"},
		Signals:               nil,
		FirstSeen:             t3.Format(time.RFC3339),
		LastSeen:              t3.Format(time.RFC3339),
	}

	merged := Merge([]CandidateCompany{c1, c2, c3})
	if len(merged) != 1 {
		t.Fatalf("Expected duplicate companies to merge into 1, got %d", len(merged))
	}

	m := merged[0]
	if m.DiscoveryCount != 3 {
		t.Errorf("Expected DiscoveryCount = 3, got %d", m.DiscoveryCount)
	}

	// Verify timeline/evidence is sorted chronologically
	if len(m.Evidence) < 3 {
		t.Fatalf("Expected at least 3 evidence pieces, got %d", len(m.Evidence))
	}
	for i := 1; i < len(m.Evidence); i++ {
		if m.Evidence[i].Timestamp.Before(m.Evidence[i-1].Timestamp) {
			t.Errorf("Evidence at index %d is out of chronological order: %v comes before %v", i, m.Evidence[i].Timestamp, m.Evidence[i-1].Timestamp)
		}
	}

	// Verify history contains all 3 days
	if len(m.DiscoveryHistory) != 3 {
		t.Errorf("Expected 3 history items, got %d", len(m.DiscoveryHistory))
	}
}
