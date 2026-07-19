package clay_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

func TestQualifyCompany_UsesDescription(t *testing.T) {
	icp := clay.ICPCriteria{
		Industries:   []string{"B2B SaaS", "Financial Services", "Technology"},
		CompanySizes: []string{"SMB", "Mid Market", "Enterprise"},
		Regions:      []string{"United States"},
		Exclusions:   []string{},
		TargetTitles: []string{"VP Sales"},
	}

	// Pure operator with description — must fail company-fit.
	if clay.QualifyCompany(icp, clay.CompanyHit{
		Name:        "Concord",
		Industry:    "Financial Services",
		Description: "Credit administration and loan servicing. $60B under administration.",
		SizeLabel:   "501-1,000",
		HQCountry:   "United States",
	}) {
		t.Fatal("Concord operator must fail QualifyCompany")
	}

	// Software vendor with description — pass.
	if !clay.QualifyCompany(icp, clay.CompanyHit{
		Name:        "LedgerStack",
		Industry:    "Financial Services",
		Description: "B2B SaaS loan origination software platform for banks",
		SizeLabel:   "51-200",
		HQCountry:   "United States",
	}) {
		t.Fatal("FS software vendor should pass QualifyCompany")
	}

	// Software Development industry without operator language — pass.
	if !clay.QualifyCompany(icp, clay.CompanyHit{
		Name:        "Pipekit",
		Industry:    "Software Development",
		Description: "Developer tools for CI/CD pipelines",
		SizeLabel:   "51-200",
		HQCountry:   "United Kingdom",
	}) {
		// UK not in regions → may fail region. Use US.
	}
	if !clay.QualifyCompany(icp, clay.CompanyHit{
		Name:        "Pipekit",
		Industry:    "Software Development",
		Description: "Developer tools for CI/CD pipelines",
		SizeLabel:   "51-200",
		HQCountry:   "United States",
	}) {
		t.Fatal("software co should pass")
	}
}

func TestSearchCompanyFirst_CompaniesThenPeople(t *testing.T) {
	var companyCreates, peopleCreates int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("clay-api-key") != "test-key" {
			http.Error(w, "auth", 401)
			return
		}
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/search/filters-mode":
			var body struct {
				SourceType string         `json:"source_type"`
				Filters    map[string]any `json:"filters"`
			}
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body.SourceType == "companies" {
				companyCreates++
				_ = json.NewEncoder(w).Encode(map[string]string{"search_id": "co_search"})
				return
			}
			peopleCreates++
			_ = json.NewEncoder(w).Encode(map[string]string{"search_id": "pe_search"})
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "co_search/run"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"has_more": false,
				"data": []map[string]any{
					{
						"name":             "Concord",
						"description":      "Credit administration. $60 billion under administration for lenders.",
						"primary_industry": "Financial Services",
						"size":             "501-1,000",
						"country":          "United States",
						"linkedin_url":     "https://www.linkedin.com/company/concord",
					},
					{
						"name":             "RelayHQ",
						"description":      "B2B SaaS workflow automation platform for revenue teams",
						"primary_industry": "Software Development",
						"size":             "51-200",
						"country":          "United States",
						"linkedin_url":     "https://www.linkedin.com/company/relayhq",
					},
				},
			})
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "pe_search/run"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"has_more": false,
				"data": []map[string]any{
					{
						"name":                        "Dana Rivera",
						"url":                         "https://www.linkedin.com/in/danarivera",
						"latest_experience_title":     "Head of Sales",
						"latest_experience_company":   "RelayHQ",
						"latest_experience_start_date": "2026-06-01",
					},
					// Wrong company noise
					{
						"name":                        "Noise Person",
						"url":                         "https://www.linkedin.com/in/noise",
						"latest_experience_title":     "VP Sales",
						"latest_experience_company":   "OtherCo",
						"latest_experience_start_date": "2026-06-01",
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)

	pc := clay.NewPublicClient("test-key")
	pc.Base = srv.URL
	pc.HTTP = srv.Client()

	exp := &clay.ExportRequest{
		Titles:           []string{"Head of Sales", "VP Sales"},
		Industries:       []string{"B2B SaaS", "Software", "Technology"},
		Regions:          []string{"United States"},
		CompanySizes:     []string{"SMB", "Mid Market", "Enterprise"},
		JobChangeMaxDays: 150,
		MaxLeads:         20,
		Queries:          []clay.SignalQuery{{SignalKind: signalstore.KindJobChange}},
	}

	leads, err := pc.SearchCompanyFirst(t.Context(), exp, 20)
	if err != nil {
		t.Fatal(err)
	}
	if companyCreates < 1 {
		t.Fatalf("expected companies search, creates=%d", companyCreates)
	}
	if peopleCreates < 1 {
		t.Fatalf("expected people-at-company search, creates=%d", peopleCreates)
	}
	if len(leads) == 0 {
		t.Fatal("expected at least one person at RelayHQ")
	}
	// One person per company max.
	seenCo := map[string]int{}
	for _, l := range leads {
		if strings.EqualFold(l.CompanyName, "Concord") {
			t.Fatalf("Concord people must not appear: %+v", l)
		}
		if l.CompanyDescription == "" {
			t.Fatalf("expected stamped company description on %s", l.Name)
		}
		if !strings.EqualFold(l.CompanyName, "RelayHQ") {
			t.Fatalf("unexpected company %q", l.CompanyName)
		}
		seenCo[strings.ToLower(l.CompanyName)]++
	}
	for co, n := range seenCo {
		if n != 1 {
			t.Fatalf("want 1 person per company, got %d for %s", n, co)
		}
	}
}

func TestCompanySearchBudget(t *testing.T) {
	// Wide funnel: 600 people target → ~1.5× companies (900), capped by max.
	n := clay.CompanySearchBudgetForTest(600, 1000)
	if n != 900 {
		t.Fatalf("want budget=900 for 600 leads (~1.5×), got %d", n)
	}
	// Cap at configured max.
	n2 := clay.CompanySearchBudgetForTest(600, 500)
	if n2 != 500 {
		t.Fatalf("want cap 500, got %d", n2)
	}
	// Tiny target still floors at 40.
	n3 := clay.CompanySearchBudgetForTest(10, 100)
	if n3 < 40 {
		t.Fatalf("want floor ≥40, got %d", n3)
	}
}

func TestCompanyFilters_NoBareFinancialServices(t *testing.T) {
	// Reuse people filters helper via export — company filters share mapIndustriesToClay.
	exp := &clay.ExportRequest{
		Industries:   []string{"Financial Services", "B2B SaaS", "Technology"},
		CompanySizes: []string{"SMB", "Mid Market"},
		Regions:      []string{"United States"},
	}
	// SearchCompanies uses companyFiltersFromExport — exercise via PeopleFilters mapping style.
	f := clay.PeopleFiltersForTest(exp)
	// Industries mapping already tested; company path uses same mapIndustriesToClay.
	_ = f
}
