package outbound

import (
	"math/rand"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestPhaseRotation(t *testing.T) {
	if PhaseForRunIndex(0) != PhaseJobChangeMajority {
		t.Fatal("run 0 should be job_change majority")
	}
	if PhaseForRunIndex(1) != PhaseHiringMajority {
		t.Fatal("run 1 should be hiring majority")
	}
	if PhaseForRunIndex(2) != PhaseJobChangeMajority {
		t.Fatal("run 2 should be job_change majority")
	}
}

func TestPlanSlotsJobChangeMajority(t *testing.T) {
	take, total := PlanSlotsForPhase(map[string]int{
		signalstore.KindJobChange: 40,
		signalstore.KindHiring:    20,
		signalstore.KindICPMatch:  20,
	}, PhaseJobChangeMajority, false)
	if total != BatchTarget {
		t.Fatalf("total = %d, want %d", total, BatchTarget)
	}
	if take[signalstore.KindJobChange] != JCMajorityJobChange {
		t.Errorf("job_change = %d, want %d", take[signalstore.KindJobChange], JCMajorityJobChange)
	}
	if take[signalstore.KindHiring] != JCMajorityHiring {
		t.Errorf("hiring = %d, want %d", take[signalstore.KindHiring], JCMajorityHiring)
	}
	if take[signalstore.KindICPMatch] != JCMajorityICP {
		t.Errorf("icp = %d, want %d", take[signalstore.KindICPMatch], JCMajorityICP)
	}
}

func TestPlanSlotsHiringMajority(t *testing.T) {
	take, total := PlanSlotsForPhase(map[string]int{
		signalstore.KindJobChange: 40,
		signalstore.KindHiring:    40,
		signalstore.KindICPMatch:  20,
	}, PhaseHiringMajority, false)
	if total != BatchTarget {
		t.Fatalf("total = %d, want %d", total, BatchTarget)
	}
	if take[signalstore.KindHiring] != HireMajorityHiring {
		t.Errorf("hiring = %d, want %d", take[signalstore.KindHiring], HireMajorityHiring)
	}
	if take[signalstore.KindJobChange] != HireMajorityJobChange {
		t.Errorf("job_change = %d, want %d", take[signalstore.KindJobChange], HireMajorityJobChange)
	}
}

func TestPlanSlotsHiringDryFillsJobChange(t *testing.T) {
	take, total := PlanSlotsForPhase(map[string]int{
		signalstore.KindJobChange: 50,
		signalstore.KindHiring:    2,
		signalstore.KindICPMatch:  3,
	}, PhaseJobChangeMajority, false)
	if take[signalstore.KindHiring] != 2 {
		t.Errorf("hiring = %d", take[signalstore.KindHiring])
	}
	if total < BatchSoftFloor-5 {
		t.Fatalf("total = %d, expected fill toward floor", total)
	}
}

func TestPlanSlotsOverfill(t *testing.T) {
	take, total := PlanSlots(map[string]int{
		signalstore.KindJobChange: 100,
	}, true)
	if take[signalstore.KindJobChange] < BatchTarget {
		t.Errorf("job_change = %d, want ≥%d with overfill", take[signalstore.KindJobChange], BatchTarget)
	}
	if total < BatchTarget {
		t.Errorf("total = %d", total)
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
