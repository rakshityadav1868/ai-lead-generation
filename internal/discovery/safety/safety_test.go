package safety

import (
	"context"
	"testing"
)

type mockBrowserEvaluator struct {
	evals []string
}

func (m *mockBrowserEvaluator) Evaluate(expr string, res interface{}) error {
	m.evals = append(m.evals, expr)
	return nil
}

func TestHealthTracker(t *testing.T) {
	tracker := NewHealthTracker(ProfileFast)

	// Initial check
	score, profile := tracker.GetHealth()
	if score != 100 || profile != ProfileFast {
		t.Errorf("expected 100/ProfileFast, got %d/%s", score, profile)
	}

	// Trigger rate limit event
	tracker.Update(SafetyEvent{
		Type: EventRateLimited,
	})
	score, profile = tracker.GetHealth()
	if score != 75 || profile != ProfileBalanced {
		t.Errorf("expected 75/ProfileBalanced after rate limit, got %d/%s", score, profile)
	}

	// Trigger captcha event
	tracker.Update(SafetyEvent{
		Type: EventCaptcha,
	})
	score, _ = tracker.GetHealth()
	if score != 0 {
		t.Errorf("expected 0 health after captcha, got %d", score)
	}
}

func TestRiskBudget(t *testing.T) {
	budget := NewRiskBudget(10)
	if !budget.CanAfford(5) {
		t.Errorf("expected to afford 5")
	}
	if !budget.Consume(5) {
		t.Errorf("expected to consume 5")
	}
	if budget.GetRemaining() != 5 {
		t.Errorf("expected 5 remaining, got %d", budget.GetRemaining())
	}
	if budget.Consume(6) {
		t.Errorf("expected to fail consuming 6")
	}
}

func TestBehaviorEngine(t *testing.T) {
	engine := NewBehaviorEngine()

	// Balanced profile delay
	d := engine.GetDelay(ActionSearch, ProfileBalanced, 100)
	if d <= 0 {
		t.Errorf("balanced search delay should be positive, got: %s", d)
	}

	// Warning scale penalty (60-79 health)
	dWarning := engine.GetDelay(ActionSearch, ProfileBalanced, 70)
	if dWarning <= 0 {
		t.Errorf("warning scaled delay should be positive, got: %s", dWarning)
	}
}

func TestHumanScroll(t *testing.T) {
	b := &mockBrowserEvaluator{}
	ctx := context.Background()

	err := HumanScroll(ctx, b, 2)
	if err != nil {
		t.Errorf("expected no error, got %v", err)
	}

	if len(b.evals) == 0 {
		t.Errorf("expected evaluate calls for scrolling")
	}
}

func TestCheckpointManager(t *testing.T) {
	dir := t.TempDir()
	mgr := NewCheckpointManager(dir)

	state := CheckpointState{
		CurrentQueryIndex:   2,
		CurrentQueryText:    "test query",
		CurrentPage:         1,
		DiscoveredCompanies: []string{"http://co1.com"},
		ProcessedCompanyIDs: []string{"http://visited.com"},
		RemainingRiskBudget: 80,
	}

	err := mgr.Save(state)
	if err != nil {
		t.Fatalf("failed to save checkpoint: %v", err)
	}

	loaded, err := mgr.Load()
	if err != nil {
		t.Fatalf("failed to load checkpoint: %v", err)
	}

	if loaded.CurrentQueryText != "test query" || len(loaded.DiscoveredCompanies) != 1 {
		t.Errorf("checkpoint load mismatch: %+v", loaded)
	}
}
