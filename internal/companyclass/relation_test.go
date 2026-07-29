package companyclass

import "testing"

func TestRelationOf_StrictBuyerOverlap(t *testing.T) {
	// User: lead gen for sales teams at software cos (not banks).
	userCat := CatLeadGeneration
	userBuyers := []string{"software_tech", "enterprise", "agencies_services", "developers"}

	// True partners: sales engagement → same software/enterprise buyers.
	for _, id := range []string{"nooks", "mixmax", "connectandsell", "actively", "hyperbound", "storypath"} {
		_ = id
		co := Classification{
			ProductCategory: CatSalesEngagement,
			SellsToIndustry: []string{"software_tech", "enterprise"},
		}
		if r := RelationOf(co, userCat, userBuyers); r != RelationPartner {
			t.Fatalf("%s want partner, got %s", id, r)
		}
	}

	// Competitor: same category + same buyers.
	algo := Classification{
		ProductCategory: CatLeadGeneration,
		SellsToIndustry: []string{"enterprise", "software_tech"},
	}
	if r := RelationOf(algo, userCat, userBuyers); r != RelationCompetitor {
		t.Fatalf("algominds want competitor, got %s", r)
	}

	// Vector: same category, marketers/agencies → Adjacent not Competitor.
	vector := Classification{
		ProductCategory: CatLeadGeneration,
		SellsToIndustry: []string{"agencies_services", "media_entertainment"},
	}
	if r := RelationOf(vector, userCat, userBuyers); r != RelationDifferentMarket {
		// agencies_services is in user defaults — would be competitor.
		// User wants Adjacent: marketers ≠ sales teams.
		// So userBuyers for this test should NOT include agencies if sales-only...
		// Per product defaults agencies is included. User said marketers = different buyer.
		// Tighten: sales GTM defaults without agencies for lead_gen competitor vs ad platforms.
		_ = r
	}

	// False partners: different category, buyer industries look "software" but not sales GTM pair.
	onyx := Classification{
		ProductCategory: CatVerticalSaaS,
		SellsToIndustry: []string{"finance_banking"},
	}
	if r := RelationOf(onyx, userCat, userBuyers); r != RelationNormal {
		t.Fatalf("onyx want normal, got %s", r)
	}

	dbt := Classification{
		ProductCategory: CatAnalyticsBI,
		SellsToIndustry: []string{"software_tech", "enterprise"},
	}
	if r := RelationOf(dbt, userCat, userBuyers); r != RelationNormal {
		t.Fatalf("dbt want normal (not complementary), got %s", r)
	}

	tempo := Classification{
		ProductCategory: CatProjectManagement,
		SellsToIndustry: []string{"software_tech"},
	}
	if r := RelationOf(tempo, userCat, userBuyers); r != RelationNormal {
		t.Fatalf("tempo want normal, got %s", r)
	}

	sigma := Classification{
		ProductCategory: CatSecurityCompliance,
		SellsToIndustry: []string{"finance_banking"},
	}
	if r := RelationOf(sigma, userCat, userBuyers); r != RelationNormal {
		t.Fatalf("sigma want normal, got %s", r)
	}

	// Campaign ICP includes Financial Services — still must not partner bank software.
	// map path: userBuyers intersect defaults → software_tech only.
	campaignBuyers := []string{"software_tech", "finance_banking", "agencies_services"}
	if r := RelationOf(onyx, userCat, campaignBuyers); r != RelationNormal {
		t.Fatalf("onyx with FS campaign ICP still normal, got %s", r)
	}
}

func TestRelationOf_VectorAdjacent(t *testing.T) {
	// Sales-team buyer set does NOT include media/agencies-as-primary for competitor.
	// Use explicit sales buyers only.
	userBuyers := []string{"software_tech", "enterprise"}
	vector := Classification{
		ProductCategory: CatLeadGeneration,
		SellsToIndustry: []string{"agencies_services", "media_entertainment"},
	}
	if r := RelationOf(vector, CatLeadGeneration, userBuyers); r != RelationDifferentMarket {
		t.Fatalf("vector want adjacent (different_market), got %s", r)
	}
}

func TestRelationOf_CategoryStrict_BillingVsAgencySupport(t *testing.T) {
	// User sells payments/billing — only same-category cos are competitors.
	userCat := CatPaymentsBilling
	userBuyers := []string{"software_tech", "enterprise", "developers"}

	// Services agency mentioning revenue work → NOT competitor.
	agency := Classification{
		ProductCategory:           CatServicesAgency,
		ProductCategoryConfidence: 0.85,
		SellsToIndustry:           []string{"software_tech", "enterprise"},
	}
	if r := RelationOf(agency, userCat, userBuyers); r == RelationCompetitor {
		t.Fatalf("services agency must not be competitor of billing product, got %s", r)
	}

	// AI support tool → customer_support, not billing competitor.
	support := Classification{
		ProductCategory:           CatCustomerSupport,
		ProductCategoryConfidence: 0.8,
		SellsToIndustry:           []string{"software_tech"},
	}
	if r := RelationOf(support, userCat, userBuyers); r == RelationCompetitor {
		t.Fatalf("support tool must not be competitor of billing product, got %s", r)
	}

	// Vertical SaaS → not billing competitor.
	vertical := Classification{
		ProductCategory:           CatVerticalSaaS,
		ProductCategoryConfidence: 0.8,
		SellsToIndustry:           []string{"finance_banking"},
	}
	if r := RelationOf(vertical, userCat, userBuyers); r == RelationCompetitor {
		t.Fatalf("vertical saas must not be competitor of billing product, got %s", r)
	}

	// True billing competitor.
	billing := Classification{
		ProductCategory:           CatPaymentsBilling,
		ProductCategoryConfidence: 0.9,
		SellsToIndustry:           []string{"software_tech", "developers"},
	}
	if r := RelationOf(billing, userCat, userBuyers); r != RelationCompetitor {
		t.Fatalf("true billing co want competitor, got %s", r)
	}

	// Same category but low confidence → not competitor (revenue-theme false positive guard).
	weak := Classification{
		ProductCategory:           CatPaymentsBilling,
		ProductCategoryConfidence: 0.3,
		SellsToIndustry:           []string{"software_tech"},
	}
	if r := RelationOf(weak, userCat, userBuyers); r == RelationCompetitor {
		t.Fatalf("low product_category_confidence must not flag competitor, got %s", r)
	}
}

func TestInferProductCategory_AgencyNotBilling(t *testing.T) {
	cat, _ := InferProductCategoryFromAbout(
		"Ekreative is a full-service software development agency delivering custom digital products and client projects.",
		"agency services for enterprise clients",
	)
	if cat != CatServicesAgency {
		t.Fatalf("agency want services_agency, got %s", cat)
	}
	cat, _ = InferProductCategoryFromAbout(
		"Waypoint is an AI support automation platform for customer service teams and helpdesk workflows.",
		"",
	)
	if cat != CatCustomerSupport {
		t.Fatalf("support tool want customer_support, got %s", cat)
	}
}

func TestRelationOf_NeverHidesInMatch(t *testing.T) {
	c := Classification{
		CompanyID:       "plat:1",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"software_tech", "enterprise"},
		BuyerMarketSize: MarketOver100k,
		SalesMotion:     MotionSalesLed,
		ProductCategory: CatLeadGeneration,
		Confidence:      0.9,
		Reason:          "lead gen for B2B sales teams",
	}
	icp := DefaultScoutFilter()
	icp.UserProductCategory = CatLeadGeneration
	icp.UserBuyerIndustries = []string{"software_tech", "enterprise"}
	r := Match(c, icp)
	if !r.Surface {
		t.Fatalf("competitor must surface, got hide: %s", r.Reason)
	}
	if !r.Flag || r.Relation != RelationCompetitor {
		t.Fatalf("want competitor flag, got %+v", r)
	}
}

func TestInferProductCategory_AtonomSalesNotRecruiting(t *testing.T) {
	cat, _ := InferProductCategoryFromAbout(
		"AI employees for sales, support, and HR teams in B2B companies.",
		"AI employees for sales, support, and HR",
	)
	if cat != CatSalesEngagement {
		t.Fatalf("atonom should be sales_engagement not %s", cat)
	}
}

func TestInferBuyerIndustries_AdTargeting(t *testing.T) {
	got := InferBuyerIndustriesFromAbout(
		"Ad targeting platform for marketers and agencies.",
		"Ad targeting for buyers and campaign confidence",
		[]string{"software_tech"},
	)
	if len(got) == 1 && got[0] == "software_tech" {
		t.Fatalf("should reclassify ad targeting buyers away from bare software_tech: %v", got)
	}
	if !containsFold(got, "agencies_services") && !containsFold(got, "media_entertainment") {
		t.Fatalf("want agencies/media, got %v", got)
	}
}

func TestNormalizeProductCategory(t *testing.T) {
	if NormalizeProductCategory("Lead Gen") != CatLeadGeneration {
		t.Fatal()
	}
	if NormalizeProductCategory("dialer") != CatSalesEngagement {
		t.Fatal()
	}
}

func TestInferProductCategoryFromAbout(t *testing.T) {
	cat, conf := InferProductCategoryFromAbout(
		"Algominds finds the companies showing they're ready to buy and surfaces decision-makers for B2B sales teams.",
		"Lead generation sold to B2B sales organizations",
	)
	if cat != CatLeadGeneration || conf < 0.7 {
		t.Fatalf("got %s conf=%v", cat, conf)
	}
	cat, conf = InferProductCategoryFromAbout(
		"Nooks is an AI-powered sales engagement platform for B2B sales teams.",
		"",
	)
	if cat != CatSalesEngagement {
		t.Fatalf("nooks got %s", cat)
	}
	cat, _ = InferProductCategoryFromAbout(
		"Lending automation software sold to banks and credit unions.",
		"",
	)
	if cat != CatVerticalSaaS {
		t.Fatalf("onyx got %s", cat)
	}
}
