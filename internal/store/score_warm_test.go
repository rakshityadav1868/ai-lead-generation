package store

import "testing"

func TestScoreWarmLead_SpreadsFires(t *testing.T) {
	type row struct {
		kind, title, company, snip, url string
		min, max                        int
	}
	cases := []row{
		{"job_change", "VP Sales", "Acme", "role since 2026", "https://li.com/in/a", 80, 98},
		{"job_change", "Sales Development Representative", "Acme", "job change", "https://li.com/in/b", 55, 85},
		{"hiring", "Chief Revenue Officer", "Beta", "Hiring: open VP Sales", "https://linkedin.com/jobs/view/1", 80, 98},
		{"hiring", "SDR", "Beta", "hiring", "https://linkedin.com/in/z", 50, 79},
		{"icp_match", "Head of Sales", "Gamma", "Matches your ICP", "https://li.com/in/c", 55, 79},
		{"icp_match", "Coordinator", "Gamma", "Matches your ICP", "", 28, 60},
	}
	fires := map[int]int{}
	for _, c := range cases {
		sc := ScoreWarmLead(c.kind, c.title, c.company, c.snip, c.url)
		if sc < c.min || sc > c.max {
			t.Errorf("%s / %s score=%d want [%d,%d]", c.kind, c.title, sc, c.min, c.max)
		}
		f := 1
		if sc >= 80 {
			f = 3
		} else if sc >= 55 {
			f = 2
		}
		fires[f]++
		t.Logf("%d🔥 score=%d  %s | %s", f, sc, c.kind, c.title)
	}
	if fires[1] == 0 || fires[2] == 0 || fires[3] == 0 {
		t.Fatalf("expected mix of 1/2/3 fires, got %v", fires)
	}
}
