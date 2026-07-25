package companyclass

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/leads"
)

func TestSanitize_ClosesFreeFormIndustry(t *testing.T) {
	c := Sanitize(Classification{
		CompanyID:       "x",
		SellsToType:     "B2B",
		SellsToIndustry: []string{"Health Care", "fintech", "made_up_vertical"},
		BuyerMarketSize: "huge",
		BuyerOrgSize:    "startup",
		SalesMotion:     "outbound",
		Confidence:      1.5,
		Reason:          "one two three four five six seven eight nine ten eleven twelve thirteen fourteen fifteen sixteen",
	})
	if c.SellsToType != SellsToB2B {
		t.Fatalf("type: %q", c.SellsToType)
	}
	if c.BuyerMarketSize != MarketOver100k {
		t.Fatalf("market fallback: %q", c.BuyerMarketSize)
	}
	if c.BuyerOrgSize != OrgMixed {
		t.Fatalf("org: %q", c.BuyerOrgSize)
	}
	if c.SalesMotion != MotionUnknown {
		t.Fatalf("motion: %q", c.SalesMotion)
	}
	if c.Confidence != 1 {
		t.Fatalf("confidence clamp: %v", c.Confidence)
	}
	if len(strings.Fields(c.Reason)) > 15 {
		t.Fatalf("reason too long: %q", c.Reason)
	}
	hasHealth, hasFin, hasOther := false, false, false
	for _, v := range c.SellsToIndustry {
		switch v {
		case "healthcare":
			hasHealth = true
		case "finance_banking":
			hasFin = true
		case "other":
			hasOther = true
		}
	}
	if !hasHealth || !hasFin || !hasOther {
		t.Fatalf("industries: %v", c.SellsToIndustry)
	}
	if c.SellsToIndustryOther == "" {
		t.Fatal("other free-text required when other present")
	}
}

func TestParseClassificationArray_FencedAndWrapped(t *testing.T) {
	raw := "```json\n[{\"company_id\":\"a\",\"sells_to_type\":\"b2b\",\"sells_to_industry\":[\"software_tech\"],\"buyer_market_size\":\"over_100k\",\"buyer_org_size\":\"smb\",\"sales_motion\":\"sales_led\",\"is_software\":true,\"builds_own_data_tooling\":false,\"confidence\":0.9,\"reason\":\"B2B SaaS\"}]\n```"
	arr, err := parseClassificationArray(stripCodeFence(raw))
	if err != nil || len(arr) != 1 || arr[0].CompanyID != "a" {
		t.Fatalf("fenced: err=%v arr=%+v", err, arr)
	}

	wrap := `{"companies":[{"company_id":"b","sells_to_type":"b2c","sells_to_industry":["retail_ecommerce"],"buyer_market_size":"over_100k","buyer_org_size":"mixed","sales_motion":"self_serve","is_software":false,"builds_own_data_tooling":false,"confidence":0.7,"reason":"DTC brand"}]}`
	arr, err = parseClassificationArray(wrap)
	if err != nil || len(arr) != 1 || arr[0].CompanyID != "b" {
		t.Fatalf("wrap: err=%v arr=%+v", err, arr)
	}
}

func TestClassifyBatch_MockProvider(t *testing.T) {
	payload := map[string]any{
		"companies": []Classification{
			{
				CompanyID:       "plat:1",
				SellsToType:     SellsToB2B,
				SellsToIndustry: []string{"software_tech"},
				BuyerMarketSize: MarketOver100k,
				BuyerOrgSize:    OrgSMB,
				SalesMotion:     MotionSalesLed,
				IsSoftware:      true,
				Confidence:      0.88,
				Reason:          "B2B analytics SaaS",
			},
			{
				CompanyID:       "plat:2",
				SellsToType:     SellsToB2G,
				SellsToIndustry: []string{"government"},
				BuyerMarketSize: MarketUnder1k,
				BuyerOrgSize:    OrgEnterprise,
				SalesMotion:     MotionProcurement,
				IsSoftware:      true,
				Confidence:      0.8,
				Reason:          "sells to local councils",
			},
		},
	}
	b, _ := json.Marshal(payload)
	mock := llm.NewMockProvider()
	// Mock matches on system prompt substring.
	mock.Responses["classifying companies"] = string(b)
	mock.DefaultResponse = string(b)

	clf := &Classifier{Provider: mock}
	out, err := clf.ClassifyBatch(context.Background(), []Input{
		{CompanyID: "plat:1", Name: "A", Description: "B2B analytics SaaS platform for mid-market revenue teams across North America and Europe.", Industry: "Software"},
		{CompanyID: "plat:2", Name: "B", Description: "AI case management software sold exclusively to local government councils and municipal agencies.", Industry: "Government"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 2 {
		t.Fatalf("len=%d", len(out))
	}
	if out[0].SellsToType != SellsToB2B || out[1].SellsToType != SellsToB2G {
		t.Fatalf("got %+v", out)
	}
	if out[0].ModelVersion != ModelVersion {
		t.Fatalf("model version %q", out[0].ModelVersion)
	}
	if out[0].ClassifiedAt.IsZero() {
		t.Fatal("classified_at required")
	}
}

func TestClassifyBatch_MalformedThenPlaceholder(t *testing.T) {
	mock := llm.NewMockProvider()
	mock.DefaultResponse = "not json at all {{{"
	clf := &Classifier{Provider: mock}
	out, err := clf.ClassifyBatch(context.Background(), []Input{
		{CompanyID: "plat:x", Name: "X"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 || out[0].Confidence != 0 {
		t.Fatalf("want zero-confidence placeholder: %+v", out)
	}
}

func TestInputsFromPersonLeads_Dedupes(t *testing.T) {
	leads := []struct {
		name, domain, li string
	}{
		{"Acme", "acme.com", "https://linkedin.com/company/111"},
		{"Acme Inc", "acme.com", "https://linkedin.com/company/111"},
		{"Other", "other.io", ""},
	}
	// Build via clay-like fields using InputFromPersonLead through helper in shadow.
	// Use ResolveID path directly here for unit isolation.
	var inputs []Input
	seen := map[string]bool{}
	for _, l := range leads {
		id := ResolveID(l.li, l.domain, l.name)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		inputs = append(inputs, Input{CompanyID: id, Name: l.name})
	}
	if len(inputs) != 2 {
		t.Fatalf("want 2 unique, got %d %+v", len(inputs), inputs)
	}
}

func TestTrimDescription(t *testing.T) {
	long := strings.Repeat("word ", 500)
	got := trimDescription(long + "\n\nsecond paragraph")
	if strings.Contains(got, "second") {
		t.Fatal("should drop second paragraph")
	}
	if len([]rune(got)) > MaxDescriptionRunes+1 {
		t.Fatalf("too long: %d", len([]rune(got)))
	}
}

func TestClassifyBatch_ThinDescriptionCapsConfidence(t *testing.T) {
	// Model over-confident on empty about-text must be clamped < 0.4 (Spec §11).
	payload := map[string]any{"companies": []Classification{{
		CompanyID:       "plat:thin",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"software_tech"},
		BuyerMarketSize: MarketOver100k,
		BuyerOrgSize:    OrgMixed,
		SalesMotion:     MotionUnknown,
		IsSoftware:      true,
		Confidence:      0.95,
		Reason:          "guessed from industry only",
	}}}
	b, _ := json.Marshal(payload)
	mock := llm.NewMockProvider()
	mock.DefaultResponse = string(b)
	clf := &Classifier{Provider: mock}
	out, err := clf.ClassifyBatch(context.Background(), []Input{
		{CompanyID: "plat:thin", Name: "ThinCo", Description: "", Industry: "Software"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 1 {
		t.Fatalf("len %d", len(out))
	}
	if out[0].Confidence >= 0.4 {
		t.Fatalf("thin description must cap confidence < 0.4, got %v", out[0].Confidence)
	}
	// Match still surfaces (flag only) — Phase 1 never hides on low conf by default.
	r := Match(out[0], ICPFilter{})
	if !r.Surface || !r.Flag {
		t.Fatalf("want surface+flag, got %+v", r)
	}
}

func TestInputsFromPersonLeads_RealClayPath(t *testing.T) {
	// Drive the real shipped helper used by shadow wire-up.
	leads := []leads.PersonLead{
		{
			CompanyName:          "Acme IQ Inc.",
			CompanyDomain:        "acme.com",
			CompanyLinkedInURL:   "https://www.linkedin.com/company/555",
			CompanyDescription:   "B2B SaaS for sales teams",
			CompanyIndustry:      "Software Development",
			CompanyEmployeeCount: 40,
		},
		{
			// Same platform company id — must dedupe.
			CompanyName:        "Acme IQ",
			CompanyLinkedInURL: "https://linkedin.com/company/555/",
			CompanyDescription: "duplicate row",
		},
		{
			CompanyName:   "Solo Name Co",
			CompanyDomain: "",
		},
	}
	inputs := InputsFromPersonLeads(leads)
	if len(inputs) != 2 {
		t.Fatalf("want 2 unique companies, got %d %+v", len(inputs), inputs)
	}
	if inputs[0].CompanyID != "plat:555" {
		t.Fatalf("platform id preferred: %q", inputs[0].CompanyID)
	}
	if !strings.HasPrefix(inputs[1].CompanyID, "name:") {
		t.Fatalf("name fallback: %q", inputs[1].CompanyID)
	}
}
