package safety

import (
	"testing"
)

func TestSafetyScheduler_Reset(t *testing.T) {
	sched := NewSafetyScheduler(Config{
		Profile:    ProfileSafe,
		RiskBudget: 100,
	}, t.TempDir())

	// Drain budget
	budget := sched.Budget()
	for budget.CanAfford(RiskCompanyVisit) {
		budget.Consume(RiskCompanyVisit)
	}

	if !sched.IsBudgetExhausted() {
		t.Fatal("expected IsBudgetExhausted() == true after draining budget")
	}

	// Reset
	sched.Reset()

	if sched.IsBudgetExhausted() {
		t.Error("expected IsBudgetExhausted() == false after Reset()")
	}
	if got := budget.GetRemaining(); got != budget.InitialBudget {
		t.Errorf("after Reset(), remaining = %d; want %d", got, budget.InitialBudget)
	}
}

func TestSafetyScheduler_IsBudgetExhausted_Fresh(t *testing.T) {
	sched := NewSafetyScheduler(Config{
		Profile:    ProfileSafe,
		RiskBudget: 50,
	}, t.TempDir())
	if sched.IsBudgetExhausted() {
		t.Error("fresh scheduler should not report budget exhausted")
	}
}

func TestSafetyScheduler_IsBudgetExhausted_AfterDrain(t *testing.T) {
	sched := NewSafetyScheduler(Config{
		Profile:    ProfileSafe,
		RiskBudget: RiskCompanyVisit - 1, // budget less than the cost of one action
	}, t.TempDir())
	if !sched.IsBudgetExhausted() {
		t.Error("scheduler with budget < RiskCompanyVisit should report exhausted")
	}
}

