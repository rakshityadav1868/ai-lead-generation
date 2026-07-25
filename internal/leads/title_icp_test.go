package leads_test

import (
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/leads"
)

func TestTitleMatchesICP_FinanceRejectsCelebrityCEO(t *testing.T) {
	icp := []string{"CEO", "CFO", "VP of Finance", "Head of Revenue", "Head of Billing"}
	if leads.TitleMatchesICPForTest("Founder & CEO", icp) {
		t.Fatal("celebrity Founder & CEO must not match finance ICP")
	}
	if leads.TitleMatchesICPForTest("Cofounder, President, CEO", icp) {
		t.Fatal("Perplexity-style CEO must not match")
	}
	if !leads.TitleMatchesICPForTest("CFO", icp) {
		t.Fatal("CFO must match")
	}
	if !leads.TitleMatchesICPForTest("VP of Finance", icp) {
		t.Fatal("VP Finance must match")
	}
	if !leads.TitleMatchesICPForTest("Head of Billing Systems", icp) {
		t.Fatal("Head of Billing must match")
	}
	if !leads.TitleMatchesICPForTest("Head of Monetization Strategy", icp) {
		t.Fatal("monetization should match revenue/billing family")
	}
}

func TestTitleMatchesICP_SalesStillWorks(t *testing.T) {
	icp := []string{"VP Sales", "CRO", "Director of Sales"}
	if !leads.TitleMatchesICPForTest("VP of Sales", icp) {
		t.Fatal("VP Sales")
	}
	if leads.TitleMatchesICPForTest("Founder & CEO", icp) {
		t.Fatal("Founder should not pass pure sales ICP without sales in title")
	}
}
