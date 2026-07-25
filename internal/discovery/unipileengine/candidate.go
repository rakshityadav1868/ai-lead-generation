package unipileengine

import (
	"sort"
	"strings"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/unipile"
)

// Signal is one piece of evidence that surfaced a candidate, tying them back to
// the source that produced them.
type Signal struct {
	Type   SignalType
	Source string // human-readable ("Commented on competitor post", the query, …)
}

// Candidate is a person collected during a run, before enrichment/scoring. The
// same person can accumulate several signals (they showed up in a search AND
// commented on a competitor post) — that multi-signal agreement raises priority.
type Candidate struct {
	Profile         unipile.Profile
	Signals         []Signal
	TitleMatched    bool
	LocationMatched bool // location is present AND already in a target region
	Priority        int
}

// addSignal appends a signal, deduping identical (type, source) pairs so the
// same evidence is never double-counted.
func (c *Candidate) addSignal(s Signal) {
	for _, existing := range c.Signals {
		if existing.Type == s.Type && existing.Source == s.Source {
			return
		}
	}
	c.Signals = append(c.Signals, s)
}

// primarySignal returns the strongest signal type (highest weight) attached to
// the candidate — used as the lead's provenance.
func (c *Candidate) primarySignal() SignalType {
	best := SignalType("")
	bestW := -1
	for _, s := range c.Signals {
		if w := s.Type.Weight(); w > bestW {
			bestW = w
			best = s.Type
		}
	}
	return best
}

// computePriority scores a candidate: summed signal weights + a title-match
// bonus + an in-region bonus + a multi-signal bonus per extra signal. Higher =
// enrich/score first. Mirrors Omentir's candidatePriority: the in-region bonus
// makes an already-visibly-in-region candidate outrank an unknown one, so the
// scarce profile-view budget is spent on leads that won't enrich into
// out-of-region rejects; the multi-signal bonus counts every extra signal
// (not just distinct types), rewarding a person who showed up repeatedly.
func (c *Candidate) computePriority(lim Limits) {
	score := 0
	for _, s := range c.Signals {
		score += s.Type.Weight()
	}
	if c.TitleMatched {
		score += lim.PriorityTitleBonus
	}
	if c.LocationMatched {
		score += lim.PriorityLocationBonus
	}
	if extra := len(c.Signals) - 1; extra > 0 {
		score += extra * lim.MultiSignalBonus
	}
	c.Priority = score
}

// filterByTargetTitle drops candidates whose title is clearly outside the buyer
// function, BEFORE anything is spent on them. This is the cheapest filter in the
// pipeline and the highest-leverage: every candidate kept here competes for the
// run's enrichment budget (live profile views), so an off-function title left in
// the list costs a view that a real buyer could have had.
//
// Two candidates are always kept, matching Omentir:
//   - no title at all — enrichment fills it in, then scoring decides
//   - no target titles configured — nothing to filter against
func filterByTargetTitle(cands []*Candidate, targetTitles []string) []*Candidate {
	if len(targetTitles) == 0 {
		return cands
	}
	out := cands[:0]
	for _, c := range cands {
		if strings.TrimSpace(c.Profile.Headline) == "" ||
			matchesTargetTitle(c.Profile.Headline, targetTitles) {
			out = append(out, c)
		}
	}
	return out
}

// rankCandidates computes title-match, in-region, and priority for every
// candidate and returns them sorted by priority descending (stable, so equal
// priorities keep insertion order for determinism).
func rankCandidates(cands []*Candidate, targetTitles, regions []string, lim Limits) {
	for _, c := range cands {
		c.TitleMatched = matchesTargetTitle(c.Profile.Headline, targetTitles)
		// Only a location we can already see AND that is in-region earns the
		// bonus; a blank location is unknown, not in-region.
		c.LocationMatched = strings.TrimSpace(c.Profile.Location) != "" &&
			inRegion(c.Profile.Location, regions)
		c.computePriority(lim)
	}
	sort.SliceStable(cands, func(i, j int) bool {
		return cands[i].Priority > cands[j].Priority
	})
}

// inRegion lives in geo.go — the alias-aware, whole-phrase location matcher
// ported from Omentir. Kept there so this file stays focused on candidate
// ranking.
