package qualification

import (
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/linkedin/types"
	"github.com/rakshityadav1868/ai-lead-generation/internal/graph"
	"github.com/rakshityadav1868/ai-lead-generation/internal/people"
)

// buildDiscoveryGraph returns a minimal Discovery graph with one candidate
// company (rich metadata) plus two evidence nodes wired to it, matching the
// on-disk shape produced by discovery persist.
func buildDiscoveryGraph(linkedInURL string) *graph.KnowledgeGraph {
	compID := graph.GenerateNodeID(graph.NodeTypeCandidateCompany, linkedInURL)
	evID := "ev_industry_test"
	g := &graph.KnowledgeGraph{
		Nodes: map[string]*graph.Node{
			compID: {
				ID:            compID,
				Type:          graph.NodeTypeCandidateCompany,
				Value:         linkedInURL,
				CanonicalName: "BlueSnap",
				EvidenceIDs:   []string{evID},
				Properties: map[string]string{
					"name":           "BlueSnap",
					"linkedin_url":   linkedInURL,
					"website":        "https://bluesnap.com",
					"description":    "BlueSnap is a global payment orchestration platform.",
					"industry":       "Payments Infrastructure",
					"employee_count": "201-500",
					"headquarters":   "Waltham, MA",
					"technologies":   "Go,Kubernetes,React",
					"buying_signals": "Hiring payments engineers|Expanding internationally",
					"specialities":   "payments,orchestration",
				},
				CreatedAt: time.Now(),
				UpdatedAt: time.Now(),
			},
			evID: {
				ID:            evID,
				Type:          graph.NodeTypeEvidence,
				Value:         linkedInURL,
				CanonicalName: "Industry: Payments Infrastructure",
				Confidence:    100,
				Properties:    map[string]string{"url": linkedInURL, "value": "Payments Infrastructure"},
			},
		},
	}
	return g
}

func TestMergeLeadInputs_EnrichesCompanyAndAttachesPeople(t *testing.T) {
	const url = "https://www.linkedin.com/company/bluesnap"
	g := buildDiscoveryGraph(url)
	pr := &people.PeopleResult{Companies: []people.CompanyPeople{{
		CompanyID:   url,
		CompanyName: "BlueSnap",
		Website:     "https://bluesnap.com",
		Status:      "ok",
		People: []people.Person{
			{Name: "Ada Lovelace", Title: "CTO", Confidence: 88},
		},
	}}}

	inputs := MergeLeadInputs("we sell payment infra", types.CustomerUnderstanding{}, LeadDataset{
		Discovery: g,
		People:    pr,
	})
	if len(inputs) != 1 {
		t.Fatalf("expected 1 merged lead, got %d", len(inputs))
	}
	in := inputs[0]

	// Company context must come from Discovery, not be empty.
	if in.Company.Description == "" {
		t.Error("expected company description populated from Discovery")
	}
	if in.Company.Industry != "Payments Infrastructure" {
		t.Errorf("expected industry from Discovery, got %q", in.Company.Industry)
	}
	if in.Company.Employees != "201-500" {
		t.Errorf("expected employees from Discovery, got %q", in.Company.Employees)
	}
	if len(in.Company.Technologies) != 3 {
		t.Errorf("expected 3 technologies, got %v", in.Company.Technologies)
	}
	if len(in.Company.BuyingSignals) != 2 {
		t.Errorf("expected 2 buying signals (pipe-split), got %v", in.Company.BuyingSignals)
	}
	if len(in.Evidence) == 0 {
		t.Error("expected evidence count > 0 from Discovery evidence nodes")
	}
	// People must be attached.
	if len(in.People) != 1 || in.People[0].Name != "Ada Lovelace" {
		t.Errorf("expected discovered person attached, got %+v", in.People)
	}
}

func TestMergeLeadInputs_DiscoveryOnlyCompanyStillEmitted(t *testing.T) {
	const url = "https://www.linkedin.com/company/ghostco"
	g := buildDiscoveryGraph(url)
	// People result covers a DIFFERENT company, so ghostco is Discovery-only.
	pr := &people.PeopleResult{Companies: []people.CompanyPeople{{
		CompanyID:   "https://www.linkedin.com/company/other",
		CompanyName: "Other",
	}}}

	inputs := MergeLeadInputs("desc", types.CustomerUnderstanding{}, LeadDataset{Discovery: g, People: pr})
	if len(inputs) != 2 {
		t.Fatalf("expected 2 leads (people-driven + discovery-only), got %d", len(inputs))
	}
	var found bool
	for _, in := range inputs {
		if in.Company.LinkedInURL == url {
			found = true
			if in.Company.Description == "" {
				t.Error("discovery-only company should still carry its description")
			}
			if len(in.People) != 0 {
				t.Errorf("discovery-only company should have no people, got %d", len(in.People))
			}
		}
	}
	if !found {
		t.Error("expected the discovery-only company to be emitted")
	}
}

func TestMergeCleanEmployeeCountDropsUnknown(t *testing.T) {
	if got := cleanEmployeeCount("Unknown"); got != "" {
		t.Errorf("expected Unknown sentinel to become empty, got %q", got)
	}
	if got := cleanEmployeeCount("51-200"); got != "51-200" {
		t.Errorf("expected real count preserved, got %q", got)
	}
}
