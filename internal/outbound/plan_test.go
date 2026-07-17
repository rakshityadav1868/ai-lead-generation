package outbound

import (
	"math/rand"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestPlanSlotsFullSources(t *testing.T) {
	take, total := PlanSlots(map[string]int{
		signalstore.KindJobChange: 40,
		signalstore.KindHiring:    20,
	}, false)
	if total != BatchTarget {
		t.Fatalf("total = %d, want %d", total, BatchTarget)
	}
	want := map[string]int{
		signalstore.KindJobChange: JobChangeTarget,
		signalstore.KindHiring:    HiringTarget,
	}
	for kind, n := range want {
		if take[kind] != n {
			t.Errorf("take[%s] = %d, want %d", kind, take[kind], n)
		}
	}
	if take[signalstore.KindCompetitorEngagement] != 0 {
		t.Errorf("competitor must not be planned, got %d", take[signalstore.KindCompetitorEngagement])
	}
}

func TestPlanSlotsHiringDry(t *testing.T) {
	take, total := PlanSlots(map[string]int{
		signalstore.KindJobChange: 50,
		signalstore.KindHiring:    3,
	}, false)
	if take[signalstore.KindHiring] != 3 {
		t.Errorf("hiring = %d, want 3", take[signalstore.KindHiring])
	}
	// 30+3 = 33 → deficit fills job_change up to JobChangeCap (40).
	if take[signalstore.KindJobChange] != JobChangeCap {
		t.Errorf("job_change = %d, want %d (fills deficit)", take[signalstore.KindJobChange], JobChangeCap)
	}
	if total != JobChangeCap+3 {
		t.Fatalf("total = %d, want %d", total, JobChangeCap+3)
	}
}

func TestPlanSlotsOnlyJobChange(t *testing.T) {
	take, total := PlanSlots(map[string]int{
		signalstore.KindJobChange: 100,
		signalstore.KindHiring:    10,
	}, false)
	// First pass 30+10; deficit fills hiring to max then job_change to JobChangeCap.
	if take[signalstore.KindJobChange] != JobChangeCap {
		t.Errorf("job_change = %d, want %d", take[signalstore.KindJobChange], JobChangeCap)
	}
	if take[signalstore.KindHiring] != 10 {
		t.Errorf("hiring = %d, want 10", take[signalstore.KindHiring])
	}
	if total != JobChangeCap+10 {
		t.Fatalf("total = %d", total)
	}
}

func TestPlanSlotsOverfill(t *testing.T) {
	take, total := PlanSlots(map[string]int{
		signalstore.KindJobChange: 100,
	}, true)
	if take[signalstore.KindJobChange] != JobChangeOverfillCap {
		t.Errorf("job_change = %d, want %d with overfill", take[signalstore.KindJobChange], JobChangeOverfillCap)
	}
	if total != JobChangeOverfillCap {
		t.Errorf("total = %d, want %d", total, JobChangeOverfillCap)
	}
}

func TestInviteBudget(t *testing.T) {
	cases := []struct {
		used, want int
	}{
		{0, InviteWindowSize},
		{1, 9},
		{9, 1},
		{10, 0},
		{20, 0},
	}
	for _, c := range cases {
		if got := InviteBudget(c.used); got != c.want {
			t.Errorf("InviteBudget(%d) = %d, want %d", c.used, got, c.want)
		}
	}
	if MessageBudget(10) != 0 || MessageBudget(4) != 6 {
		t.Errorf("MessageBudget arithmetic wrong: got %d,%d", MessageBudget(10), MessageBudget(4))
	}
}

func TestMessageDueAt(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	due := MessageDueAt(at, rng)
	if due.Before(at.Add(MessageDelayMin)) || !due.Before(at.Add(MessageDelayMax+time.Second)) {
		t.Fatalf("due %v out of range", due)
	}
}
