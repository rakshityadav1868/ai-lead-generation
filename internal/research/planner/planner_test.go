package planner

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/research"
	"github.com/rakshityadav1868/ai-lead-generation/internal/research/icprules"
)

func fixtureRules() *icprules.RuleSet {
	return &icprules.RuleSet{
		Technologies:       []string{"react", "aws", "stripe", "kafka"},
		RequiredDimensions: []string{"identity", "scale", "business_model", "technology", "buying_signal"},
	}
}

func fixtureDossier() research.CompanyDossier {
	return research.CompanyDossier{ID: "acme", Name: "Acme", Website: "https://acme.io", WebsiteDomain: "acme.io"}
}

func TestPlanIsDeterministicAndBounded(t *testing.T) {
	d := fixtureDossier()
	rules := fixtureRules()

	a := Plan(d, rules, 8)
	b := Plan(d, rules, 8)
	if len(a) != len(b) {
		t.Fatal("plan must be deterministic")
	}
	for i := range a {
		if a[i].ID != b[i].ID || a[i].Query != b[i].Query {
			t.Fatalf("plan must be deterministic: %+v != %+v", a[i], b[i])
		}
	}

	if len(a) == 0 || a[0].Type != research.TaskFetchWebsitePages {
		t.Fatal("website fetch (Tier-1 evidence) must be the first task")
	}
	if capped := Plan(d, rules, 2); len(capped) > 2 {
		t.Errorf("plan must respect the task budget, got %d tasks", len(capped))
	}
}

func TestPlanSkipsUnrequiredObjectives(t *testing.T) {
	d := fixtureDossier()
	rules := &icprules.RuleSet{RequiredDimensions: []string{"identity"}}

	for _, task := range Plan(d, rules, 8) {
		if task.Type == research.TaskSearchPricing {
			t.Error("pricing search targets business_model, which is not required here")
		}
	}
}

func TestPlanGapsTargetsOnlyGaps(t *testing.T) {
	d := fixtureDossier()
	rules := fixtureRules()

	tasks := PlanGaps(d, rules, []research.Dimension{research.DimBusinessModel}, 8)
	if len(tasks) == 0 {
		t.Fatal("expected gap tasks for business_model")
	}
	for _, task := range tasks {
		hits := false
		for _, obj := range task.Objectives {
			if obj == research.DimBusinessModel {
				hits = true
			}
		}
		if !hits {
			t.Errorf("gap task %s does not target the gap dimension", task.Type)
		}
	}
}

func TestPlanWithoutNameOrWebsite(t *testing.T) {
	rules := fixtureRules()
	if tasks := Plan(research.CompanyDossier{ID: "x"}, rules, 8); len(tasks) != 0 {
		t.Errorf("no name and no website should plan no tasks, got %d", len(tasks))
	}
}
