package clay_test

import (
	"strings"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// saasICP is the seed ICP used for the 10-row validation set (Table 1).
func saasICP() clay.ICPCriteria {
	return clay.ICPCriteria{
		Industries:       []string{"SaaS", "Software", "AI Infrastructure", "Developer Tools"},
		CompanySizes:     []string{"SMB", "Mid Market"}, // labels only — no employee_min/max
		Regions:          []string{"United States", "United Kingdom", "Canada"},
		Exclusions:       []string{"intern", "student"},
		Competitors:      []string{"CompetitorCorp", "https://www.linkedin.com/company/rival-saas"},
		JobChangeMaxDays: 150,
		// Sales-buyer ICP (matches product default). titleMatchesICP rejects pure
		// eng/CTO when the ICP is sales-heavy — keep seed titles sales-focused.
		TargetTitles: []string{"Founder", "VP Sales", "Head of Sales", "CRO", "Director of Sales"},
	}
}

func recentStart() string {
	return time.Now().UTC().AddDate(0, 0, -30).Format("2006-01-02")
}

func oldStart() string {
	return time.Now().UTC().AddDate(0, 0, -200).Format("2006-01-02")
}

// TestCompanyFitGate_Seed10 validates STEP 5 before scaling:
// 5 rows that MUST QUALIFY and 5 that MUST be SKIPPED (incl. container co).
func TestCompanyFitGate_Seed10(t *testing.T) {
	icp := saasICP()
	start := recentStart()

	type row struct {
		name string
		lead clay.PersonLead
		want bool // true = QUALIFIED
		// failSub is required in Label when want=false
		failSub string
	}

	rows := []row{
		// ── 5 that SHOULD pass ──────────────────────────────────────────
		{
			name: "pass_us_saas_vp_sales_job_change",
			lead: clay.PersonLead{
				SignalKind:           signalstore.KindJobChange,
				Name:                 "Ada Okonkwo",
				Title:                "VP Sales",
				CompanyName:          "Northstar Analytics",
				JobChangeDate:        start,
				CompanyIndustry:      "Software Development",
				CompanyEmployeeCount: 120,
				CompanyHQCountry:     "United States",
				CompanyDescription:   "B2B SaaS analytics platform for revenue teams",
			},
			want: true,
		},
		{
			name: "pass_uk_devtools_director_sales",
			lead: clay.PersonLead{
				SignalKind:           signalstore.KindJobChange,
				Name:                 "Ben Carter",
				Title:                "Director of Sales",
				CompanyName:          "Pipekit",
				JobChangeDate:        start,
				CompanyIndustry:      "Technology, Information and Internet",
				CompanyEmployeeCount: 80,
				CompanyHQCountry:     "United Kingdom",
				CompanyDescription:   "Developer tools for CI/CD pipelines",
			},
			want: true,
		},
		{
			name: "pass_canada_ai_founder_icp_match",
			lead: clay.PersonLead{
				SignalKind:           signalstore.KindICPMatch,
				Name:                 "Camille Dupont",
				Title:                "Founder",
				CompanyName:          "LatticeMind",
				CompanyIndustry:      "Artificial Intelligence",
				CompanyEmployeeCount: 45,
				CompanyHQCountry:     "Canada",
				CompanyDescription:   "AI infrastructure for enterprise MLOps",
			},
			want: true,
		},
		{
			name: "pass_us_midmarket_head_sales_hiring_signal",
			lead: clay.PersonLead{
				SignalKind:           signalstore.KindHiring,
				Name:                 "Dana Rivera",
				Title:                "Head of Sales",
				CompanyName:          "RelayHQ",
				CompanyIndustry:      "SaaS",
				CompanyEmployeeCount: 250,
				CompanyHQCountry:     "United States",
				CompanyDescription:   "SaaS workflow automation",
				SourceURL:            "https://www.linkedin.com/jobs/view/123",
			},
			want: true,
		},
		{
			name: "pass_us_cro_with_size_band_only",
			lead: clay.PersonLead{
				SignalKind:           signalstore.KindJobChange,
				Name:                 "Eli Zhang",
				Title:                "CRO",
				CompanyName:          "Stackform",
				JobChangeDate:        start,
				CompanyIndustry:      "Developer Tools",
				CompanyEmployeeCount: 60,
				CompanyHQCountry:     "United States",
			},
			want: true,
		},

		// ── 5 that SHOULD fail (container company + other hard fails) ──
		{
			// THE motivating case: person title + recent job change, wrong company.
			name: "fail_uk_shipping_container_company",
			lead: clay.PersonLead{
				SignalKind:           signalstore.KindJobChange,
				Name:                 "Frank Hale",
				Title:                "VP Sales",
				CompanyName:          "Atlantic Container Lines",
				JobChangeDate:        start,
				CompanyIndustry:      "Maritime Shipping",
				CompanyEmployeeCount: 200,
				CompanyHQCountry:     "United Kingdom",
				CompanyDescription:   "Shipping container logistics and port operations",
			},
			want:    false,
			failSub: "industry",
		},
		{
			name: "fail_wrong_region_india_when_icp_is_na_uk",
			lead: clay.PersonLead{
				SignalKind:           signalstore.KindJobChange,
				Name:                 "Gita Patel",
				Title:                "VP Sales",
				CompanyName:          "CloudNest SaaS",
				JobChangeDate:        start,
				CompanyIndustry:      "Software Development",
				CompanyEmployeeCount: 100,
				CompanyHQCountry:     "India",
				CompanyDescription:   "B2B SaaS CRM",
			},
			want:    false,
			failSub: "HQ country",
		},
		{
			name: "fail_size_too_large_enterprise",
			lead: clay.PersonLead{
				SignalKind:           signalstore.KindJobChange,
				Name:                 "Hank Miller",
				Title:                "VP Sales",
				CompanyName:          "MegaSoft Inc",
				JobChangeDate:        start,
				CompanyIndustry:      "Software Development",
				CompanyEmployeeCount: 50000,
				CompanyHQCountry:     "United States",
			},
			want:    false,
			failSub: "size",
		},
		{
			name: "fail_competitor_company",
			lead: clay.PersonLead{
				SignalKind:           signalstore.KindJobChange,
				Name:                 "Ivy Chen",
				Title:                "VP Sales",
				CompanyName:          "CompetitorCorp",
				JobChangeDate:        start,
				CompanyIndustry:      "SaaS",
				CompanyEmployeeCount: 90,
				CompanyHQCountry:     "United States",
			},
			want:    false,
			failSub: "competitor",
		},
		{
			name: "fail_job_change_too_old",
			lead: clay.PersonLead{
				SignalKind:           signalstore.KindJobChange,
				Name:                 "Jake Owens",
				Title:                "VP Sales",
				CompanyName:          "FreshCRM",
				JobChangeDate:        oldStart(),
				CompanyIndustry:      "SaaS",
				CompanyEmployeeCount: 75,
				CompanyHQCountry:     "United States",
			},
			want:    false,
			failSub: "older than",
		},
	}

	if len(rows) != 10 {
		t.Fatalf("seed set must be 10 rows, got %d", len(rows))
	}

	var passN, failN int
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			dec := clay.QualifyLead(icp, r.lead)
			if dec.Qualified != r.want {
				t.Fatalf("qualified=%v want %v\nlabel=%s\ncompany_fit=%v person_fit=%v\nindustry=%+v size=%+v region=%+v excl=%+v title=%+v recency=%+v",
					dec.Qualified, r.want, dec.Label,
					dec.CompanyFit, dec.PersonFit,
					dec.IndustryMatch, dec.SizeMatch, dec.RegionMatch,
					dec.NotExcluded, dec.TitleMatch, dec.SignalRecency)
			}
			if r.want {
				if dec.Label != "QUALIFIED" {
					t.Fatalf("label=%q want QUALIFIED", dec.Label)
				}
				if !dec.CompanyFit || !dec.PersonFit {
					t.Fatalf("both fits must be true: company=%v person=%v", dec.CompanyFit, dec.PersonFit)
				}
				passN++
			} else {
				if !strings.HasPrefix(dec.Label, "SKIPPED:") {
					t.Fatalf("label=%q want SKIPPED: …", dec.Label)
				}
				if r.failSub != "" && !strings.Contains(strings.ToLower(dec.Label), strings.ToLower(r.failSub)) {
					t.Fatalf("label=%q should mention %q", dec.Label, r.failSub)
				}
				failN++
			}
		})
	}

	// Top-level tally (runs after subtests count via re-eval for clarity).
	passN, failN = 0, 0
	for _, r := range rows {
		dec := clay.QualifyLead(icp, r.lead)
		if dec.Qualified {
			passN++
		} else {
			failN++
		}
	}
	if passN != 5 || failN != 5 {
		t.Fatalf("seed tally pass=%d fail=%d want 5/5", passN, failN)
	}
}

func TestFilterQualified_DropsContainerKeepsSaaS(t *testing.T) {
	icp := saasICP()
	start := recentStart()
	leads := []clay.PersonLead{
		{
			SignalKind: signalstore.KindJobChange, Name: "Good", Title: "VP Sales",
			CompanyName: "Acme SaaS", JobChangeDate: start,
			CompanyIndustry: "SaaS", CompanyEmployeeCount: 100, CompanyHQCountry: "United States",
		},
		{
			SignalKind: signalstore.KindJobChange, Name: "Bad", Title: "VP Sales",
			CompanyName: "Atlantic Container Lines", JobChangeDate: start,
			CompanyIndustry: "Maritime Shipping", CompanyEmployeeCount: 200, CompanyHQCountry: "United Kingdom",
			CompanyDescription: "Shipping container logistics",
		},
	}
	pass, skipped := clay.FilterQualified(icp, leads)
	if len(pass) != 1 || pass[0].Name != "Good" {
		t.Fatalf("pass=%+v", pass)
	}
	if len(skipped) != 1 {
		t.Fatalf("skipped=%d want 1", len(skipped))
	}
	if !strings.Contains(strings.ToLower(skipped[0].Label), "industry") {
		t.Fatalf("skip reason=%q", skipped[0].Label)
	}
}

func TestCriteriaFromExport_MapsICP(t *testing.T) {
	exp := &clay.ExportRequest{
		Titles:           []string{"CTO", "VP Sales"},
		Industries:       []string{"SaaS"},
		Regions:          []string{"United States"},
		CompanySizes:     []string{"SMB", "Mid Market"},
		ExcludeCompanies: []string{"BadCo"},
		JobChangeMaxDays: 150,
	}
	c := clay.CriteriaFromExport(exp)
	if len(c.TargetTitles) != 2 || c.JobChangeMaxDays != 150 {
		t.Fatalf("%+v", c)
	}
	if len(c.CompanySizes) != 2 {
		t.Fatalf("sizes %v", c.CompanySizes)
	}
	if c.Exclusions[0] != "BadCo" {
		t.Fatalf("exclusions %v", c.Exclusions)
	}
}

// Concord-style false positive: pure financial operator tagged "Financial Services"
// must not pass when ICP lists that sector as requires_software_buyer.
func TestIndustryMatch_RejectsPureOperatorFinancialServices(t *testing.T) {
	reqTrue := true
	icp := saasICP()
	// Real Scout ICPs often include broad "Technology" — that must NOT free-pass
	// operators whose marketing says "technology-driven solutions".
	icp.Industries = []string{"Financial Services", "B2B SaaS", "Technology", "Professional Services"}
	icp.IndustryEntries = []campaign.IndustryEntry{
		{
			Industry:              "Financial Services",
			BuyerFraming:          "Financial Services companies looking to adopt SaaS/automation tools",
			RequiresSoftwareBuyer: &reqTrue,
			Note:                  "Exclude pure loan servicers / credit admins",
		},
	}
	// Enterprise allowed so size is not the fail reason for ~500-1000 headcount.
	icp.CompanySizes = []string{"SMB", "Mid Market", "Enterprise"}

	// Real Concord company blurb (Scout false positive).
	concordDesc := `Concord is your hub for every aspect of credit administration. With $60 billion under administration, 5 million accounts, and 225+ client relationships, we don't just monitor. We manage.

We provide end-to-end credit administration services designed to connect investors, originators, and consumers — empowering lenders and originators with technology-driven solutions built for the way modern lending works.

Founded in 1988 and headquartered in Scottsdale, Arizona, with offices in Texas and Mexico City, Concord has grown into a leading force in asset-backed finance, processing $4.5 billion in annual payments and supporting 225+ partnerships across the financial services landscape.

Backed by GTCR, a premier financial services and technology investor, we are recognized for consistent growth, operational excellence, and a commitment to innovation.

With decades of industry expertise and a relentless focus on compliance and security, Concord serves as the trusted partner for credit originators and lenders nationwide.

For more information visit: www.concordfinance.com`

	dec := clay.QualifyLead(icp, clay.PersonLead{
		SignalKind:           signalstore.KindJobChange,
		Name:                 "Alex Operator",
		Title:                "VP Sales",
		CompanyName:          "Concord",
		JobChangeDate:        recentStart(),
		CompanyIndustry:      "Financial Services",
		CompanyEmployeeCount: 750,
		CompanyHQCountry:     "United States",
		CompanyDescription:   concordDesc,
		CompanyDomain:        "concordfinance.com",
	})
	if dec.Qualified {
		t.Fatalf("Concord pure operator should not qualify: %s\nindustry=%+v", dec.Label, dec.IndustryMatch)
	}
	if !strings.Contains(strings.ToLower(dec.Label), "operator") &&
		!strings.Contains(strings.ToLower(dec.Label), "software buyer") {
		t.Fatalf("skip reason should mention operator/software buyer, got %q", dec.Label)
	}

	// True fit: software vendor selling into financial services.
	dec2 := clay.QualifyLead(icp, clay.PersonLead{
		SignalKind:           signalstore.KindJobChange,
		Name:                 "Blair Vendor",
		Title:                "VP Sales",
		CompanyName:          "LedgerStack",
		JobChangeDate:        recentStart(),
		CompanyIndustry:      "Financial Services",
		CompanyEmployeeCount: 120,
		CompanyHQCountry:     "United States",
		CompanyDescription:   "B2B SaaS loan origination software platform for banks and credit unions",
	})
	if !dec2.Qualified {
		t.Fatalf("FS software vendor should qualify: %s", dec2.Label)
	}
}

// Legacy ICPs without industry_entries still reject pure operators on vertical tags.
func TestIndustryMatch_LegacyFlatIndustries_RejectsOperator(t *testing.T) {
	icp := saasICP()
	icp.Industries = []string{"Financial Services", "Professional Services"}
	// No IndustryEntries — gate still applies for pure operator verticals.

	dec := clay.QualifyLead(icp, clay.PersonLead{
		SignalKind:           signalstore.KindJobChange,
		Name:                 "Casey",
		Title:                "VP Sales",
		CompanyName:          "Metro Credit Admin",
		JobChangeDate:        recentStart(),
		CompanyIndustry:      "Financial Services",
		CompanyEmployeeCount: 200,
		CompanyHQCountry:     "United States",
		CompanyDescription:   "Loan servicing and credit administration operations",
	})
	if dec.Qualified {
		t.Fatalf("pure operator should fail without industry_entries: %s", dec.Label)
	}
}

// Clay free search often returns name-only rows (no industry/description).
// Concord must not soft-pass when ICP includes Financial Services framing.
func TestIndustryMatch_NoEnrichment_RejectsConcordNameOnly(t *testing.T) {
	icp := saasICP()
	icp.Industries = []string{"B2B SaaS", "Financial Services", "Technology"}
	icp.CompanySizes = []string{"SMB", "Mid Market", "Enterprise"}

	dec := clay.QualifyLead(icp, clay.PersonLead{
		SignalKind:    signalstore.KindJobChange,
		Name:          "Andrew Coffey",
		Title:         "Senior Vice President of Enterprise Sales | Partnerships",
		CompanyName:   "Concord",
		JobChangeDate: recentStart(),
		// No CompanyIndustry / CompanyDescription — the real free-search path.
		CompanyHQCountry: "United States",
	})
	if dec.Qualified {
		t.Fatalf("name-only Concord must not soft-pass: %s industry=%+v", dec.Label, dec.IndustryMatch)
	}
}

func TestProductSizeBounds_Ladder(t *testing.T) {
	// SMB + Mid → 1–500
	icp := clay.ICPCriteria{CompanySizes: []string{"SMB", "Mid Market"}}
	dec := clay.QualifyLead(icp, clay.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Acme SaaS", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 400,
	})
	// Need titles for person fit — set full saasICP fields except sizes
	icp = saasICP()
	icp.CompanySizes = []string{"SMB", "Mid Market"}
	dec = clay.QualifyLead(icp, clay.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Acme SaaS", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 400,
	})
	if !dec.Qualified {
		t.Fatalf("400 should pass SMB+Mid 1-500: %s", dec.Label)
	}
	dec = clay.QualifyLead(icp, clay.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Acme SaaS", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 800,
	})
	if dec.Qualified {
		t.Fatalf("800 must fail SMB+Mid max 500: %s", dec.Label)
	}

	// Mid only → 250–500
	icp.CompanySizes = []string{"Mid Market"}
	dec = clay.QualifyLead(icp, clay.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Acme SaaS", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 100,
	})
	if dec.Qualified {
		t.Fatalf("100 must fail Mid-only min 250: %s", dec.Label)
	}
	dec = clay.QualifyLead(icp, clay.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Acme SaaS", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 300,
	})
	if !dec.Qualified {
		t.Fatalf("300 should pass Mid-only 250-500: %s", dec.Label)
	}

	// Enterprise only → 500+, no upper
	icp.CompanySizes = []string{"Enterprise"}
	dec = clay.QualifyLead(icp, clay.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Mega Corp", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 12000,
	})
	if !dec.Qualified {
		t.Fatalf("12k should pass Enterprise 500+: %s", dec.Label)
	}
	dec = clay.QualifyLead(icp, clay.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Tiny Co", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 100,
	})
	if dec.Qualified {
		t.Fatalf("100 must fail Enterprise min 500: %s", dec.Label)
	}
}

func TestSizeMatch_BlocksWellKnownEnterpriseWithoutHeadcount(t *testing.T) {
	icp := saasICP() // SMB + Mid Market
	// No CompanyEmployeeCount — free Clay path.
	dec := clay.QualifyLead(icp, clay.PersonLead{
		SignalKind:    signalstore.KindJobChange,
		Name:          "Josh",
		Title:         "Director, Enterprise Sales",
		CompanyName:   "New Relic",
		JobChangeDate: recentStart(),
		CompanyIndustry:  "Software Development",
		CompanyHQCountry: "United States",
	})
	if dec.Qualified {
		t.Fatalf("New Relic must fail size gate: %s", dec.Label)
	}
	// User-facing reason: plain size fail only — never mega-list wording.
	low := strings.ToLower(dec.Label)
	if !strings.Contains(low, "size") {
		t.Fatalf("want size fail reason, got %q", dec.Label)
	}
	for _, ban := range []string{"mega", "well-known", "large employer", "new relic"} {
		if strings.Contains(low, ban) {
			t.Fatalf("must not expose mega list in reason (found %q): %s", ban, dec.Label)
		}
	}

	// True mid-market unknown brand still soft-passes without headcount.
	dec2 := clay.QualifyLead(icp, clay.PersonLead{
		SignalKind:       signalstore.KindJobChange,
		Name:             "Ada",
		Title:            "VP Sales",
		CompanyName:      "Northstar Analytics",
		JobChangeDate:    recentStart(),
		CompanyIndustry:  "SaaS",
		CompanyHQCountry: "United States",
	})
	if !dec2.Qualified {
		t.Fatalf("unknown SMB/mid brand should still qualify: %s", dec2.Label)
	}
}

func TestSizeMatch_HardFailWhenCountOutsideBand(t *testing.T) {
	icp := saasICP()
	dec := clay.QualifyLead(icp, clay.PersonLead{
		SignalKind:           signalstore.KindJobChange,
		Name:                 "Hank",
		Title:                "VP Sales",
		CompanyName:          "MegaSoft Inc",
		JobChangeDate:        recentStart(),
		CompanyIndustry:      "Software Development",
		CompanyEmployeeCount: 12000,
		CompanyHQCountry:     "United States",
	})
	if dec.Qualified {
		t.Fatalf("12k employees must fail: %s", dec.Label)
	}
}

func TestIndustryMatch_NameFallbackRejectsRealty(t *testing.T) {
	// No enrichment industry — name/title blob must still block clear non-ICP.
	icp := saasICP()
	dec := clay.QualifyLead(icp, clay.PersonLead{
		SignalKind:    signalstore.KindJobChange,
		Name:          "Aditya",
		Title:         "VP Sales",
		CompanyName:   "Great Value Realty",
		JobChangeDate: recentStart(),
		// No CompanyIndustry / HQ / size → soft-pass size/region; industry via name.
	})
	if dec.Qualified {
		t.Fatalf("realty must not qualify: %s", dec.Label)
	}
}
