package companyclass

import "testing"

func TestICPFilterIsEmpty(t *testing.T) {
	if !ICPFilterIsEmpty(ICPFilter{}) {
		t.Fatal("empty")
	}
	if ICPFilterIsEmpty(DefaultScoutFilter()) {
		t.Fatal("default scout is not empty")
	}
}

func TestRelaxICPFilter(t *testing.T) {
	icp := DefaultScoutFilter()
	if !RelaxICPFilter(&icp, "buyer_market_size") {
		t.Fatal("expected relax")
	}
	if icp.MinBuyerMarketSize != Market1kTo10k && icp.MinBuyerMarketSize != Market10kTo100k {
		// Default is 10k_to_100k → steps to 1k_to_10k
		if icp.MinBuyerMarketSize != Market1kTo10k {
			t.Fatalf("got %q", icp.MinBuyerMarketSize)
		}
	}
	icp2 := DefaultScoutFilter()
	if !RelaxICPFilter(&icp2, "sells_to_industry") {
		t.Fatal("industry")
	}
	if len(icp2.TargetIndustries) != 0 {
		t.Fatal("industries should clear")
	}
	// Finance seller now surfaces under relaxed filter.
	lender := Classification{
		CompanyID: "x", SellsToType: SellsToB2B,
		SellsToIndustry: []string{"finance_banking"},
		BuyerMarketSize: Market10kTo100k, Confidence: 0.9,
	}
	// After clearing industries, only type/market apply.
	if r := Match(lender, icp2); !r.Surface {
		t.Fatalf("should surface after industry relax: %s", r.Reason)
	}
}

func TestICPFilterFromJSON(t *testing.T) {
	raw := []byte(`{"target_sells_to_type":["b2b"],"min_buyer_market_size":"over_100k"}`)
	icp, err := ICPFilterFromJSON(raw)
	if err != nil {
		t.Fatal(err)
	}
	if icp.MinBuyerMarketSize != MarketOver100k || len(icp.TargetSellsToType) != 1 {
		t.Fatalf("%+v", icp)
	}
}
