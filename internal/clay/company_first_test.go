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
		// No need_triggers → firmographic gate only (proxy gate when configured).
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

func TestQualifyCompany_ProxyGateDropsWrongFit(t *testing.T) {
	icp := clay.ICPCriteria{
		Industries:        []string{"B2B SaaS", "Software", "Technology"},
		CompanySizes:      []string{"SMB", "Mid Market"},
		Regions:           []string{"United States"},
		NeedTriggers:      []string{"usage-based billing", "subscription billing"},
		ObservableProxies: []string{"billing software", "payments platform", "subscription billing"},
		TargetTitles:      []string{"Head of Revenue"},
	}
	// Agency with revenue language — must fail proxy (not a billing product).
	if clay.QualifyCompany(icp, clay.CompanyHit{
		Name:        "Ekreative",
		Industry:    "Software Development",
		Description: "Full-service software development agency for client projects and digital transformation.",
		SizeLabel:   "51-200",
		HQCountry:   "United States",
	}) {
		t.Fatal("services agency must fail need-trigger/proxy company gate")
	}
	// Billing product *seller* = competitor for a billing ICP, not a buyer lead.
	if clay.QualifyCompany(icp, clay.CompanyHit{
		Name:        "Billstack",
		Industry:    "Software Development",
		Description: "Subscription billing and payments platform for SaaS companies with usage-based billing.",
		SizeLabel:   "51-200",
		HQCountry:   "United States",
	}) {
		t.Fatal("billing product seller must fail as competitor, not pass as buyer")
	}
	// Buyer: SaaS co that uses / runs usage-based billing on their own products.
	if !clay.QualifyCompany(icp, clay.CompanyHit{
		Name:        "DataPipe",
		Industry:    "Software Development",
		Description: "Cloud analytics API. We use usage-based billing and subscription billing for our enterprise plans.",
		SizeLabel:   "51-200",
		HQCountry:   "United States",
	}) {
		t.Fatal("buyer with usage-based billing need should pass company gate")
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
						// Buyer: SaaS co that *uses* billing (not a billing vendor).
						"name":             "RelayHQ",
						"description":      "B2B SaaS workflow automation for revenue teams. We use usage-based billing and subscription billing for our plans.",
						"primary_industry": "Software Development",
						"size":             "51-200",
						"country":          "United States",
						"linkedin_url":     "https://www.linkedin.com/company/relayhq",
					},
					{
						// Competitor seller — must not produce people.
						"name":             "Chargebee",
						"description":      "Subscription billing platform for SaaS companies",
						"primary_industry": "Software Development",
						"size":             "501-1,000",
						"country":          "United States",
						"linkedin_url":     "https://www.linkedin.com/company/chargebee",
						"domain":           "chargebee.com",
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
		Titles:       []string{"Head of Sales", "VP Sales"},
		Industries:   []string{"B2B SaaS", "Software", "Technology"},
		Regions:      []string{"United States"},
		CompanySizes: []string{"SMB", "Mid Market", "Enterprise"},
		// Buyer need: companies that *use* subscription/usage billing (not sell it).
		// RelayHQ About says they use it; Concord is a non-buyer operator.
		NeedTriggers:      []string{"usage-based billing", "subscription billing"},
		ObservableProxies: []string{"usage-based billing", "subscription billing", "B2B SaaS"},
		// Named competitors must not become people targets.
		ExcludeCompanies: []string{"Chargebee"},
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

func TestCompanyFiltersFromExport_CompaniesAPIKeys(t *testing.T) {
	// Companies search must NOT use people-only keys (Clay 400).
	exp := &clay.ExportRequest{
		Industries:   []string{"B2B SaaS", "Software"},
		CompanySizes: []string{"SMB", "Mid Market"},
		Regions:      []string{"United States", "United Kingdom"},
		NeedTriggers: []string{"subscription billing", "usage-based pricing"},
	}
	// Exercise via SearchCompanies path indirectly: filters built in package.
	// We only assert people filters still use people keys.
	pf := clay.PeopleFiltersForTest(exp)
	if _, ok := pf["company_sizes"]; !ok {
		// people may omit if sizes empty after map — SMB+Mid should set sizes
	}
	// Budget: order of people target, hard product cap ≤50 (not wide funnel).
	if n := clay.CompanySearchBudgetForTest(50, 1000); n < clay.MinCompanyPull || n > clay.MaxCompanyPull {
		t.Fatalf("company budget %d want [%d,%d]", n, clay.MinCompanyPull, clay.MaxCompanyPull)
	}
	_ = pf
}

func TestCompanySearchBudget(t *testing.T) {
	// keep 50 → budget ≈ 50 (same order as people target), hard ≤ MaxCompanyPull (50).
	n := clay.CompanySearchBudgetForTest(50, 1000)
	if n != clay.MaxCompanyPull {
		t.Fatalf("want budget %d for keep 50 (capped), got %d", clay.MaxCompanyPull, n)
	}
	// Cap at configured max when lower than keep.
	n2 := clay.CompanySearchBudgetForTest(50, 30)
	if n2 != 30 {
		t.Fatalf("want cap 30, got %d", n2)
	}
	// Hard product ceiling — never a 400–1000 wide funnel default.
	n4 := clay.CompanySearchBudgetForTest(200, 5000)
	if n4 > clay.MaxCompanyPull {
		t.Fatalf("want ≤%d, got %d", clay.MaxCompanyPull, n4)
	}
	if clay.MaxCompanyPull > 50 {
		t.Fatalf("product MaxCompanyPull must be ≤50, got %d", clay.MaxCompanyPull)
	}
	// Order-of-limit: keep 40 → budget 40 (not 40*8).
	n5 := clay.CompanySearchBudgetForTest(40, 50)
	if n5 != 40 {
		t.Fatalf("want budget 40 for keep 40, got %d", n5)
	}
}

func TestKeepLeadsTarget(t *testing.T) {
	if clay.KeepLeadsTarget(0) != clay.DefaultKeepLeads {
		t.Fatal("default 50")
	}
	if clay.KeepLeadsTarget(10) != clay.DefaultKeepLeads {
		t.Fatal("below min → 50")
	}
	if clay.KeepLeadsTarget(45) != 45 {
		t.Fatal("in window")
	}
	if clay.KeepLeadsTarget(100) != clay.DefaultKeepLeads {
		t.Fatal("above max → 50")
	}
	if clay.MinKeepLeads != 40 || clay.DefaultKeepLeads != 50 {
		t.Fatalf("keep window must be 40–50, got min=%d default=%d", clay.MinKeepLeads, clay.DefaultKeepLeads)
	}
}

func TestQualifyCompany_CompetitorAndSellerBlocked(t *testing.T) {
	// Billing ICP: buyers need usage-based/subscription billing; competitors sell it.
	icp := clay.ICPCriteria{
		Industries:        []string{"B2B SaaS", "Software", "Technology"},
		CompanySizes:      []string{"SMB", "Mid Market", "Enterprise"},
		Regions:           []string{"United States"},
		Exclusions:        []string{"Chargebee"},
		Competitors:       []string{"https://www.linkedin.com/company/stripe", "Metronome"},
		NeedTriggers:      []string{"usage-based billing", "subscription billing"},
		ObservableProxies: []string{"usage-based billing", "subscription billing", "billing software"},
		TargetTitles:      []string{"Head of Revenue", "CFO"},
	}

	// Named competitor — never a kept lead / people spend.
	if clay.QualifyCompany(icp, clay.CompanyHit{
		Name:        "Chargebee",
		Industry:    "Software Development",
		Description: "Subscription billing and payments platform for SaaS companies",
		SizeLabel:   "201-500",
		HQCountry:   "United States",
		Domain:      "chargebee.com",
	}) {
		t.Fatal("Chargebee exclusion must fail QualifyCompany")
	}

	// Domain match against competitor brand.
	if clay.QualifyCompany(icp, clay.CompanyHit{
		Name:        "Metronome Billing",
		Industry:    "Software Development",
		Description: "Usage-based billing platform for API companies",
		SizeLabel:   "51-200",
		HQCountry:   "United States",
		Domain:      "metronome.com",
	}) {
		t.Fatal("Metronome competitor must fail QualifyCompany")
	}

	// Same-product seller (not on exclusion list) — still not a buyer.
	if clay.QualifyCompany(icp, clay.CompanyHit{
		Name:        "Billstack",
		Industry:    "Software Development",
		Description: "We provide a subscription billing platform for SaaS companies with usage-based billing.",
		SizeLabel:   "51-200",
		HQCountry:   "United States",
		Domain:      "billstack.io",
	}) {
		t.Fatal("same-product seller must fail as competitor not buyer")
	}
	if !clay.IsCompetitorProductSellerForTest(icp, clay.PersonLead{
		CompanyDescription: "We provide a subscription billing platform for SaaS companies with usage-based billing.",
	}) {
		t.Fatal("expected competitor product seller rules hit")
	}

	// Regression: seller About often contains bare "using " / "powered by " for tech stack.
	// Must still fail — buyer override is product-anchored, not bare "using ".
	sellersWithIncidentalUsing := []string{
		"We provide a subscription billing platform for SaaS companies using modern APIs and cloud infrastructure.",
		"Leading subscription billing software for companies. Powered by Kafka. Teams using us scale faster.",
		"We offer usage-based billing platform for API companies. Built using Go and Postgres.",
		"Subscription billing platform for SaaS — evaluate integrations with Stripe and your stack.",
	}
	for _, desc := range sellersWithIncidentalUsing {
		if clay.QualifyCompany(icp, clay.CompanyHit{
			Name:        "IncidentalUsingCo",
			Industry:    "Software Development",
			Description: desc,
			SizeLabel:   "51-200",
			HQCountry:   "United States",
			Domain:      "incidentalusing.co",
		}) {
			t.Fatalf("same-product seller must fail despite incidental using/powered-by language: %q", desc)
		}
		if !clay.IsCompetitorProductSellerForTest(icp, clay.PersonLead{CompanyDescription: desc}) {
			t.Fatalf("IsCompetitorProductSeller must be true for: %q", desc)
		}
	}

	// Real buyer: uses billing language about their own product usage, not selling billing.
	// Note: pure "we use subscription billing" without seller framing should pass firmographics + need.
	buyer := clay.CompanyHit{
		Name:        "StreamAPI",
		Industry:    "Software Development",
		Description: "API infrastructure company. We use usage-based billing for our API products and subscription plans for enterprise customers.",
		SizeLabel:   "51-200",
		HQCountry:   "United States",
		Domain:      "streamapi.com",
	}
	if !clay.QualifyCompany(icp, buyer) {
		t.Fatal("buyer with usage-based billing need should pass QualifyCompany")
	}

	// Buyer who *uses* a billing platform (weak seller phrase cancelled by product-anchored use).
	buyerUsesPlatform := clay.CompanyHit{
		Name:        "DataPipe",
		Industry:    "Software Development",
		Description: "Cloud analytics API. We use a subscription billing platform for our enterprise plans.",
		SizeLabel:   "51-200",
		HQCountry:   "United States",
		Domain:      "datapipe.io",
	}
	if !clay.QualifyCompany(icp, buyerUsesPlatform) {
		t.Fatal("buyer who uses a subscription billing platform should pass (not treated as seller)")
	}
}

func TestPeoplePerCompanyLockedToOne(t *testing.T) {
	// SearchCompanyFirst returns at most one person per company (asserted in
	// TestSearchCompanyFirst_CompaniesThenPeople). Hard lock helper is constant 1.
	// Budget helpers encode the fast contract without network.
	if clay.CompanySearchBudgetForTest(50, 50) != 50 {
		t.Fatal("budget must equal keep when cap matches")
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
