package planner

import (
	"sort"
	"strings"
)

// set collects unique, non-empty strings, deduplicated case-insensitively while
// preserving first-seen casing.
type set struct {
	seen  map[string]bool
	items []string
}

func newSet() *set { return &set{seen: make(map[string]bool)} }

func (s *set) add(v string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return
	}
	key := strings.ToLower(v)
	if s.seen[key] {
		return
	}
	s.seen[key] = true
	s.items = append(s.items, v)
}

func (s *set) addAll(vs []string) {
	for _, v := range vs {
		s.add(v)
	}
}

func (s *set) len() int { return len(s.items) }

// sorted returns the collected items sorted alphabetically (deterministic).
func (s *set) sorted() []string {
	if len(s.items) == 0 {
		return nil
	}
	out := make([]string, len(s.items))
	copy(out, s.items)
	sort.Strings(out)
	return out
}

// dedupeStrings trims, drops empties, and removes case-insensitive duplicates
// while preserving input order.
func dedupeStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	s := newSet()
	s.addAll(in)
	return s.items // preserve order, deduped
}
