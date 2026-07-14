package signalstore_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestRealTitlesAgainstSalesICP(t *testing.T) {
	icp := signalstore.ICPCriteria{
		Titles: []string{"VP Sales", "Head of Sales", "CRO", "Sales Director", "Revenue Operations Manager", "Sales Operations Manager", "Director of Business Development", "Head of Revenue Operations"},
	}
	cases := []struct {
		title string
		want  bool
	}{
		{"Leading Haulvana to empower haulers with smart operations.", false},
		{"Deputy Head of Section (FCS) & Partner Post Manager", false},
		{"Anti-Corporate Payroll Company", false},
		{"Customer Success Manager | Driving AI Adoption", false},
		{"Sr. BDR - Building the AI-Influenced Pipeline", false},
		{"VP of Sales at Acme", true},
		{"Vice President of Sales", true},
		{"Associate Vice President | sales", true},
		{"Head of Sales", true},
		{"CRO @ Foo", true},
		{"Sales Director", true},
		{"GTM @ Rippling", false},
		{"Founder & CEO at PR to SKY", false},
		{"Strategic Partnerships | Business Development", false},
		{"Revenue Operations Manager at Acme", true},
		{"Director of Business Development", true},
		{"B2B Saas Content Marketer", false},
	}
	for _, c := range cases {
		got := signalstore.MatchICP(c.title, "", "", icp)
		if got != c.want {
			t.Errorf("MatchICP(%q)=%v want %v", c.title, got, c.want)
		}
	}
}
