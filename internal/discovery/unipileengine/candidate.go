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
	Profile      unipile.Profile
	Signals      []Signal
	TitleMatched bool
	Priority     int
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

// computePriority scores a candidate: summed signal weights + a title-match bonus
// + a multi-signal bonus per extra distinct signal. Higher = enrich/score first.
func (c *Candidate) computePriority(lim Limits) {
	score := 0
	distinct := map[SignalType]struct{}{}
	for _, s := range c.Signals {
		score += s.Type.Weight()
		distinct[s.Type] = struct{}{}
	}
	if c.TitleMatched {
		score += lim.PriorityTitleBonus
	}
	if extra := len(distinct) - 1; extra > 0 {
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

// rankCandidates computes title-match + priority for every candidate and returns
// them sorted by priority descending (stable, so equal priorities keep insertion
// order for determinism).
func rankCandidates(cands []*Candidate, targetTitles []string, lim Limits) {
	for _, c := range cands {
		c.TitleMatched = matchesTargetTitle(c.Profile.Headline, targetTitles)
		c.computePriority(lim)
	}
	sort.SliceStable(cands, func(i, j int) bool {
		return cands[i].Priority > cands[j].Priority
	})
}

// inRegion reports whether a candidate location is acceptable for the target
// regions. It is deliberately conservative: an EMPTY/unknown location passes
// (search already scoped the query, and we don't waste the drop on missing
// data), and a non-empty location passes if it mentions any target region token.
// Only a non-empty location that matches NO target region is treated as
// out-of-region.
func inRegion(location string, regions []string) bool {
	loc := strings.ToLower(strings.TrimSpace(location))
	if loc == "" {
		return true // unknown — don't drop
	}
	if len(regions) == 0 {
		return true // no geo constraint
	}
	for _, r := range regions {
		for _, tok := range regionTokens(r) {
			if tok != "" && strings.Contains(loc, tok) {
				return true
			}
		}
	}
	return false
}

// regionTokens breaks a region into lowercased matchable tokens, plus a few
// common aliases so "United States" also matches "USA"/"US".
func regionTokens(region string) []string {
	r := strings.ToLower(strings.TrimSpace(region))
	if r == "" {
		return nil
	}
	toks := []string{r}
	for _, part := range strings.FieldsFunc(r, func(ru rune) bool {
		return ru == ',' || ru == '/' || ru == '|'
	}) {
		part = strings.TrimSpace(part)
		if part != "" && part != r {
			toks = append(toks, part)
		}
	}
	switch {
	case strings.Contains(r, "united states") || r == "usa" || r == "us" || r == "u.s.":
		toks = append(toks, "united states", "usa", "us", "u.s.", "america")
	case strings.Contains(r, "united kingdom") || r == "uk" || r == "u.k.":
		toks = append(toks, "united kingdom", "uk", "u.k.", "england", "britain")
	}
	return toks
}
