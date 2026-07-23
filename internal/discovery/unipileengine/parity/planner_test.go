package parity

import (
	"context"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/unipileengine"
)

func TestPlanPeopleSearch_UsesLLMPlan(t *testing.T) {
	m := mockLLM(`{"titles":["VP Sales","Head of Sales","Sales Director","Account Executive","CRO","Founder","CEO","Owner","VP Revenue","Sales Manager"],
		"keywords":["sales","revenue","quota","pipeline","account executive","sales leader","gtm","closing"],
		"postKeywords":["hiring sales rep","cant hit quota","best CRM","sales advice","switching CRM","sales hiring"],
		"locations":["United States"]}`)
	plan := PlanPeopleSearch(context.Background(), m, PlanInput{
		Product:    unipileengine.ProductProfile{Name: "Acme"},
		SeedTitles: []string{"VP Sales"},
		Locations:  []string{"United States"},
	})
	if len(plan.Titles) < 8 {
		t.Errorf("titles = %d, want >= 8", len(plan.Titles))
	}
	if len(plan.Keywords) < 8 {
		t.Errorf("keywords = %d, want >= 8", len(plan.Keywords))
	}
	if len(plan.PostKeywords) < 6 {
		t.Errorf("postKeywords = %d, want >= 6", len(plan.PostKeywords))
	}
	if plan.Titles[0] != "VP Sales" {
		t.Errorf("titles[0] = %q", plan.Titles[0])
	}
}

func TestPlanPeopleSearch_BackfillsShortLLMPlan(t *testing.T) {
	// LLM returns too few titles; planner backfills from the deterministic plan
	// to meet the 8-title minimum.
	m := mockLLM(`{"titles":["VP Sales","Head of Sales"],"keywords":["sales"],"postKeywords":["hiring"]}`)
	plan := PlanPeopleSearch(context.Background(), m, PlanInput{
		Product:    unipileengine.ProductProfile{Name: "Acme"},
		SeedTitles: []string{"VP Sales"},
	})
	if len(plan.Titles) < 8 {
		t.Errorf("titles = %d, want backfilled to >= 8: %v", len(plan.Titles), plan.Titles)
	}
	if len(plan.PostKeywords) < 6 {
		t.Errorf("postKeywords = %d, want backfilled to >= 6", len(plan.PostKeywords))
	}
}

func TestPlanPeopleSearch_FallsBackWhenNoLLM(t *testing.T) {
	plan := PlanPeopleSearch(context.Background(), nil, PlanInput{
		Product:    unipileengine.ProductProfile{Name: "Acme"},
		SeedTitles: []string{"VP Sales"},
		Locations:  []string{"United States"},
	})
	if len(plan.Titles) < 8 {
		t.Errorf("fallback titles = %d, want >= 8", len(plan.Titles))
	}
	if len(plan.Keywords) < 8 {
		t.Errorf("fallback keywords = %d, want >= 8", len(plan.Keywords))
	}
	if len(plan.PostKeywords) < 6 {
		t.Errorf("fallback postKeywords = %d, want >= 6", len(plan.PostKeywords))
	}
}

func TestPlanPeopleSearch_FallsBackOnGarbage(t *testing.T) {
	plan := PlanPeopleSearch(context.Background(), mockLLM(`not json at all`), PlanInput{
		Product:    unipileengine.ProductProfile{Name: "Acme"},
		SeedTitles: []string{"Head of Marketing"},
	})
	if len(plan.Titles) < 8 {
		t.Errorf("titles = %d, want fallback >= 8", len(plan.Titles))
	}
}

func TestExpandTitles_MeetsMinimumFromOneSeed(t *testing.T) {
	got := expandTitles([]string{"Head of Sales"})
	if len(got) < 8 {
		t.Fatalf("expanded = %d, want >= 8: %v", len(got), got)
	}
	if got[0] != "Head of Sales" {
		t.Errorf("first = %q, want seed preserved", got[0])
	}
}

func TestFunctionWord(t *testing.T) {
	cases := map[string]string{
		"Head of Sales":   "Sales",
		"VP of Marketing": "Marketing",
		"Director of Ops": "Ops",
		"Sales":           "Sales",
	}
	for in, want := range cases {
		if got := functionWord(in); got != want {
			t.Errorf("functionWord(%q) = %q, want %q", in, got, want)
		}
	}
}
