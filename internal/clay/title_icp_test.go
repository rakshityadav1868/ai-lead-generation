package clay_test

import (
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
)

func TestTitleMatchesICP_FinanceRejectsCelebrityCEO(t *testing.T) {
	icp := []string{"CEO", "CFO", "VP of Finance", "Head of Revenue", "Head of Billing"}
	if clay.TitleMatchesICPForTest("Founder & CEO", icp) {
		t.Fatal("celebrity Founder & CEO must not match finance ICP")
	}
	if clay.TitleMatchesICPForTest("Cofounder, President, CEO", icp) {
		t.Fatal("Perplexity-style CEO must not match")
	}
	if !clay.TitleMatchesICPForTest("CFO", icp) {
		t.Fatal("CFO must match")
	}
	if !clay.TitleMatchesICPForTest("VP of Finance", icp) {
		t.Fatal("VP Finance must match")
	}
	if !clay.TitleMatchesICPForTest("Head of Billing Systems", icp) {
		t.Fatal("Head of Billing must match")
	}
	if !clay.TitleMatchesICPForTest("Head of Monetization Strategy", icp) {
		t.Fatal("monetization should match revenue/billing family")
	}
}

func TestTitleMatchesICP_SalesStillWorks(t *testing.T) {
	icp := []string{"VP Sales", "CRO", "Director of Sales"}
	if !clay.TitleMatchesICPForTest("VP of Sales", icp) {
		t.Fatal("VP Sales")
	}
	if clay.TitleMatchesICPForTest("Founder & CEO", icp) {
		t.Fatal("Founder should not pass pure sales ICP without sales in title")
	}
}

func TestPeopleFilters_FinanceTitlesNotSalesPool(t *testing.T) {
	exp := &clay.ExportRequest{
		Titles:     []string{"CFO", "VP of Finance", "Head of Billing", "CEO"},
		Industries: []string{"SaaS", "Software"},
		Regions:    []string{"United States"},
	}
	f := clay.PeopleFiltersForTest(exp)
	kw, _ := f["job_title_keywords"].([]string)
	joined := strings.ToLower(strings.Join(kw, " "))
	if strings.Contains(joined, "account executive") || strings.Contains(joined, "vp sales") {
		t.Fatalf("finance ICP must not expand into AE/VP Sales pool: %v", kw)
	}
	hasBilling := false
	for _, k := range kw {
		lk := strings.ToLower(k)
		if strings.Contains(lk, "billing") || strings.Contains(lk, "cfo") || strings.Contains(lk, "finance") {
			hasBilling = true
		}
	}
	if !hasBilling {
		t.Fatalf("expected finance/billing keywords, got %v", kw)
	}
}
