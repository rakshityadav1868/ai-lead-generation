// Package outbound holds the pure math of the automated outbound loop: the
// mixed-signal batch quota split, the invite ranking score, the rolling-window
// budgets, and the humanized post-accept message delay. Everything here is
// deterministic (or takes an explicit rand source) so the safety-critical
// numbers - 35+ leads per batch, 10 invites per window - are unit-testable.
package outbound

import (
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// Batch shape: at least ~40 new unique qualified leads per discovery run.
// Three product signals: job_change, hiring (company hiring for ICP title + proof),
// and icp_match (Matches your ICP filler).
//
// Top-of-funnel pulls 500–1000 candidates; the strict gate cuts to survivors.
// Slot targets below are the post-gate ingest mix (not the raw Clay pull size).
//
// Runs rotate majority so a 30-day plan does not exhaust only job-change ≤150d:
//   even runs → job_change majority
//   odd runs  → hiring majority
const (
	BatchTarget    = 40
	BatchSoftFloor = 40

	// JobChangeMajority (even run index): majority recent job changes.
	JCMajorityJobChange = 26
	JCMajorityHiring    = 8
	JCMajorityICP       = 6 // 26+8+6 = 40

	// HiringMajority (odd run index): majority company-hiring-for-ICP-title.
	HireMajorityHiring    = 22
	HireMajorityJobChange = 12
	HireMajorityICP       = 6 // 22+12+6 = 40

	JobChangeCap = 32
	HiringCap    = 28
	ICPCap       = 14
)

// Send pacing: up to 10 connection requests and 10 first messages per account
// per rolling 24h (hard caps - no headroom slot).
const (
	InviteWindowSize     = 10
	InviteRolling24hCap  = 10
	MessageRolling24hCap = 10
)

// RunPhase is which mix to use for this discovery/launch batch.
type RunPhase int

const (
	// PhaseJobChangeMajority: ~20–25 job change, ~6–7 hiring, rest ICP.
	PhaseJobChangeMajority RunPhase = 0
	// PhaseHiringMajority: hiring is the bulk of the run; job change still present.
	PhaseHiringMajority RunPhase = 1
)

// PhaseForRunIndex picks the mix from how many batches this campaign has already run.
// runIndex 0,2,4… → job_change majority; 1,3,5… → hiring majority.
func PhaseForRunIndex(runIndex int) RunPhase {
	if runIndex < 0 {
		runIndex = 0
	}
	if runIndex%2 == 0 {
		return PhaseJobChangeMajority
	}
	return PhaseHiringMajority
}

// SlotTargets returns the default (job-change majority) mix.
func SlotTargets() map[string]int {
	return SlotTargetsForPhase(PhaseJobChangeMajority)
}

// SlotTargetsForPhase returns per-signal targets for one discovery/launch run.
func SlotTargetsForPhase(phase RunPhase) map[string]int {
	if phase == PhaseHiringMajority {
		return map[string]int{
			signalstore.KindJobChange: HireMajorityJobChange, // still some strategic window
			signalstore.KindHiring:    HireMajorityHiring,
			signalstore.KindICPMatch:  HireMajorityICP,
		}
	}
	return map[string]int{
		signalstore.KindJobChange: JCMajorityJobChange,
		signalstore.KindHiring:    JCMajorityHiring,
		signalstore.KindICPMatch:  JCMajorityICP,
	}
}

// PlanSlots computes how many leads to take from each signal given availability.
// Deficit fills in product order so total aims at BatchTarget (≥35).
func PlanSlots(available map[string]int, allowOverfill bool) (take map[string]int, total int) {
	return PlanSlotsForPhase(available, PhaseJobChangeMajority, allowOverfill)
}

// PlanSlotsForPhase is PlanSlots with an explicit rotation phase.
func PlanSlotsForPhase(available map[string]int, phase RunPhase, allowOverfill bool) (take map[string]int, total int) {
	targets := SlotTargetsForPhase(phase)
	take = make(map[string]int, len(targets))
	for kind, want := range targets {
		take[kind] = min(available[kind], want)
		total += take[kind]
	}

	deficit := BatchTarget - total
	// Caps for overfill when one source is dry (keeps mix healthy for 30d plans).
	caps := map[string]int{
		signalstore.KindJobChange: JobChangeCap,
		signalstore.KindHiring:    HiringCap,
		signalstore.KindICPMatch:  ICPCap,
	}
	if allowOverfill {
		caps[signalstore.KindJobChange] = BatchTarget
		caps[signalstore.KindHiring] = BatchTarget
	}

	// Prefer filling the minority of this phase first, then the majority, then ICP.
	var fillOrder []string
	if phase == PhaseHiringMajority {
		fillOrder = []string{
			signalstore.KindJobChange,
			signalstore.KindICPMatch,
			signalstore.KindHiring,
		}
	} else {
		fillOrder = []string{
			signalstore.KindHiring,
			signalstore.KindICPMatch,
			signalstore.KindJobChange,
		}
	}
	for _, kind := range fillOrder {
		if deficit <= 0 {
			break
		}
		surplus := available[kind] - take[kind]
		room := caps[kind] - take[kind]
		extra := min(deficit, min(surplus, room))
		if extra > 0 {
			take[kind] += extra
			total += extra
			deficit -= extra
		}
	}
	return take, total
}

// BatchStatus labels a finished batch by how close it got to the target.
func BatchStatus(total int) string {
	if total >= BatchSoftFloor {
		return "complete"
	}
	return "degraded"
}
