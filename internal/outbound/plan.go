// Package outbound holds the pure math of the automated outbound loop: the
// mixed-signal batch quota split, the invite ranking score, the rolling-window
// budgets, and the humanized post-accept message delay. Everything here is
// deterministic (or takes an explicit rand source) so the safety-critical
// numbers - 50 leads per batch, 10 invites per window, 11 per rolling 24h -
// are unit-testable without a database or a browser.
package outbound

import (
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// Batch shape: ~40–50 leads per 14h run across TWO signal kinds only:
// job_change (≤150d) and hiring (Matches your ICP). Competitor post reaction
// is not a product discovery signal. Discovery is Clay people-search only.
const (
	BatchTarget    = 50
	BatchSoftFloor = 40 // aim for ~40+ unique contacts per run

	JobChangeTarget = 30 // strategic window ≤150d
	HiringTarget    = 20 // Matches your ICP
	HiringMax       = 30

	JobChangeCap         = 40
	JobChangeOverfillCap = 50 // only with explicit overfill opt-in
)

// Send pacing: up to 10 connection requests and 10 first messages per account
// per rolling 24h (hard caps - no headroom slot).
const (
	InviteWindowSize     = 10
	InviteRolling24hCap  = 10
	MessageRolling24hCap = 10
)

// SlotTargets returns the per-signal targets for one Clay mixed batch (2 kinds).
func SlotTargets() map[string]int {
	return map[string]int{
		signalstore.KindJobChange: JobChangeTarget,
		signalstore.KindHiring:    HiringTarget,
	}
}

// PlanSlots computes how many leads to take from each Clay signal given how
// many candidates each kind actually returned. Deficit fills hiring →
// job_change last (capped).
func PlanSlots(available map[string]int, allowOverfill bool) (take map[string]int, total int) {
	targets := SlotTargets()
	take = make(map[string]int, len(targets))
	for kind, want := range targets {
		take[kind] = min(available[kind], want)
		total += take[kind]
	}

	deficit := BatchTarget - total
	jobChangeCap := JobChangeCap
	if allowOverfill {
		jobChangeCap = JobChangeOverfillCap
	}
	fillOrder := []struct {
		kind string
		cap  int
	}{
		{signalstore.KindHiring, HiringMax},
		{signalstore.KindJobChange, jobChangeCap},
	}
	for _, f := range fillOrder {
		if deficit <= 0 {
			break
		}
		surplus := available[f.kind] - take[f.kind]
		room := f.cap - take[f.kind]
		extra := min(deficit, min(surplus, room))
		if extra > 0 {
			take[f.kind] += extra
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
