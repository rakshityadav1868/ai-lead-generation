package unipileengine

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/provider/unipile"
)

func TestComputePriority(t *testing.T) {
	lim := DefaultLimits()

	// Title-matched, one comment + one reaction (two distinct signals).
	c := &Candidate{
		Profile:      unipile.Profile{Headline: "VP Sales"},
		TitleMatched: true,
	}
	c.addSignal(Signal{Type: SignalPostComment, Source: "a"})
	c.addSignal(Signal{Type: SignalPostReaction, Source: "b"})
	c.computePriority(lim)
	// 3 (comment) + 1 (reaction) + 5 (title) + 2 (one extra signal) = 11
	if c.Priority != 11 {
		t.Errorf("priority = %d, want 11", c.Priority)
	}

	// Single search signal, no title match.
	c2 := &Candidate{}
	c2.addSignal(Signal{Type: SignalProfileSearch, Source: "x"})
	c2.computePriority(lim)
	if c2.Priority != 2 {
		t.Errorf("priority = %d, want 2", c2.Priority)
	}
}

func TestAddSignal_Dedupes(t *testing.T) {
	c := &Candidate{}
	c.addSignal(Signal{Type: SignalProfileSearch, Source: "same"})
	c.addSignal(Signal{Type: SignalProfileSearch, Source: "same"})
	if len(c.Signals) != 1 {
		t.Errorf("signals = %d, want 1 (deduped)", len(c.Signals))
	}
}

func TestPrimarySignal(t *testing.T) {
	c := &Candidate{}
	c.addSignal(Signal{Type: SignalPostReaction, Source: "r"})
	c.addSignal(Signal{Type: SignalPostComment, Source: "c"})
	if c.primarySignal() != SignalPostComment {
		t.Errorf("primary = %v, want post_comment", c.primarySignal())
	}
}

func TestRankCandidates_SortsDescending(t *testing.T) {
	lim := DefaultLimits()
	low := &Candidate{Profile: unipile.Profile{Headline: "Intern"}}
	low.addSignal(Signal{Type: SignalPostReaction, Source: "a"})
	high := &Candidate{Profile: unipile.Profile{Headline: "VP Sales"}}
	high.addSignal(Signal{Type: SignalPostComment, Source: "b"})

	cands := []*Candidate{low, high}
	rankCandidates(cands, []string{"VP Sales"}, nil, lim)
	if cands[0] != high {
		t.Errorf("expected high-priority candidate first")
	}
}

func TestInRegion(t *testing.T) {
	regions := []string{"United States"}
	cases := []struct {
		loc  string
		want bool
	}{
		{"", true},              // unknown passes
		{"New York, USA", true}, // alias
		{"San Francisco, United States", true},
		{"London, United Kingdom", false}, // out of region
		{"Berlin, Germany", false},
	}
	for _, c := range cases {
		if got := inRegion(c.loc, regions); got != c.want {
			t.Errorf("inRegion(%q) = %v, want %v", c.loc, got, c.want)
		}
	}
	// No region constraint → everything passes.
	if !inRegion("Mars", nil) {
		t.Error("no regions should pass everything")
	}
}

func TestRotateWindow(t *testing.T) {
	items := []string{"a", "b", "c", "d", "e"}
	if got := rotateWindow(items, 0, 3); !eq(got, []string{"a", "b", "c"}) {
		t.Errorf("offset0 = %v", got)
	}
	if got := rotateWindow(items, 2, 3); !eq(got, []string{"c", "d", "e"}) {
		t.Errorf("offset2 = %v", got)
	}
	if got := rotateWindow(items, 4, 3); !eq(got, []string{"e", "a", "b"}) {
		t.Errorf("offset4 wrap = %v", got)
	}
	if got := rotateWindow(items, 0, 10); len(got) != 5 {
		t.Errorf("n>len should clamp: %v", got)
	}
}

func eq(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
