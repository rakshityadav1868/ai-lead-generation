package signalstore_test

import (
	"fmt"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestExplainLiveTitlesVsICP(t *testing.T) {
	icp := signalstore.ICPCriteria{Titles: signalstore.DefaultSalesBuyerTitles()}
	// Live titles from DB runs — after broader sales-buyer ICP.
	people := []struct {
		name, title string
		want        bool
	}{
		{"Achraf M.", "Principal Sales Consultant @ Acclivity", false}, // consultant noise
		{"Saksham Singh", "GTM @ Rippling", true},                       // GTM Lead / GTM token
		{"Abhishek Singh", "Lead Generation | Demand Generation", true},
		{"Jared Crews", "Sr. BDR - Building the AI-Influenced Pipeline", false}, // IC not manager
		{"Sheeza Sarwar", "Strategic Partnerships | Business Development", true},
		{"Luke Kostka", "B2B Saas Content Marketer", false},
		{"Dhanraj Gochar", "Associate Vice President", false}, // no sales
		{"Rishabh Tyagi", "Founder", false},
		{"Good1", "VP Sales at Acme", true},
		{"Good2", "BDR Manager", true},
		{"Good3", "Head of GTM", true},
	}
	for _, p := range people {
		ok := signalstore.MatchICP(p.title, "", "", icp)
		if ok != p.want {
			t.Errorf("%s title=%q MatchICP=%v want %v", p.name, p.title, ok, p.want)
		}
		fmt.Printf("%v\t%s\t|\t%s\n", ok, p.name, trunc(p.title, 60))
	}
}

func trunc(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
