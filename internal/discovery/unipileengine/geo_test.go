package unipileengine

import "testing"

// These are the cases the old substring matcher got wrong: US metros with no
// country name were dropped, and "US" matched inside foreign place names. The
// alias-aware, whole-phrase matcher fixes both.
func TestMatchesTargetLocation_MetrosAndFalsePositives(t *testing.T) {
	us := []string{"United States"}
	cases := []struct {
		loc  string
		want bool
	}{
		// Metros that name no country — must be KEPT for the US.
		{"Greater Boston", true},
		{"New York City Metropolitan Area", true},
		{"San Francisco Bay Area", true},
		{"Austin, Texas, United States", true},
		// Foreign locations that contain "us"/"US" as a substring — must be
		// DROPPED (the old substring matcher wrongly kept these).
		{"Toulouse, France", false},
		{"Sydney, Australia", false},
		{"Kraków, Poland", false},
		// Unknown/blank passes; explicit foreign drops.
		{"", true},
		{"London, United Kingdom", false},
		{"Berlin, Germany", false},
	}
	for _, c := range cases {
		if got := matchesTargetLocation(c.loc, us); got != c.want {
			t.Errorf("matchesTargetLocation(%q, US) = %v, want %v", c.loc, got, c.want)
		}
	}
}

func TestMatchesTargetLocation_RegionsAndAliases(t *testing.T) {
	cases := []struct {
		loc     string
		targets []string
		want    bool
	}{
		{"Bengaluru", []string{"APAC"}, true},        // region expansion → India
		{"Toronto, Canada", []string{"North America"}, true},
		{"Paris, France", []string{"Europe"}, true},
		{"Sao Paulo, Brazil", []string{"APAC"}, false}, // LATAM, not APAC
		{"Dublin", []string{"Ireland"}, true},
		{"Montréal, Québec", []string{"Canada"}, true}, // accent-folded
		{"anywhere", nil, true},                         // no constraint keeps all
	}
	for _, c := range cases {
		if got := matchesTargetLocation(c.loc, c.targets); got != c.want {
			t.Errorf("matchesTargetLocation(%q, %v) = %v, want %v", c.loc, c.targets, got, c.want)
		}
	}
}
