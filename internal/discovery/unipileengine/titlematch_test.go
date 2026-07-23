package unipileengine

import "testing"

func TestMatchesTargetTitle(t *testing.T) {
	targets := []string{"Head of Sales", "VP Revenue", "Sales Director"}
	cases := []struct {
		title string
		want  bool
		note  string
	}{
		{"VP of Sales", true, "same function"},
		{"Revenue Operations Manager", true, "revenue synonym"},
		{"Account Executive", true, "account→sales synonym"},
		{"Head of Marketing", false, "seniority-only overlap across functions must NOT match"},
		{"Marketing Manager", false, "different function"},
		{"CEO", true, "pure leadership allowed"},
		{"Co-Founder & CEO", true, "leadership allowed"},
		{"Founder", true, "leadership allowed"},
		{"Chief Revenue Officer", true, "CRO leadership"},
		{"Software Engineer", false, "unrelated function"},
	}
	for _, c := range cases {
		if got := matchesTargetTitle(c.title, targets); got != c.want {
			t.Errorf("matchesTargetTitle(%q) = %v, want %v (%s)", c.title, got, c.want, c.note)
		}
	}
}

func TestMatchesTargetTitle_LeadershipTargets(t *testing.T) {
	// SMB ICP targeting owners: a founder candidate should match.
	targets := []string{"Founder", "CEO", "Owner"}
	if !matchesTargetTitle("Founder & CEO", targets) {
		t.Error("founder should match leadership targets")
	}
	if !matchesTargetTitle("Managing Director", targets) {
		t.Error("managing director is leadership")
	}
}

func TestFunctionTokens_StripsSeniority(t *testing.T) {
	got := functionTokens("Senior VP of Global Sales Operations")
	// senior, vp, of, global stripped → sales, operations
	want := map[string]bool{"sales": true, "operations": true}
	if len(got) != 2 {
		t.Fatalf("tokens = %v", got)
	}
	for _, tok := range got {
		if !want[tok] {
			t.Errorf("unexpected token %q in %v", tok, got)
		}
	}
}
