package companyclass

import (
	"testing"
	"time"
)

func TestMatch_UnclassifiedNeverHides(t *testing.T) {
	cl := NotClassifiedPlaceholder(Input{CompanyID: "dom:x.com"})
	r := Match(cl, DefaultScoutFilter())
	if !r.Surface || !r.Flag {
		t.Fatalf("unclassified must surface+flag, got %+v", r)
	}
	cl2 := Classification{CompanyID: "x", Confidence: 0, Reason: "classification failed: review manually", SellsToIndustry: []string{"other"}}
	r2 := Match(cl2, DefaultScoutFilter())
	if !r2.Surface {
		t.Fatalf("failed parse must not hide: %+v", r2)
	}
}

func TestMatch_EmptyICP_AlwaysSurfaces(t *testing.T) {
	c := Classification{
		CompanyID:       "plat:1",
		SellsToType:     SellsToB2G,
		SellsToIndustry: []string{"government"},
		BuyerMarketSize: MarketUnder1k,
		SalesMotion:     MotionProcurement,
		Confidence:      0.9,
		Reason:          "sells to local government",
	}
	r := Match(c, ICPFilter{})
	if !r.Surface {
		t.Fatalf("empty ICP must be permissive, got hide: %s", r.Reason)
	}
}

func TestMatch_SoftwareICP_HidesGovernmentSeller(t *testing.T) {
	// Spec Company A: AI platform selling to local government.
	gov := Classification{
		CompanyID:       "plat:a",
		SellsToType:     SellsToB2G,
		SellsToIndustry: []string{"government"},
		BuyerMarketSize: MarketUnder1k,
		SalesMotion:     MotionProcurement,
		IsSoftware:      true,
		Confidence:      0.85,
		Reason:          "AI platform for local government buyers",
	}
	// Spec Company B: enterprise named-account.
	ent := Classification{
		CompanyID:       "plat:b",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"enterprise", "software_tech"},
		BuyerMarketSize: MarketUnder1k,
		BuyerOrgSize:    OrgEnterprise,
		SalesMotion:     MotionSalesLed,
		IsSoftware:      true,
		Confidence:      0.8,
		Reason:          "sells only to billion-dollar enterprises",
	}
	// Good fit: B2B SaaS with large market.
	good := Classification{
		CompanyID:       "plat:good",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"software_tech", "hr_recruiting"},
		BuyerMarketSize: MarketOver100k,
		BuyerOrgSize:    OrgSMB,
		SalesMotion:     MotionSalesLed,
		IsSoftware:      true,
		Confidence:      0.9,
		Reason:          "HR SaaS for mid-market software teams",
	}

	icp := DefaultScoutFilter()

	if r := Match(gov, icp); r.Surface {
		t.Fatalf("gov seller should hide, got surface reason=%s", r.Reason)
	} else if r.Rule != "sells_to_type" && r.Rule != "sells_to_industry" && r.Rule != "buyer_market_size" && r.Rule != "sales_motion" {
		t.Fatalf("unexpected rule %q reason %q", r.Rule, r.Reason)
	}

	if r := Match(ent, icp); r.Surface {
		t.Fatalf("tiny market enterprise should hide, got surface: %s", r.Reason)
	} else if r.Rule != "buyer_market_size" {
		t.Fatalf("want buyer_market_size, got %q (%s)", r.Rule, r.Reason)
	}

	if r := Match(good, icp); !r.Surface {
		t.Fatalf("good fit should surface: %s", r.Reason)
	}
}

func TestMatch_FinanceICP_OppositeOfSoftwareGate(t *testing.T) {
	// Same company classified as selling into finance banks.
	lenderTool := Classification{
		CompanyID:       "plat:lender",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"finance_banking"},
		BuyerMarketSize: Market10kTo100k,
		BuyerOrgSize:    OrgMidMarket,
		SalesMotion:     MotionSalesLed,
		IsSoftware:      true,
		Confidence:      0.85,
		Reason:          "credit software for mid-market lenders",
	}

	softwareOnly := ICPFilter{
		TargetSellsToType:  []string{SellsToB2B},
		TargetIndustries:   []string{"software_tech", "developers"},
		MinBuyerMarketSize: Market10kTo100k,
	}
	financeICP := ICPFilter{
		TargetSellsToType:  []string{SellsToB2B},
		TargetIndustries:   []string{"finance_banking", "insurance"},
		MinBuyerMarketSize: Market1kTo10k,
	}

	if r := Match(lenderTool, softwareOnly); r.Surface {
		t.Fatalf("software-only ICP should hide finance seller: %+v", r)
	}
	if r := Match(lenderTool, financeICP); !r.Surface {
		t.Fatalf("finance ICP should surface lender tool: %s", r.Reason)
	}
}

func TestMatch_ExcludeBuildsOwnTooling_FlagsNotHides(t *testing.T) {
	c := Classification{
		CompanyID:            "plat:clay",
		SellsToType:          SellsToB2B,
		SellsToIndustry:      []string{"software_tech"},
		BuyerMarketSize:      MarketOver100k,
		SalesMotion:          MotionSelfServe,
		BuildsOwnDataTooling: true,
		Confidence:           0.9,
		Reason:               "data enrichment platform",
	}
	icp := ICPFilter{
		TargetSellsToType:       []string{SellsToB2B},
		ExcludeBuildsOwnTooling: true,
	}
	r := Match(c, icp)
	if !r.Surface {
		t.Fatalf("tooling overlap should flag not hide")
	}
	if !r.Flag || r.Rule != "builds_own_data_tooling" {
		t.Fatalf("want flag builds_own_data_tooling, got %+v", r)
	}
}

func TestMatch_LowConfidence_FlagsByDefault(t *testing.T) {
	c := Classification{
		CompanyID:       "plat:thin",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"software_tech"},
		BuyerMarketSize: MarketOver100k,
		Confidence:      0.3,
		Reason:          "thin description",
	}
	r := Match(c, ICPFilter{})
	if !r.Surface || !r.Flag {
		t.Fatalf("low confidence should surface+flag, got %+v", r)
	}
}

// Wrong about → wrong market size must NOT hide accepted leads (Connor @ Kula).
func TestMatch_SmallMarket_LowConf_SurfacesWithVerifyFlag(t *testing.T) {
	// conf 0.5, under_1k market — old path auto-hid; must surface + flag.
	c := Classification{
		CompanyID:       "dom:hubs.ly",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"software_tech"},
		BuyerMarketSize: MarketUnder1k,
		SalesMotion:     MotionSelfServe,
		Confidence:      0.5,
		Reason:          "Abuse prevention for HubSpot users.",
		ProductCategory: CatSecurityCompliance,
	}
	r := Match(c, DefaultScoutFilter())
	if !r.Surface {
		t.Fatalf("low-conf small market must not hide: %+v", r)
	}
	if !r.Flag || r.Rule != "buyer_market_size_verify" {
		t.Fatalf("want verify flag, got %+v", r)
	}
}

func TestMatch_SmallMarket_HighConf_Hides(t *testing.T) {
	c := Classification{
		CompanyID:       "plat:named",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"software_tech", "enterprise"},
		BuyerMarketSize: MarketUnder1k,
		Confidence:      0.85,
		Reason:          "sells only to top-20 banks",
	}
	r := Match(c, DefaultScoutFilter())
	if r.Surface || r.Rule != "buyer_market_size" {
		t.Fatalf("high-conf tiny market should hide: %+v", r)
	}
}

func TestSummarizeMatches(t *testing.T) {
	classes := []Classification{
		{CompanyID: "1", SellsToType: SellsToB2G, SellsToIndustry: []string{"government"}, BuyerMarketSize: MarketUnder1k, Confidence: 0.9},
		{CompanyID: "2", SellsToType: SellsToB2B, SellsToIndustry: []string{"software_tech"}, BuyerMarketSize: MarketOver100k, Confidence: 0.9},
		{CompanyID: "3", SellsToType: SellsToB2B, SellsToIndustry: []string{"software_tech"}, BuyerMarketSize: MarketOver100k, BuildsOwnDataTooling: true, Confidence: 0.9},
	}
	sum := SummarizeMatches(classes, DefaultScoutFilter())
	if sum.Surfaced < 1 || sum.Hidden < 1 {
		t.Fatalf("expected both surface and hide: %+v", sum)
	}
}

func TestMatch_ExcludeProcurement_HidesTender(t *testing.T) {
	c := Classification{
		CompanyID:       "plat:tender",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"software_tech"},
		BuyerMarketSize: MarketOver100k,
		SalesMotion:     MotionProcurement,
		Confidence:      0.9,
	}
	icp := ICPFilter{ExcludeSalesMotion: []string{MotionProcurement}}
	r := Match(c, icp)
	if r.Surface || r.Rule != "sales_motion" {
		t.Fatalf("want hide sales_motion, got %+v", r)
	}
}

func TestIsFresh(t *testing.T) {
	now := time.Now().UTC()
	fresh := Classification{CompanyID: "x", Confidence: 0.8, ClassifiedAt: now.Add(-time.Hour)}
	stale := Classification{CompanyID: "x", Confidence: 0.8, ClassifiedAt: now.Add(-DefaultStaleAfter - time.Hour)}
	zero := Classification{CompanyID: "x", Confidence: 0, ClassifiedAt: now}
	if !IsFresh(fresh, now, DefaultStaleAfter) {
		t.Fatal("fresh")
	}
	if IsFresh(stale, now, DefaultStaleAfter) {
		t.Fatal("stale")
	}
	if IsFresh(zero, now, DefaultStaleAfter) {
		t.Fatal("zero confidence not fresh")
	}
}
