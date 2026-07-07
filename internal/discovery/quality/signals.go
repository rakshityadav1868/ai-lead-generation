package quality

import "strings"

// genericSignals are low-information phrases that carry no discovery value and
// must not become signal nodes — they are the same for almost every company.
var genericSignals = map[string]bool{
	"n/a":                true,
	"none":               true,
	"unknown":            true,
	"company":            true,
	"business":           true,
	"software":           true,
	"technology":         true,
	"saas":               true,
	"startup":            true,
	"growth":             true,
	"hiring":             true,
	"active on linkedin": true,
	"has a website":      true,
	"b2b":                true,
	"company profile":    true,
}

// metaSignalPrefixes mark internal bookkeeping strings the pipeline appends to
// a candidate's Signals slice (qualification score, decision, reasoning, …).
// They are audit metadata, not discovery signals, so they are excluded from
// the signal nodes and the signal report.
var metaSignalPrefixes = []string{
	"[qualification score]",
	"[confidence]",
	"[decision]",
	"[reasoning]",
	"[needs human review]",
}

// CleanSignals returns the discovery-worthy signals from a raw signal slice:
// trimmed, de-duplicated case-insensitively, with empty, generic, and internal
// meta signals removed. Order is preserved (first occurrence wins) so output is
// deterministic. The internal meta strings are intentionally kept OUT so signal
// nodes represent real evidence, not bookkeeping.
func CleanSignals(raw []string) []string {
	seen := make(map[string]bool, len(raw))
	var out []string
	for _, s := range raw {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		lower := strings.ToLower(t)
		if genericSignals[lower] {
			continue
		}
		if isMetaSignal(lower) {
			continue
		}
		if seen[lower] {
			continue
		}
		seen[lower] = true
		out = append(out, t)
	}
	return out
}

// isMetaSignal reports whether a lowercased signal is internal bookkeeping.
func isMetaSignal(lower string) bool {
	for _, p := range metaSignalPrefixes {
		if strings.HasPrefix(lower, p) {
			return true
		}
	}
	return false
}

// SignalStats counts, over a set of candidates' cleaned signals, how many were
// dropped as generic/meta/duplicate — used by the signal report.
type SignalCleanStats struct {
	RawTotal       int `json:"raw_total"`
	Kept           int `json:"kept"`
	DroppedMeta    int `json:"dropped_meta"`
	DroppedGeneric int `json:"dropped_generic"`
	DroppedDup     int `json:"dropped_duplicate"`
}

// CleanSignalsWithStats is CleanSignals plus a breakdown of what was dropped.
func CleanSignalsWithStats(raw []string) ([]string, SignalCleanStats) {
	stats := SignalCleanStats{RawTotal: len(raw)}
	seen := make(map[string]bool, len(raw))
	var out []string
	for _, s := range raw {
		t := strings.TrimSpace(s)
		if t == "" {
			continue
		}
		lower := strings.ToLower(t)
		switch {
		case isMetaSignal(lower):
			stats.DroppedMeta++
		case genericSignals[lower]:
			stats.DroppedGeneric++
		case seen[lower]:
			stats.DroppedDup++
		default:
			seen[lower] = true
			out = append(out, t)
		}
	}
	stats.Kept = len(out)
	return out, stats
}
