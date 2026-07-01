package merge

import (
	"testing"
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
