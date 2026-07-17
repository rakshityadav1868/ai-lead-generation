package clay_test

import (
	"strings"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/clay"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
)

// saasICP is the seed ICP used for the 10-row validation set (Table 1).
func saasICP() clay.ICPCriteria {
	return clay.ICPCriteria{
		Industries:       []string{"SaaS", "Software", "AI Infrastructure", "Developer Tools"},
		EmployeeMin:      20,
		EmployeeMax:      500,
		CompanySizes:     []string{"SMB", "Mid Market"},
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
			failSub: "employee count",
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
		EmployeeMin:      20,
		EmployeeMax:      500,
		ExcludeCompanies: []string{"BadCo"},
		JobChangeMaxDays: 150,
	}
	c := clay.CriteriaFromExport(exp)
	if len(c.TargetTitles) != 2 || c.EmployeeMin != 20 || c.JobChangeMaxDays != 150 {
		t.Fatalf("%+v", c)
	}
	if c.Exclusions[0] != "BadCo" {
		t.Fatalf("exclusions %v", c.Exclusions)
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
