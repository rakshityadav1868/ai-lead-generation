package leads_test

import (
	"strings"
	"testing"
	"time"

	"github.com/rakshityadav1868/ai-lead-generation/internal/campaign"
	"github.com/rakshityadav1868/ai-lead-generation/internal/discovery/signalstore"
	"github.com/rakshityadav1868/ai-lead-generation/internal/leads"
)

// saasICP is the seed ICP used for the 10-row validation set (Table 1).
func saasICP() leads.ICPCriteria {
	return leads.ICPCriteria{
		Industries:   []string{"SaaS", "Software", "AI Infrastructure", "Developer Tools"},
		CompanySizes: []string{"SMB", "Mid Market"}, // labels only — no employee_min/max
		Regions:      []string{"United States", "United Kingdom", "Canada"},
		Exclusions:   []string{"intern", "student"},
		Competitors:  []string{"CompetitorCorp", "https://www.linkedin.com/company/rival-saas"},
		// Fail-closed need gate: broad product words covering seed company abouts.
		NeedTriggers: []string{
			"saas", "software", "platform", "developer", "analytics", "workflow",
			"automation", "infrastructure", "tools", "crm", "mlops", "pipeline",
		},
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
		lead leads.PersonLead
		want bool // true = QUALIFIED
		// failSub is required in Label when want=false
		failSub string
	}

	rows := []row{
		// ── 5 that SHOULD pass ──────────────────────────────────────────
		{
			name: "pass_us_saas_vp_sales_job_change",
			lead: leads.PersonLead{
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
			lead: leads.PersonLead{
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
			lead: leads.PersonLead{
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
			lead: leads.PersonLead{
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
			lead: leads.PersonLead{
				SignalKind:           signalstore.KindJobChange,
				Name:                 "Eli Zhang",
				Title:                "CRO",
				CompanyName:          "Stackform",
				JobChangeDate:        start,
				CompanyIndustry:      "Developer Tools",
				CompanyEmployeeCount: 60,
				CompanyHQCountry:     "United States",
				CompanyDescription:   "Developer tools platform for software engineering teams",
			},
			want: true,
		},

		// ── 5 that SHOULD fail (container company + other hard fails) ──
		{
			// THE motivating case: person title + recent job change, wrong company.
			name: "fail_uk_shipping_container_company",
			lead: leads.PersonLead{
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
			lead: leads.PersonLead{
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
			lead: leads.PersonLead{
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
			lead: leads.PersonLead{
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
			lead: leads.PersonLead{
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
			dec := leads.QualifyLead(icp, r.lead)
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
				if r.failSub != "" {
					low := strings.ToLower(dec.Label)
					// Container co may fail as industry or pure-operator — both OK.
					if r.failSub == "industry" {
						if !strings.Contains(low, "industry") &&
							!strings.Contains(low, "operator") &&
							!strings.Contains(low, "software buyer") {
							t.Fatalf("label=%q should mention industry/operator", dec.Label)
						}
					} else if !strings.Contains(low, strings.ToLower(r.failSub)) {
						t.Fatalf("label=%q should mention %q", dec.Label, r.failSub)
					}
				}
				failN++
			}
		})
	}

	// Top-level tally (runs after subtests count via re-eval for clarity).
	passN, failN = 0, 0
	for _, r := range rows {
		dec := leads.QualifyLead(icp, r.lead)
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
	batch := []leads.PersonLead{
		{
			SignalKind: signalstore.KindJobChange, Name: "Good", Title: "VP Sales",
			CompanyName: "Acme SaaS", JobChangeDate: start,
			CompanyIndustry: "SaaS", CompanyEmployeeCount: 100, CompanyHQCountry: "United States",
			CompanyDescription: "B2B SaaS platform for revenue teams",
		},
		{
			SignalKind: signalstore.KindJobChange, Name: "Bad", Title: "VP Sales",
			CompanyName: "Atlantic Container Lines", JobChangeDate: start,
			CompanyIndustry: "Maritime Shipping", CompanyEmployeeCount: 200, CompanyHQCountry: "United Kingdom",
			CompanyDescription: "Shipping container logistics",
		},
	}
	pass, skipped := leads.FilterQualified(icp, batch)
	if len(pass) != 1 || pass[0].Name != "Good" {
		t.Fatalf("pass=%+v", pass)
	}
	if len(skipped) != 1 {
		t.Fatalf("skipped=%d want 1", len(skipped))
	}
	low := strings.ToLower(skipped[0].Label)
	if !strings.Contains(low, "industry") && !strings.Contains(low, "operator") && !strings.Contains(low, "software buyer") {
		t.Fatalf("skip reason=%q", skipped[0].Label)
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

	dec := leads.QualifyLead(icp, leads.PersonLead{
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
	low := strings.ToLower(dec.Label)
	if !strings.Contains(low, "operator") &&
		!strings.Contains(low, "software buyer") &&
		!strings.Contains(low, "software product") &&
		!strings.Contains(low, "sector") {
		t.Fatalf("skip reason should mention operator/software product, got %q", dec.Label)
	}

	// True fit: software vendor selling into financial services.
	dec2 := leads.QualifyLead(icp, leads.PersonLead{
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

// Mixed SaaS+FS ICP without industry_entries still rejects pure loan servicers.
func TestIndustryMatch_LegacyFlatIndustries_RejectsOperator(t *testing.T) {
	icp := saasICP()
	// Mixed shape (SaaS + vertical) — pure operators are not SaaS product cos.
	icp.Industries = []string{"B2B SaaS", "Financial Services"}

	dec := leads.QualifyLead(icp, leads.PersonLead{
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
		t.Fatalf("mixed SaaS+FS ICP should reject pure loan servicer: %s", dec.Label)
	}
}

// ICP-relative fitting: same company good for one user, bad for another.
func TestIndustryMatch_ICPRelative_SoftwareVsFinanceUser(t *testing.T) {
	// User A: sells into B2B SaaS / software cos (Scout-like).
	userA := saasICP()
	userA.Industries = []string{"B2B SaaS", "Software", "Technology"}
	userA.CompanySizes = []string{"SMB", "Mid Market", "Enterprise"}
	userA.Competitors = []string{"Apollo.io", "LeadIQ", "SalesLoft", "Outreach"}

	// User B: product helps financial / lending companies (vertical buyer ICP).
	userB := saasICP()
	userB.Industries = []string{"Financial Services", "Banking"}
	userB.CompanySizes = []string{"SMB", "Mid Market", "Enterprise"}
	userB.Competitors = nil
	userB.NeedTriggers = []string{"financing", "capital", "lending", "credit", "equipment", "financial"}

	lender := leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "Luisa", Title: "Direct Sales Manager",
		CompanyName: "Ascentium Capital", JobChangeDate: recentStart(),
		CompanyIndustry: "Financial Services", CompanyEmployeeCount: 200, CompanyHQCountry: "United States",
		CompanyDescription: "Equipment financing and capital solutions for businesses",
	}
	saasCo := leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "Gab", Title: "Head of Sales",
		CompanyName: "Mixmax AI", JobChangeDate: recentStart(),
		CompanyIndustry: "Software Development", CompanyEmployeeCount: 120, CompanyHQCountry: "United States",
		CompanyDescription: "B2B SaaS sales engagement software platform",
	}
	hardware := leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "Drew", Title: "VP of Sales",
		CompanyName: "Zonar Systems", JobChangeDate: recentStart(),
		CompanyIndustry: "Transportation", CompanyEmployeeCount: 300, CompanyHQCountry: "United States",
		CompanyDescription: "Fleet hardware and vehicle tracking hardware for trucking",
	}
	competitor := leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "Sam", Title: "VP Sales",
		CompanyName: "Outreach", JobChangeDate: recentStart(),
		CompanyIndustry: "Software Development", CompanyEmployeeCount: 500, CompanyHQCountry: "United States",
		CompanyDescription: "B2B SaaS sales engagement platform",
	}

	// SaaS-user: lender + hardware out; SaaS in; competitor out.
	if leads.QualifyLead(userA, lender).Qualified {
		t.Fatal("SaaS-user ICP must reject pure capital lender")
	}
	if leads.QualifyLead(userA, hardware).Qualified {
		t.Fatal("SaaS-user ICP must reject hardware OEM")
	}
	if !leads.QualifyLead(userA, saasCo).Qualified {
		t.Fatal("SaaS-user ICP must accept SaaS product co")
	}
	if leads.QualifyLead(userA, competitor).Qualified {
		t.Fatal("competitor must be rejected")
	}

	// Finance-user: same lender is a FIT (they sell into financial companies).
	if !leads.QualifyLead(userB, lender).Qualified {
		t.Fatalf("finance-user ICP must accept lender customer: %s", leads.QualifyLead(userB, lender).Label)
	}
	// Hardware still out unless ICP lists manufacturing/hardware.
	if leads.QualifyLead(userB, hardware).Qualified {
		t.Fatal("finance-user ICP should not accept hardware without hardware in ICP")
	}
}

// Name-only software ICP: generic "Systems" brand without tech markers fails soft B2B marker.
func TestIndustryMatch_NameOnly_RejectsNonSoftwareLookingNames(t *testing.T) {
	icp := saasICP()
	icp.Industries = []string{"B2B SaaS", "Software", "Technology"}
	icp.CompanySizes = []string{"SMB", "Mid Market", "Enterprise"}

	// No description — name-level capital block for software ICP.
	dec := leads.QualifyLead(icp, leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "Ray", Title: "VP Sales",
		CompanyName: "TrustBridge Capital", JobChangeDate: recentStart(),
		CompanyHQCountry: "United States",
	})
	if dec.Qualified {
		t.Fatalf("name-only capital firm must fail software ICP: %s", dec.Label)
	}

	// Sales partner / training title noise.
	dec2 := leads.QualifyLead(icp, leads.PersonLead{
		SignalKind: signalstore.KindICPMatch, Name: "Mandy",
		Title:           "Founder | LinkedIn & Sales Navigator Training",
		CompanyName:     "Luminetics",
		CompanyIndustry: "Professional Services", CompanyEmployeeCount: 20, CompanyHQCountry: "United States",
		CompanyDescription: "LinkedIn training and sales navigator coaching for teams",
	})
	if dec2.Qualified {
		t.Fatalf("sales training business must fail: %s", dec2.Label)
	}

	// Finance-buyer ICP still accepts name-only capital-style company with FS industry.
	fin := saasICP()
	fin.Industries = []string{"Financial Services", "Banking"}
	fin.CompanySizes = []string{"SMB", "Mid Market", "Enterprise"}
	fin.NeedTriggers = []string{"financing", "capital", "lending", "credit", "equipment", "financial"}
	dec3 := leads.QualifyLead(fin, leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "Luisa", Title: "Direct Sales Manager",
		CompanyName: "Ascentium Capital", JobChangeDate: recentStart(),
		CompanyIndustry: "Financial Services", CompanyEmployeeCount: 200, CompanyHQCountry: "United States",
		CompanyDescription: "Equipment financing for mid-market businesses",
	})
	if !dec3.Qualified {
		t.Fatalf("finance ICP must still accept capital firm: %s", dec3.Label)
	}
}

// Mixed ICP (SaaS + Financial Services): fintech SaaS OK; pure capital ops not.
func TestIndustryMatch_MixedICP_FintechYesCapitalNo(t *testing.T) {
	icp := saasICP()
	icp.Industries = []string{"B2B SaaS", "Financial Services", "Technology"}
	icp.CompanySizes = []string{"SMB", "Mid Market", "Enterprise"}

	fintech := leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "Ada", Title: "Head of Sales",
		CompanyName: "Onyx IQ", JobChangeDate: recentStart(),
		CompanyIndustry: "Software Development", CompanyEmployeeCount: 80, CompanyHQCountry: "United States",
		CompanyDescription: "Fintech SaaS platform for alternative lending teams",
	}
	capital := leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "Ray", Title: "VP BD",
		CompanyName: "TrustBridge Capital", JobChangeDate: recentStart(),
		CompanyIndustry: "Financial Services", CompanyEmployeeCount: 80, CompanyHQCountry: "United States",
		CompanyDescription: "Private credit fund and capital markets",
	}
	if !leads.QualifyLead(icp, fintech).Qualified {
		t.Fatalf("mixed ICP should accept fintech SaaS: %s", leads.QualifyLead(icp, fintech).Label)
	}
	if leads.QualifyLead(icp, capital).Qualified {
		t.Fatal("mixed ICP should reject pure capital operator")
	}
}

// Sector keyword overlap is not enough: FS + "technology-driven" marketing
// without software product language must fail (no LLM — rule-based).
func TestIndustryMatch_SectorKeywordsAloneNotEnough(t *testing.T) {
	icp := saasICP()
	icp.Industries = []string{"Financial Services", "Technology", "B2B SaaS"}
	icp.CompanySizes = []string{"SMB", "Mid Market", "Enterprise"}

	// Same industry tags as ICP, but not someone you sell software TO.
	dec := leads.QualifyLead(icp, leads.PersonLead{
		SignalKind:           signalstore.KindJobChange,
		Name:                 "Andrew",
		Title:                "VP Sales",
		CompanyName:          "Concord",
		JobChangeDate:        recentStart(),
		CompanyIndustry:      "Financial Services",
		CompanyEmployeeCount: 200,
		CompanyHQCountry:     "United States",
		CompanyDescription:   "Technology-driven credit administration for lenders. Financial services expertise.",
	})
	if dec.Qualified {
		t.Fatalf("sector keyword-only operator should fail: %s", dec.Label)
	}

	// Real buyer / product co in same sector.
	dec2 := leads.QualifyLead(icp, leads.PersonLead{
		SignalKind:           signalstore.KindJobChange,
		Name:                 "Blair",
		Title:                "VP Sales",
		CompanyName:          "PayStack SaaS",
		JobChangeDate:        recentStart(),
		CompanyIndustry:      "Financial Services",
		CompanyEmployeeCount: 80,
		CompanyHQCountry:     "United States",
		CompanyDescription:   "B2B SaaS payments software platform for fintech teams",
	})
	if !dec2.Qualified {
		t.Fatalf("FS software product co should pass: %s", dec2.Label)
	}

	// Staffing tagged as tech — keyword fit, wrong GTM.
	dec3 := leads.QualifyLead(icp, leads.PersonLead{
		SignalKind:           signalstore.KindJobChange,
		Name:                 "Vikas",
		Title:                "VP Sales",
		CompanyName:          "West Coast Consulting",
		JobChangeDate:        recentStart(),
		CompanyIndustry:      "Information Technology and Services",
		CompanyEmployeeCount: 100,
		CompanyHQCountry:     "United States",
		CompanyDescription:   "IT staffing and bench sales for technology contractors",
	})
	if dec3.Qualified {
		t.Fatalf("staffing/bench sales should fail: %s", dec3.Label)
	}
}

// Clay free search often returns name-only rows (no industry/description).
// Concord must not soft-pass when ICP includes Financial Services framing.
func TestIndustryMatch_NoEnrichment_RejectsConcordNameOnly(t *testing.T) {
	icp := saasICP()
	icp.Industries = []string{"B2B SaaS", "Financial Services", "Technology"}
	icp.CompanySizes = []string{"SMB", "Mid Market", "Enterprise"}

	dec := leads.QualifyLead(icp, leads.PersonLead{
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
	icp := leads.ICPCriteria{CompanySizes: []string{"SMB", "Mid Market"}}
	dec := leads.QualifyLead(icp, leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Acme SaaS", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 400,
	})
	// Need titles for person fit — set full saasICP fields except sizes
	icp = saasICP()
	icp.CompanySizes = []string{"SMB", "Mid Market"}
	saasAbout := "B2B SaaS platform for software teams"
	dec = leads.QualifyLead(icp, leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Acme SaaS", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 400, CompanyDescription: saasAbout,
	})
	if !dec.Qualified {
		t.Fatalf("400 should pass SMB+Mid 1-500: %s", dec.Label)
	}
	dec = leads.QualifyLead(icp, leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Acme SaaS", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 800, CompanyDescription: saasAbout,
	})
	if dec.Qualified {
		t.Fatalf("800 must fail SMB+Mid max 500: %s", dec.Label)
	}

	// Mid only → 250–500
	icp.CompanySizes = []string{"Mid Market"}
	dec = leads.QualifyLead(icp, leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Acme SaaS", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 100, CompanyDescription: saasAbout,
	})
	if dec.Qualified {
		t.Fatalf("100 must fail Mid-only min 250: %s", dec.Label)
	}
	dec = leads.QualifyLead(icp, leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Acme SaaS", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 300, CompanyDescription: saasAbout,
	})
	if !dec.Qualified {
		t.Fatalf("300 should pass Mid-only 250-500: %s", dec.Label)
	}

	// Enterprise only → 500+, no upper
	icp.CompanySizes = []string{"Enterprise"}
	dec = leads.QualifyLead(icp, leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Mega Corp", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 12000, CompanyDescription: saasAbout,
	})
	if !dec.Qualified {
		t.Fatalf("12k should pass Enterprise 500+: %s", dec.Label)
	}
	dec = leads.QualifyLead(icp, leads.PersonLead{
		SignalKind: signalstore.KindJobChange, Name: "A", Title: "VP Sales",
		CompanyName: "Tiny Co", JobChangeDate: recentStart(),
		CompanyIndustry: "SaaS", CompanyHQCountry: "United States",
		CompanyEmployeeCount: 100, CompanyDescription: saasAbout,
	})
	if dec.Qualified {
		t.Fatalf("100 must fail Enterprise min 500: %s", dec.Label)
	}
}

func TestSizeMatch_BlocksWellKnownEnterpriseWithoutHeadcount(t *testing.T) {
	icp := saasICP() // SMB + Mid Market
	// No CompanyEmployeeCount — free Clay path.
	dec := leads.QualifyLead(icp, leads.PersonLead{
		SignalKind:       signalstore.KindJobChange,
		Name:             "Josh",
		Title:            "Director, Enterprise Sales",
		CompanyName:      "New Relic",
		JobChangeDate:    recentStart(),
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
	dec2 := leads.QualifyLead(icp, leads.PersonLead{
		SignalKind:         signalstore.KindJobChange,
		Name:               "Ada",
		Title:              "VP Sales",
		CompanyName:        "Northstar Analytics",
		JobChangeDate:      recentStart(),
		CompanyIndustry:    "SaaS",
		CompanyHQCountry:   "United States",
		CompanyDescription: "B2B SaaS analytics platform for revenue teams",
	})
	if !dec2.Qualified {
		t.Fatalf("unknown SMB/mid brand should still qualify: %s", dec2.Label)
	}
}

func TestSizeMatch_HardFailWhenCountOutsideBand(t *testing.T) {
	icp := saasICP()
	dec := leads.QualifyLead(icp, leads.PersonLead{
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
	dec := leads.QualifyLead(icp, leads.PersonLead{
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

// Title match alone must not qualify when need_triggers reject the company about
// (IN2PETA-style: "AI founder" at a slide tool is not a GPU buyer).
func TestNeedTrigger_RejectsTitleOnlyWrongBusiness(t *testing.T) {
	icp := leads.ICPCriteria{
		Industries:       []string{"SaaS", "Artificial Intelligence", "Software"},
		CompanySizes:     []string{"SMB", "Mid Market", "Startup"},
		Regions:          []string{"United States", "United Kingdom", "India"},
		Competitors:      []string{"PrimaLabs", "Chaitanya"},
		NeedTriggers:     []string{"trains or fine-tunes models in-house", "runs self-hosted GPU inference"},
		EndMarkets:       []string{"AI companies that train or host their own models"},
		TargetTitles:     []string{"Founder", "CEO", "CTO"},
		JobChangeMaxDays: 150,
	}
	start := recentStart()

	// Folio-like: AI founder title, but slide tool — no GPU need.
	folio := leads.PersonLead{
		SignalKind:         signalstore.KindJobChange,
		Name:               "Alex Founder",
		Title:              "Founder & CEO",
		CompanyName:        "Folio",
		JobChangeDate:      start,
		CompanyIndustry:    "Software",
		CompanyHQCountry:   "United States",
		CompanyDescription: "AI-powered slide deck and presentation tool for founders and teams",
	}
	if d := leads.QualifyLead(icp, folio); d.Qualified {
		t.Fatalf("slide tool must not qualify as GPU buyer: %s", d.Label)
	}

	// Shunya-like: trains models — should pass.
	shunya := leads.PersonLead{
		SignalKind:         signalstore.KindJobChange,
		Name:               "Sam Train",
		Title:              "Founder",
		CompanyName:        "Shunya Labs",
		JobChangeDate:      start,
		CompanyIndustry:    "Artificial Intelligence",
		CompanyHQCountry:   "United States",
		CompanyDescription: "We train and fine-tune foundation models and host GPU inference for enterprises",
	}
	if d := leads.QualifyLead(icp, shunya); !d.Qualified {
		t.Fatalf("model-training co should qualify: %s", d.Label)
	}

	// Competitor brand — never a lead.
	comp := leads.PersonLead{
		SignalKind:         signalstore.KindJobChange,
		Name:               "Rival Founder",
		Title:              "Founder",
		CompanyName:        "PrimaLabs",
		JobChangeDate:      start,
		CompanyIndustry:    "Artificial Intelligence",
		CompanyHQCountry:   "United States",
		CompanyDescription: "Lower inference cost for teams that train models on GPUs",
	}
	if d := leads.QualifyLead(icp, comp); d.Qualified {
		t.Fatalf("competitor must not qualify: %s", d.Label)
	}
}

// Fail-closed: empty About must NOT soft-pass when need_triggers are configured.
func TestNeedTrigger_EmptyAbout_FailClosed(t *testing.T) {
	icp := leads.ICPCriteria{
		Industries:       []string{"SaaS"},
		CompanySizes:     []string{"SMB", "Mid Market"},
		Regions:          []string{"United States"},
		NeedTriggers:     []string{"usage-based pricing", "consumption billing"},
		TargetTitles:     []string{"CFO", "VP Finance"},
		JobChangeMaxDays: 150,
	}
	lead := leads.PersonLead{
		SignalKind:       signalstore.KindJobChange,
		Name:             "Bill CFO",
		Title:            "Chief Financial Officer",
		CompanyName:      "Harness",
		JobChangeDate:    recentStart(),
		CompanyIndustry:  "Software",
		CompanyHQCountry: "United States",
		// no CompanyDescription
	}
	d := leads.QualifyLead(icp, lead)
	if d.Qualified {
		t.Fatalf("empty About must not auto-qualify with need_triggers set: %s", d.Label)
	}
	if !d.NeedTriggerMatch.Skip && d.NeedTriggerMatch.OK {
		t.Fatalf("expected need-trigger skip/fail, got %+v", d.NeedTriggerMatch)
	}
}

// Fail-closed: empty need_triggers on ICP must not silently pass.
func TestNeedTrigger_EmptyConfig_FailClosed(t *testing.T) {
	icp := leads.ICPCriteria{
		Industries:       []string{"SaaS"},
		Regions:          []string{"United States"},
		TargetTitles:     []string{"CFO"},
		JobChangeMaxDays: 150,
		// NeedTriggers empty
	}
	lead := leads.PersonLead{
		SignalKind:         signalstore.KindJobChange,
		Name:               "A",
		Title:              "CFO",
		CompanyName:        "Acme",
		JobChangeDate:      recentStart(),
		CompanyIndustry:    "Software",
		CompanyHQCountry:   "United States",
		CompanyDescription: "B2B SaaS for teams",
	}
	d := leads.QualifyLead(icp, lead)
	if d.Qualified {
		t.Fatalf("empty need_triggers must not auto-qualify: %s", d.Label)
	}
}

func TestNeedTrigger_BillingRejectsDevOps(t *testing.T) {
	icp := leads.ICPCriteria{
		Industries:       []string{"SaaS", "Software"},
		CompanySizes:     []string{"SMB", "Mid Market", "Enterprise"},
		Regions:          []string{"United States"},
		NeedTriggers:     []string{"usage-based pricing", "consumption-based billing", "quote-to-cash"},
		TargetTitles:     []string{"CFO", "VP Finance"},
		JobChangeMaxDays: 150,
	}
	harness := leads.PersonLead{
		SignalKind:         signalstore.KindJobChange,
		Name:               "Bill Koefoed",
		Title:              "Chief Financial Officer",
		CompanyName:        "Harness",
		JobChangeDate:      recentStart(),
		CompanyIndustry:    "Software",
		CompanyHQCountry:   "United States",
		CompanyDescription: "CI/CD and GitOps platform to fully automate multi-cloud delivery pipelines for software teams",
	}
	if d := leads.QualifyLead(icp, harness); d.Qualified {
		t.Fatalf("DevOps platform CFO must fail need_trigger: %s", d.Label)
	}
	billing := leads.PersonLead{
		SignalKind:         signalstore.KindJobChange,
		Name:               "Alex Billing",
		Title:              "VP of Finance",
		CompanyName:        "MeterCo",
		JobChangeDate:      recentStart(),
		CompanyIndustry:    "Software",
		CompanyHQCountry:   "United States",
		CompanyDescription: "Usage-based pricing and consumption billing infrastructure for SaaS with quote-to-cash automation",
	}
	if d := leads.QualifyLead(icp, billing); !d.Qualified {
		t.Fatalf("usage-based billing SaaS should pass: %s", d.Label)
	}
}

// ICP generation seeds a placeholder need trigger when the model returns none.
// The gate ignores placeholders, so a caller that switches the gate on by raw
// list length turns on a fail-closed filter with nothing to match — dropping
// every lead for any user who never hand-edited their ICP.
func TestHasUsableNeedCriteria_RejectsPlaceholders(t *testing.T) {
	placeholder := leads.ICPCriteria{
		NeedTriggers: []string{"company work matches product value prop (edit: add concrete need trigger)"},
		EndMarkets:   []string{"companies that would actually buy this product (edit: name end market)"},
	}
	if leads.HasUsableNeedCriteria(placeholder) {
		t.Error("placeholders reported as usable; the gate would drop 100% of leads")
	}

	real := leads.ICPCriteria{NeedTriggers: []string{"trains models in-house"}}
	if !leads.HasUsableNeedCriteria(real) {
		t.Error("a real need trigger must count as usable")
	}

	endMarketOnly := leads.ICPCriteria{EndMarkets: []string{"AI labs training foundation models"}}
	if !leads.HasUsableNeedCriteria(endMarketOnly) {
		t.Error("an end market alone must count as usable")
	}

	if leads.HasUsableNeedCriteria(leads.ICPCriteria{}) {
		t.Error("empty criteria must not be usable")
	}
}
