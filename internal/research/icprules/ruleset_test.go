package icprules

import "testing"

func TestParseEmployeeRange(t *testing.T) {
	cases := []struct {
		in      string
		min     int
		max     int
		ok      bool
	}{
		{"11-50 employees", 11, 50, true},
		{"1,001-5,000", 1001, 5000, true},
		{"10,001+", 10001, 0, true},
		{"51 - 200", 51, 200, true},
		{"unknown", 0, 0, false},
		{"", 0, 0, false},
	}
	for _, tc := range cases {
		r, ok := ParseEmployeeRange(tc.in)
		if ok != tc.ok || r.Min != tc.min || r.Max != tc.max {
			t.Errorf("ParseEmployeeRange(%q) = %+v, %v; want {%d %d}, %v", tc.in, r, ok, tc.min, tc.max, tc.ok)
		}
	}
}

func TestMatchesEmployeeRanges(t *testing.T) {
	rs := &RuleSet{EmployeeRanges: []IntRange{{Min: 11, Max: 200}}}

	if m, known := rs.MatchesEmployeeRanges("51-100 employees"); !m || !known {
		t.Errorf("in-range should match: got %v, %v", m, known)
	}
	if m, known := rs.MatchesEmployeeRanges("1,001-5,000"); m || !known {
		t.Errorf("out-of-range should not match: got %v, %v", m, known)
	}
	if _, known := rs.MatchesEmployeeRanges("unknown"); known {
		t.Error("unparseable should be unknown, never a pass or fail")
	}
	empty := &RuleSet{}
	if m, known := empty.MatchesEmployeeRanges("anything"); !m || !known {
		t.Error("no constraint should always match")
	}
}

func TestAllowBlockEvaluate(t *testing.T) {
	ab := AllowBlock{Allow: []string{"united states", "canada"}, Block: []string{"india"}}

	if blocked, by, _, _ := ab.Evaluate("Bangalore, India"); !blocked || by != "india" {
		t.Errorf("block keyword should reject: %v %q", blocked, by)
	}
	if _, _, allowed, known := ab.Evaluate("San Francisco, United States"); !allowed || !known {
		t.Error("allow keyword should match")
	}
	if _, _, allowed, known := ab.Evaluate("Berlin, Germany"); allowed || !known {
		t.Error("non-matching location should not be allowed")
	}
	if _, _, allowed, known := ab.Evaluate(""); known || allowed {
		t.Error("empty text is unknown and not allowed when an allow constraint exists")
	}
	noConstraint := AllowBlock{}
	if _, _, allowed, _ := noConstraint.Evaluate("anywhere"); !allowed {
		t.Error("no allow constraint means allowed")
	}
}
