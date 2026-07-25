package companyclass

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/business/llm"
	"github.com/rakshityadav1868/ai-lead-generation/internal/leads"
)

type memRegistry struct {
	mu    sync.Mutex
	reg   map[string]Input
	class map[string]Classification
}

func newMemRegistry() *memRegistry {
	return &memRegistry{
		reg:   map[string]Input{},
		class: map[string]Classification{},
	}
}

func (m *memRegistry) GetClassifications(_ context.Context, ids []string) (map[string]Classification, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[string]Classification{}
	for _, id := range ids {
		if c, ok := m.class[id]; ok {
			out[id] = c
		}
	}
	return out, nil
}

func (m *memRegistry) UpsertCompanyRegistry(_ context.Context, in Input) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reg[in.CompanyID] = in
	return nil
}

func (m *memRegistry) UpsertCompanyClassification(_ context.Context, c Classification) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.class[c.CompanyID] = c
	return nil
}

func TestRunShadow_ClassifiesMissingAndCaches(t *testing.T) {
	reg := newMemRegistry()
	payload := map[string]any{"companies": []Classification{{
		CompanyID:       "plat:99",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"software_tech"},
		BuyerMarketSize: MarketOver100k,
		BuyerOrgSize:    OrgSMB,
		SalesMotion:     MotionSalesLed,
		IsSoftware:      true,
		Confidence:      0.91,
		Reason:          "B2B SaaS",
	}}}
	b, _ := json.Marshal(payload)
	mock := llm.NewMockProvider()
	mock.DefaultResponse = string(b)

	inputs := []Input{{
		CompanyID: "plat:99",
		Name:      "SaaSy",
		// Must clear MinAboutRunes so LLM path runs (no domain-only classify).
		Description: "B2B SaaS workflow automation platform that helps mid-market sales and operations teams coordinate revenue work worldwide.",
		Industry:    "Software",
	}}

	stats, err := RunShadow(context.Background(), reg, mock, inputs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Classified != 1 || stats.CacheHits != 0 {
		t.Fatalf("first pass: %+v", stats)
	}

	// Second pass should hit cache.
	stats2, err := RunShadow(context.Background(), reg, mock, inputs, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats2.CacheHits != 1 || stats2.Classified != 0 {
		t.Fatalf("second pass: %+v", stats2)
	}
}

func TestRunShadow_StaleReclassifies(t *testing.T) {
	reg := newMemRegistry()
	reg.class["plat:old"] = Classification{
		CompanyID:       "plat:old",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"software_tech"},
		BuyerMarketSize: MarketOver100k,
		Confidence:      0.9,
		ClassifiedAt:    time.Now().UTC().Add(-DefaultStaleAfter - time.Hour),
	}
	payload := map[string]any{"companies": []Classification{{
		CompanyID:       "plat:old",
		SellsToType:     SellsToB2B,
		SellsToIndustry: []string{"developers"},
		BuyerMarketSize: MarketOver100k,
		BuyerOrgSize:    OrgSMB,
		SalesMotion:     MotionSelfServe,
		Confidence:      0.95,
		Reason:          "devtools",
	}}}
	b, _ := json.Marshal(payload)
	mock := llm.NewMockProvider()
	mock.DefaultResponse = string(b)

	stats, err := RunShadow(context.Background(), reg, mock, []Input{{
		CompanyID:   "plat:old",
		Name:        "OldCo",
		Description: "Developer tools platform sold to engineering teams at software companies of all sizes globally.",
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stats.Classified != 1 {
		t.Fatalf("stale should reclassify: %+v", stats)
	}
	if reg.class["plat:old"].SellsToIndustry[0] != "developers" {
		t.Fatalf("updated: %+v", reg.class["plat:old"])
	}
}

func TestInputFromPersonLead(t *testing.T) {
	in := InputFromPersonLead(leads.PersonLead{
		CompanyName:          "RelayHQ",
		CompanyDomain:        "https://www.relayhq.com",
		CompanyLinkedInURL:   "https://www.linkedin.com/company/222",
		CompanyIndustry:      "SaaS",
		CompanyEmployeeCount: 80,
		CompanyDescription:   "Workflow automation",
		CompanyHQCountry:     "United States",
	})
	if in.CompanyID != "plat:222" {
		t.Fatalf("id %q", in.CompanyID)
	}
	if in.Domain != "relayhq.com" {
		t.Fatalf("domain %q", in.Domain)
	}
	if in.EmployeeBand != Emp51_200 {
		t.Fatalf("band %q", in.EmployeeBand)
	}
}
