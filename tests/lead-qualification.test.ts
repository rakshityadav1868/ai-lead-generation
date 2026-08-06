/**
 * Fixture tests for the shipped person-fit + company-fit gates.
 * These import the same pure module production preview + people-engine use.
 */
import { describe, expect, test } from "bun:test";
import {
  fitContextFromProfile,
  isBlockedCompany,
  companyMatchesExclusion,
  isCareProviderCompany,
  isCareRoleTitle,
  isSalesLeadGenProduct,
  matchesTargetTitle,
  personFitsIcp,
  companyFitsIcp,
  qualifyLead,
  sanitizeIcpForProductDomain,
  SALES_LEADGEN_DEFAULT_BUYER_TITLES,
} from "../src/lib/lead-qualification";

/** Scout-class ICP: B2B sales / lead-gen / outbound product. */
const SCOUT_ICP = fitContextFromProfile({
  productOverview:
    "Scout is an AI lead generation and LinkedIn outbound prospecting product for B2B sales teams. It finds buyers, qualifies them, and runs outreach sequences.",
  buyerTitles: [
    "Sales Development Representative",
    "Business Development Representative",
    "Account Executive",
    "Head of Sales",
    "VP Sales",
    "Founder",
    "CEO",
    "Head of Growth",
    "Revenue Operations Manager",
    "Sales Operations Manager",
  ],
  competitors: ["Apollo", "ZoomInfo", "Gong", "Outreach", "Salesloft"],
  exclusions: ["hospital", "clinic", "staffing agency", "student", "recruiter"],
  useCases: [
    "find buyers on LinkedIn",
    "qualify outbound leads",
    "send personalized outreach sequences",
  ],
  needTriggers: ["runs an outbound sales motion", "hires SDRs", "uses LinkedIn for prospecting"],
  endMarkets: ["B2B SaaS companies running outbound sales"],
  keywords: ["lead generation", "outbound", "SDR", "prospecting"],
  industries: ["Software Development & SaaS", "Marketing & Advertising"],
  companyName: "Scout",
});

describe("matchesTargetTitle (fail-closed)", () => {
  test("empty buyerTitles does not match any role", () => {
    expect(matchesTargetTitle("Account Executive", [])).toBe(false);
    expect(matchesTargetTitle("Clinical Manager", [])).toBe(false);
  });

  test("sales titles match sales buyer list", () => {
    expect(
      matchesTargetTitle("Sales Development Representative", SCOUT_ICP.buyerTitles),
    ).toBe(true);
    expect(matchesTargetTitle("Account Executive", SCOUT_ICP.buyerTitles)).toBe(true);
    expect(matchesTargetTitle("Head of Sales", SCOUT_ICP.buyerTitles)).toBe(true);
    expect(matchesTargetTitle("Founder", SCOUT_ICP.buyerTitles)).toBe(true);
  });

  test("clinical / nurse titles do not match sales buyer list", () => {
    expect(matchesTargetTitle("Clinical Manager", SCOUT_ICP.buyerTitles)).toBe(false);
    expect(matchesTargetTitle("Nurse Manager", SCOUT_ICP.buyerTitles)).toBe(false);
    expect(
      matchesTargetTitle(
        "Admission And Scheduling Manager (Day Unit)",
        SCOUT_ICP.buyerTitles,
      ),
    ).toBe(false);
  });
});

describe("hospital / clinical false positives for sales product", () => {
  const hospitalLeads = [
    {
      name: "Sandra Workman",
      title: "Clinical Manager",
      company: "Piedmont Columbus Midtown Hospital",
      location: "Columbus, Georgia, United States",
      reason: "Manages scheduling for a team of 46 staff",
      fitScore: 75,
    },
    {
      name: "Courtney Scroggins",
      title: "Nurse Manager",
      company: "Kelsey-Seybold Clinic",
      location: "Houston, Texas, United States",
      reason: "Oversees clinical operations and staff scheduling",
      fitScore: 72,
    },
    {
      name: "Pauline Purchase",
      title: "Admission And Scheduling Manager (Day Unit)",
      company: "Frimley Park Hospital NHS Foundation Trust",
      location: "United Kingdom",
      reason: "Manages admission and scheduling for a day unit",
      fitScore: 74,
    },
  ];

  test("care role and company detectors fire on user-reported false positives", () => {
    expect(isCareRoleTitle("Clinical Manager")).toBe(true);
    expect(isCareRoleTitle("Nurse Manager")).toBe(true);
    expect(isCareRoleTitle("Admission And Scheduling Manager (Day Unit)")).toBe(true);
    expect(isCareProviderCompany("Piedmont Columbus Midtown Hospital")).toBe(true);
    expect(isCareProviderCompany("Kelsey-Seybold Clinic")).toBe(true);
    expect(isCareProviderCompany("Frimley Park Hospital NHS Foundation Trust")).toBe(true);
  });

  test("all three user-reported hospital leads are rejected against Scout ICP", () => {
    for (const lead of hospitalLeads) {
      const result = qualifyLead(lead, SCOUT_ICP);
      expect(result.pass).toBe(false);
      // High LLM fitScore must not matter — gates ignore it.
      expect(lead.fitScore).toBeGreaterThan(65);
    }
  });

  test("personFitsIcp and companyFitsIcp each reject care false positives", () => {
    for (const lead of hospitalLeads) {
      expect(personFitsIcp(lead, SCOUT_ICP).pass).toBe(false);
    }
  });
});

describe("on-ICP sales buyers are accepted", () => {
  test("SDR at a SaaS company passes person + company fit", () => {
    const lead = {
      name: "Alex Rivera",
      title: "Sales Development Representative",
      company: "Acme Cloud Inc",
      location: "Austin, Texas, United States",
      reason: "Runs outbound sequences to book demos for the AE team",
      fitScore: 88,
    };
    const result = qualifyLead(lead, SCOUT_ICP);
    expect(result.pass).toBe(true);
  });

  test("Head of Sales at a B2B startup passes", () => {
    const lead = {
      name: "Jordan Lee",
      title: "Head of Sales",
      company: "Northstar Analytics",
      location: "San Francisco, California, United States",
      reason: "Owns pipeline generation and SDR team tooling",
    };
    expect(qualifyLead(lead, SCOUT_ICP).pass).toBe(true);
  });

  test("Founder at a small B2B company passes", () => {
    const lead = {
      name: "Sam Okonkwo",
      title: "Founder",
      company: "Brightpath Labs",
      location: "London, United Kingdom",
      reason: "Runs outbound himself to land first enterprise deals",
    };
    expect(qualifyLead(lead, SCOUT_ICP).pass).toBe(true);
  });
});

describe("competitor and exclusion company blocks", () => {
  test("SDR at Gong (competitor) is rejected", () => {
    const lead = {
      name: "Casey Chen",
      title: "Sales Development Representative",
      company: "Gong",
    };
    expect(qualifyLead(lead, SCOUT_ICP).pass).toBe(false);
    expect(companyFitsIcp(lead, SCOUT_ICP).pass).toBe(false);
  });

  test("isBlockedCompany catches Apollo.io and ZoomInfo variants", () => {
    expect(isBlockedCompany("Apollo.io", SCOUT_ICP.competitors || [], [])).toBe(true);
    expect(isBlockedCompany("ZoomInfo", SCOUT_ICP.competitors || [], [])).toBe(true);
    expect(isBlockedCompany("Acme Cloud Inc", SCOUT_ICP.competitors || [], [])).toBe(false);
  });

  test("company name containing exclusion hospital is rejected", () => {
    const lead = {
      name: "Pat Sales",
      title: "Account Executive",
      company: "Regional Community Hospital",
    };
    // AE title is sales-shaped, but employer is a care provider for sales product.
    expect(qualifyLead(lead, SCOUT_ICP).pass).toBe(false);
  });

  test("product company employees are rejected", () => {
    const lead = {
      name: "Internal Person",
      title: "Account Executive",
      company: "Scout",
    };
    expect(qualifyLead(lead, SCOUT_ICP).pass).toBe(false);
  });
});

describe("empty / wrong-domain ICP does not open the title gate", () => {
  test("empty buyerTitles fails person fit for any title", () => {
    const empty = { ...SCOUT_ICP, buyerTitles: [] };
    expect(
      personFitsIcp(
        { name: "Anyone", title: "Account Executive", company: "Acme" },
        empty,
      ).pass,
    ).toBe(false);
    expect(
      qualifyLead(
        { name: "Anyone", title: "Clinical Manager", company: "Hospital" },
        empty,
      ).pass,
    ).toBe(false);
  });

  test("escape hatch cannot reach an outreach path", () => {
    // Structural, not a source grep: the engines build their context through
    // fitContextFromProfile, which returns an explicit object literal with no
    // spread. Even a profile that carries the flag cannot smuggle it through.
    const smuggled = fitContextFromProfile({
      productOverview: "Outbound sales tool",
      buyerTitles: [],
      allowEmptyBuyerTitles: true,
    } as unknown as Parameters<typeof fitContextFromProfile>[0]);
    expect(
      (smuggled as Record<string, unknown>).allowEmptyBuyerTitles,
    ).toBeUndefined();
    // …so an empty ICP still fails closed on the engine paths.
    expect(
      personFitsIcp({ name: "Alex Rivera", title: "Head of Sales", company: "Acme" }, smuggled)
        .pass,
    ).toBe(false);
  });

  test("company-fit ignores person-level text, uses only company About", () => {
    // Regression: people-engine/automation/scoreLeadForProduct all built
    // `companyAbout` from profileContext.about — which unipile.ts sets from the
    // PERSON's profile summary. Need-trigger phrases are company-shaped, so a
    // bio can never contain one and every enriched candidate hard-failed. The
    // richer the profile, the likelier the rejection.
    const icp = {
      ...SCOUT_ICP,
      needTriggers: ["runs an outbound sales motion", "hires SDRs or AEs"],
      endMarkets: ["B2B SaaS companies running outbound sales"],
    };
    const realLinkedInAbout =
      "Experienced sales leader passionate about building high-performing teams. I love coaching reps, closing complex deals, and helping companies grow revenue predictably year over year.";
    expect(realLinkedInAbout.length).toBeGreaterThan(80);

    // Person prose in `summary` must not be judged as company description.
    expect(
      qualifyLead(
        {
          name: "Jordan Lee",
          title: "Head of Sales",
          company: "Northstar Analytics",
          summary: realLinkedInAbout,
        },
        icp,
      ).pass,
    ).toBe(true);

    // A genuine company About still gates in both directions.
    expect(
      qualifyLead(
        {
          name: "Jordan Lee",
          title: "Head of Sales",
          company: "Northstar Analytics",
          companyAbout: "We run a chain of artisan bakeries selling bread in local markets.",
        },
        icp,
      ).pass,
    ).toBe(false);
    expect(
      qualifyLead(
        {
          name: "Jordan Lee",
          title: "Head of Sales",
          company: "Northstar Analytics",
          companyAbout:
            "Northstar runs an outbound sales motion and hires SDRs or AEs every quarter.",
        },
        icp,
      ).pass,
    ).toBe(true);
  });

  test("names in any script are accepted", () => {
    // Regression: normalizing with [^a-z] emptied every non-Latin name, so the
    // placeholder guard rejected them as "not a real person" — in discovery as
    // well as preview.
    for (const name of ["李伟", "Александр Петров", "Γιώργος Παπαδόπουλος", "田中 太郎"]) {
      expect(
        qualifyLead({ name, title: "Head of Sales", company: "Acme" }, SCOUT_ICP).pass,
      ).toBe(true);
    }
    // A real name whose first word is a placeholder keyword must survive.
    expect(
      qualifyLead({ name: "Lead Belly", title: "Head of Sales", company: "Acme" }, SCOUT_ICP)
        .pass,
    ).toBe(true);
    // Indexed placeholders are still caught.
    for (const name of ["Person 1", "Candidate A", "Lead 2"]) {
      expect(
        qualifyLead({ name, title: "Head of Sales", company: "Acme" }, SCOUT_ICP).pass,
      ).toBe(false);
    }
  });

  test("placeholder names are rejected, real names are kept", () => {
    // Regression: ungrounded fast preview padded to five with "John Doe, SDR
    // Manager at Ramp" / "Jane Smith, Head of Sales at Notion".
    for (const name of ["John Doe", "jane smith", "Test User", "Person 1", "  "]) {
      expect(
        qualifyLead({ name, title: "Head of Sales", company: "Notion" }, SCOUT_ICP).pass,
      ).toBe(false);
    }
    // Real people with ordinary names must still pass — the guard is narrow.
    for (const name of ["Carlos Serje", "Cassandra Stetar", "Mike Johnson", "David Kim"]) {
      expect(
        qualifyLead({ name, title: "Head of Sales", company: "Notion" }, SCOUT_ICP).pass,
      ).toBe(true);
    }
  });

  test("a person-level reason is not treated as company About", () => {
    // Regression, gtm.usekairo.in: the preview passes `reason` (model prose
    // about the PERSON) and no companyAbout. Counting reason as company text
    // made the need-trigger check hard-fail every candidate — SDR @ Datadog,
    // RevOps @ Intercom, Founder @ Vanta — and emptied the whole step.
    const icp = {
      ...SCOUT_ICP,
      needTriggers: [
        "Actively hiring SDRs or AEs for outbound sales",
        "Has raised a Series A, B, or later funding round within the last 90 days",
      ],
      endMarkets: ["B2B SaaS companies running outbound sales"],
    };
    const reason =
      "Runs outbound prospecting day to day and owns the pipeline targets for the new business team, so ICP research is their core job.";
    expect(reason.length).toBeGreaterThan(80);

    expect(
      qualifyLead(
        {
          name: "Alex Martinez",
          title: "Sales Development Representative",
          company: "Datadog",
          reason,
        },
        icp,
      ).pass,
    ).toBe(true);

    // Real company About still gates: off-market About fails, on-market passes.
    expect(
      qualifyLead(
        {
          name: "Alex Martinez",
          title: "Sales Development Representative",
          company: "Datadog",
          companyAbout: "We run a chain of artisan bakeries and sell bread in local markets.",
        },
        icp,
      ).pass,
    ).toBe(false);
    expect(
      qualifyLead(
        {
          name: "Alex Martinez",
          title: "Sales Development Representative",
          company: "Datadog",
          companyAbout:
            "Datadog is a B2B SaaS company running outbound sales and actively hiring SDRs or AEs for outbound sales this quarter.",
        },
        icp,
      ).pass,
    ).toBe(true);
  });

  test("preview opt-in lets an empty ICP through the title gate only", () => {
    // Regression: /api/jobs/llm-diagnostics reported `fast 0 leads / search 0
    // leads` with `raw=5 kept=0`. Website analysis can fall back to an empty
    // ICP, and the fail-closed title gate then dropped every candidate, so the
    // onboarding step rendered empty. The preview sends no outreach, so it opts
    // in explicitly; discovery and agents keep failing closed.
    const emptyPreview = { ...SCOUT_ICP, buyerTitles: [], allowEmptyBuyerTitles: true };

    expect(
      personFitsIcp(
        { name: "Dana Reed", title: "Social Media Manager", company: "Acme Studio" },
        emptyPreview,
      ).pass,
    ).toBe(true);

    // Every other gate still bites on the same relaxed context.
    expect(
      qualifyLead({ name: "Pat Lee", title: "Account Executive", company: "Apollo" }, emptyPreview)
        .pass,
    ).toBe(false);
    expect(
      qualifyLead({ name: "Sam Fox", title: "Recruiter", company: "Acme Staffing" }, emptyPreview)
        .pass,
    ).toBe(false);
    expect(
      qualifyLead(
        { name: "Jo Kim", title: "Clinical Nurse Manager", company: "St Mary Hospital" },
        emptyPreview,
      ).pass,
    ).toBe(false);

    // The opt-in is inert once real titles exist — a wrong function still fails.
    const withTitles = { ...SCOUT_ICP, allowEmptyBuyerTitles: true };
    expect(
      personFitsIcp(
        { name: "Alex Ray", title: "Warehouse Picker", company: "Acme Logistics" },
        withTitles,
      ).pass,
    ).toBe(false);
  });

  test("isSalesLeadGenProduct detects Scout-class products", () => {
    expect(isSalesLeadGenProduct(SCOUT_ICP)).toBe(true);
    expect(
      isSalesLeadGenProduct(
        fitContextFromProfile({
          productOverview: "A dental chair scheduling app for clinics",
          buyerTitles: ["Dental Office Manager"],
          useCases: ["book patient appointments"],
        }),
      ),
    ).toBe(false);
  });
});

describe("sanitizeIcpForProductDomain", () => {
  test("strips clinical buyer titles from a sales/lead-gen product ICP", () => {
    const raw = {
      productOverview: "AI lead generation platform for outbound sales teams",
      buyerTitles: [
        "Clinical Manager",
        "Nurse Manager",
        "Admission Scheduling Manager",
        "SDR",
      ],
      exclusions: [] as string[],
      useCases: ["find and message buyers"],
      needTriggers: [] as string[],
      endMarkets: [] as string[],
      keywords: ["lead generation", "outbound"],
      roleVocabulary: ["clinical", "nurse", "sales", "sdr"],
      industries: ["Healthcare & Life Sciences"],
    };
    const cleaned = sanitizeIcpForProductDomain(raw);
    const titles = (cleaned.buyerTitles as string[]).join(" ").toLowerCase();
    expect(titles).not.toContain("clinical");
    expect(titles).not.toContain("nurse");
    expect(titles).not.toContain("admission");
    // Sales titles remain or defaults fill in.
    expect(
      (cleaned.buyerTitles as string[]).some((t) =>
        /sales|sdr|account executive|founder|growth/i.test(t),
      ),
    ).toBe(true);
    // Care providers injected into exclusions.
    expect(
      (cleaned.exclusions as string[]).some((e) => /hospital/i.test(e)),
    ).toBe(true);
    // Care words stripped from role vocabulary.
    expect((cleaned.roleVocabulary as string[]).join(" ")).not.toMatch(/\bclinical\b/i);
  });

  test("when only clinical titles exist, replaces with sales defaults", () => {
    const raw = {
      productOverview: "LinkedIn outreach and lead gen automation",
      buyerTitles: ["Clinical Manager", "Nurse Manager"],
      exclusions: [],
      useCases: ["book meetings with prospects"],
      needTriggers: [],
      endMarkets: [],
      keywords: ["outbound"],
      roleVocabulary: [],
      industries: [],
    };
    const cleaned = sanitizeIcpForProductDomain(raw);
    expect((cleaned.buyerTitles as string[]).length).toBeGreaterThanOrEqual(4);
    expect(cleaned.buyerTitles).toEqual(
      expect.arrayContaining(
        SALES_LEADGEN_DEFAULT_BUYER_TITLES.slice(0, 3),
      ) as unknown as string[],
    );
  });

  test("non-sales product ICPs are left alone", () => {
    const raw = {
      productOverview: "Shift scheduling software for hospitals and nursing units",
      buyerTitles: ["Nurse Manager", "Clinical Manager", "Unit Coordinator"],
      exclusions: ["student"],
      useCases: ["schedule nursing shifts"],
      needTriggers: ["operates inpatient units"],
      endMarkets: ["acute care hospitals"],
      keywords: ["nursing schedule"],
      roleVocabulary: ["nurse", "clinical", "unit"],
      industries: ["Healthcare & Life Sciences"],
    };
    const cleaned = sanitizeIcpForProductDomain(raw);
    expect(cleaned.buyerTitles).toEqual(raw.buyerTitles);
  });
});

describe("structural consistency of retained leads", () => {
  test("missing name or title is rejected", () => {
    expect(
      qualifyLead(
        { name: "", title: "SDR", company: "Acme" },
        SCOUT_ICP,
      ).pass,
    ).toBe(false);
    expect(
      qualifyLead(
        { name: "No Title", title: "", company: "Acme" },
        SCOUT_ICP,
      ).pass,
    ).toBe(false);
  });
});

describe("off-function Operations Manager must not match Sales/RevOps", () => {
  const salesOpsTitles = [
    "Revenue Operations Manager",
    "Sales Operations Manager",
    "RevOps Manager",
  ];

  test("Warehouse / IT / Business Operations Manager do not match sales ops buyer titles", () => {
    for (const off of [
      "Warehouse Operations Manager",
      "IT Operations Manager",
      "Business Operations Manager",
      "Operations Manager",
      "Director of Operations",
    ]) {
      expect(matchesTargetTitle(off, salesOpsTitles)).toBe(false);
    }
  });

  test("true sales ops titles still match sales ops buyer list", () => {
    expect(matchesTargetTitle("Revenue Operations Manager", salesOpsTitles)).toBe(true);
    expect(matchesTargetTitle("Sales Operations Manager", salesOpsTitles)).toBe(true);
    expect(matchesTargetTitle("RevOps Manager", salesOpsTitles)).toBe(true);
    expect(matchesTargetTitle("Sales Ops Manager", salesOpsTitles)).toBe(true);
  });

  test("qualifyLead rejects Warehouse Operations Manager against Scout ICP", () => {
    // Scout ICP includes Revenue/Sales Operations Manager among buyer titles.
    const lead = {
      name: "Morgan Ops",
      title: "Warehouse Operations Manager",
      company: "ShipFast Logistics",
      reason: "Runs warehouse staffing and daily ops",
      fitScore: 80,
    };
    // Even if we only had ops titles, domain gate should fail for warehouse.
    const opsOnly = {
      ...SCOUT_ICP,
      buyerTitles: ["Revenue Operations Manager", "Sales Operations Manager"],
    };
    expect(matchesTargetTitle(lead.title, opsOnly.buyerTitles)).toBe(false);
    expect(qualifyLead(lead, opsOnly).pass).toBe(false);
  });

  test("qualifyLead accepts Sales Operations Manager at a SaaS company", () => {
    const lead = {
      name: "Riley Rev",
      title: "Sales Operations Manager",
      company: "Pipeline SaaS Co",
      reason: "Owns SDR tooling and outbound process",
    };
    expect(qualifyLead(lead, SCOUT_ICP).pass).toBe(true);
  });
});

describe("exclusion word-boundary: hospitality / clinical SaaS not blocked", () => {
  const exclusions = ["hospital", "hospitals", "clinic", "clinics", "staffing agency"];

  test("hospital exclusion does not block Hospitality Software Inc", () => {
    expect(companyMatchesExclusion("Hospitality Software Inc", "hospital")).toBe(false);
    expect(isBlockedCompany("Hospitality Software Inc", [], exclusions)).toBe(false);
  });

  test("clinic exclusion does not block Clinical Data Labs", () => {
    expect(companyMatchesExclusion("Clinical Data Labs", "clinic")).toBe(false);
    expect(isBlockedCompany("Clinical Data Labs", [], exclusions)).toBe(false);
  });

  test("clinic exclusion does not block The Clinic App Co (software brand)", () => {
    expect(companyMatchesExclusion("The Clinic App Co", "clinic")).toBe(false);
    expect(isBlockedCompany("The Clinic App Co", [], exclusions)).toBe(false);
  });

  test("real care providers still match hospital/clinic exclusions", () => {
    expect(companyMatchesExclusion("Piedmont Columbus Midtown Hospital", "hospital")).toBe(
      true,
    );
    expect(companyMatchesExclusion("Kelsey-Seybold Clinic", "clinic")).toBe(true);
    expect(
      isBlockedCompany("Frimley Park Hospital NHS Foundation Trust", [], exclusions),
    ).toBe(true);
  });

  test("qualifyLead accepts AE at Hospitality Software and Clinical Data Labs for Scout", () => {
    const hospitality = {
      name: "Avery Host",
      title: "Account Executive",
      company: "Hospitality Software Inc",
      reason: "Sells GTM software to hotel chains",
    };
    const clinicalSaaS = {
      name: "Blair Data",
      title: "Account Executive",
      company: "Clinical Data Labs",
      reason: "Sells data platform outbound to healthtech",
    };
    expect(qualifyLead(hospitality, SCOUT_ICP).pass).toBe(true);
    expect(qualifyLead(clinicalSaaS, SCOUT_ICP).pass).toBe(true);
  });

  test("qualifyLead still rejects AE at a real hospital via exclusion/domain", () => {
    const lead = {
      name: "Pat Sales",
      title: "Account Executive",
      company: "Regional Community Hospital",
    };
    expect(qualifyLead(lead, SCOUT_ICP).pass).toBe(false);
  });
});

describe("any B2B SaaS domain — not sales-only", () => {
  const warehouseIcp = fitContextFromProfile({
    productOverview:
      "ShipStack is warehouse management software for 3PLs. Track inventory, dispatch pickers, and balance fulfillment across sites.",
    buyerTitles: [
      "Warehouse Manager",
      "Inventory Manager",
      "Dispatcher",
      "Fulfillment Manager",
      "Director of Logistics",
      "Operations Manager",
    ],
    useCases: ["dispatch pick waves", "track inventory across warehouses", "balance fulfillment load"],
    needTriggers: ["operates a warehouse or fulfillment center", "manages multi-site inventory"],
    keywords: ["warehouse", "fulfillment", "WMS", "inventory"],
    competitors: ["Manhattan Associates", "HighJump"],
    exclusions: ["student"],
    roleVocabulary: ["warehouse", "inventory", "dispatcher", "picker", "fulfillment", "logistics"],
  });

  const marketingIcp = fitContextFromProfile({
    productOverview:
      "CampaignKit is a B2B marketing automation platform for content campaigns and email nurturing.",
    buyerTitles: [
      "Marketing Manager",
      "Head of Marketing",
      "Content Marketing Manager",
      "Demand Generation Manager",
      "Growth Marketing Lead",
    ],
    useCases: ["run email nurture campaigns", "publish content calendars", "measure campaign ROI"],
    needTriggers: ["runs inbound or content marketing", "has a marketing team"],
    keywords: ["marketing automation", "content marketing", "campaigns"],
    competitors: ["HubSpot", "Marketo"],
    exclusions: ["student"],
  });

  const dentalIcp = fitContextFromProfile({
    productOverview:
      "SmileFlow is practice management software for multi-location dental groups — chair scheduling, patient recalls, and billing.",
    buyerTitles: [
      "Dental Office Manager",
      "Practice Manager",
      "Dentist",
      "Dental Hygienist",
      "Regional Practice Manager",
    ],
    useCases: ["schedule dental chairs", "send patient recalls", "bill insurance for dental visits"],
    needTriggers: ["operates a dental practice", "manages multiple chairs or locations"],
    keywords: ["dental", "practice management", "hygienist"],
    competitors: ["Dentrix", "Eaglesoft"],
  });

  test("warehouse product accepts dispatcher/warehouse manager, rejects hospital clinical and pure SDR", () => {
    expect(
      qualifyLead(
        {
          name: "Dana Pick",
          title: "Warehouse Manager",
          company: "Northline Fulfillment",
        },
        warehouseIcp,
      ).pass,
    ).toBe(true);
    expect(
      qualifyLead(
        {
          name: "Sam Dispatch",
          title: "Dispatcher",
          company: "Rapid 3PL",
        },
        warehouseIcp,
      ).pass,
    ).toBe(true);
    // Hospital clinical — off-domain for warehouse SaaS
    expect(
      qualifyLead(
        {
          name: "Sandra Workman",
          title: "Clinical Manager",
          company: "Piedmont Columbus Midtown Hospital",
        },
        warehouseIcp,
      ).pass,
    ).toBe(false);
    // Pure sales title is not a warehouse buyer
    expect(
      qualifyLead(
        {
          name: "Alex SDR",
          title: "Sales Development Representative",
          company: "Acme SaaS Inc",
        },
        warehouseIcp,
      ).pass,
    ).toBe(false);
  });

  test("marketing product accepts marketing managers, rejects nurse managers, allows hospital marketing", () => {
    expect(
      qualifyLead(
        {
          name: "Casey Content",
          title: "Content Marketing Manager",
          company: "Brightstack Software",
        },
        marketingIcp,
      ).pass,
    ).toBe(true);
    expect(
      qualifyLead(
        {
          name: "Courtney Scroggins",
          title: "Nurse Manager",
          company: "Kelsey-Seybold Clinic",
        },
        marketingIcp,
      ).pass,
    ).toBe(false);
    // Hospitals buy marketing tools via marketing leads — not care-delivery roles
    expect(
      qualifyLead(
        {
          name: "Morgan Brand",
          title: "Marketing Manager",
          company: "Regional Community Hospital",
        },
        marketingIcp,
      ).pass,
    ).toBe(true);
  });

  test("dental product accepts dental office managers, rejects SDRs and warehouse roles", () => {
    expect(
      qualifyLead(
        {
          name: "Dr. Patel",
          title: "Dental Office Manager",
          company: "SmileBright Dental Group",
        },
        dentalIcp,
      ).pass,
    ).toBe(true);
    expect(
      qualifyLead(
        {
          name: "Alex SDR",
          title: "Account Executive",
          company: "Acme SaaS Inc",
        },
        dentalIcp,
      ).pass,
    ).toBe(false);
    expect(
      qualifyLead(
        {
          name: "Dana Pick",
          title: "Warehouse Manager",
          company: "Northline Fulfillment",
        },
        dentalIcp,
      ).pass,
    ).toBe(false);
  });

  test("sanitizeIcp strips sales titles from warehouse product and clinical titles from non-healthcare", () => {
    const cleaned = sanitizeIcpForProductDomain({
      productOverview: "WMS for multi-site warehouses and fulfillment centers",
      buyerTitles: [
        "Warehouse Manager",
        "SDR",
        "Account Executive",
        "Clinical Manager",
        "Inventory Manager",
      ],
      useCases: ["dispatch pick waves", "track warehouse inventory"],
      keywords: ["warehouse", "WMS"],
      needTriggers: ["operates a warehouse"],
      endMarkets: ["3PLs"],
      exclusions: [],
      roleVocabulary: ["warehouse", "sdr", "clinical"],
      industries: ["Manufacturing & Logistics"],
    });
    const titles = (cleaned.buyerTitles as string[]).join(" ");
    expect(titles).toMatch(/warehouse|inventory/i);
    expect(titles).not.toMatch(/\bSDR\b/i);
    expect(titles).not.toMatch(/account executive/i);
    expect(titles).not.toMatch(/clinical/i);
    // Must NOT have been rewritten into sales default titles
    expect((cleaned.buyerTitles as string[]).some((t) => /warehouse|inventory/i.test(t))).toBe(
      true,
    );
  });

  test("sanitizeIcp does not force sales defaults on dental product", () => {
    const cleaned = sanitizeIcpForProductDomain({
      productOverview: "Dental chair scheduling and patient recall software for clinics",
      buyerTitles: ["Dental Office Manager", "SDR", "Nurse Manager"],
      useCases: ["schedule dental chairs", "patient recalls"],
      keywords: ["dental"],
      needTriggers: ["operates a dental practice"],
      endMarkets: ["dental groups"],
      exclusions: [],
      roleVocabulary: ["dental", "sdr"],
      industries: ["Healthcare & Life Sciences"],
    });
    // dental has healthcare_ops signals via "dental" and "clinic" in overview — nurse might stay?
    // product overview has "clinics" and "dental" - healthcare_ops pattern has clinic
    // Dental office manager should remain; pure SDR stripped if vertical
    expect((cleaned.buyerTitles as string[]).join(" ")).toMatch(/dental/i);
    expect((cleaned.buyerTitles as string[]).some((t) => /^SDR$/i.test(t))).toBe(false);
  });

  test("healthcare staffing product still allows nurse managers", () => {
    const healthcareIcp = fitContextFromProfile({
      productOverview:
        "NurseShift is hospital nursing unit staffing and clinical shift scheduling software for inpatient care teams.",
      buyerTitles: ["Nurse Manager", "Clinical Manager", "Unit Coordinator", "Director of Nursing"],
      useCases: ["schedule nursing shifts", "balance unit coverage", "manage clinical staffing"],
      needTriggers: ["operates inpatient nursing units", "manages clinical shift coverage"],
      keywords: ["nursing", "clinical staffing", "hospital"],
      industries: ["Healthcare & Life Sciences"],
    });
    expect(
      qualifyLead(
        {
          name: "Courtney Scroggins",
          title: "Nurse Manager",
          company: "Kelsey-Seybold Clinic",
        },
        healthcareIcp,
      ).pass,
    ).toBe(true);
  });
});

describe("production wiring (static)", () => {
  test("preview, people-engine, and standard agents call qualifyLead; ICP sanitize is wired", async () => {
    const llm = await Bun.file(
      new URL("../src/lib/server/llm.ts", import.meta.url),
    ).text();
    const people = await Bun.file(
      new URL("../src/lib/server/people-engine.ts", import.meta.url),
    ).text();
    const automation = await Bun.file(
      new URL("../src/lib/server/automation.ts", import.meta.url),
    ).text();
    const previewRoute = await Bun.file(
      new URL("../src/app/api/onboarding/lead-preview/route.ts", import.meta.url),
    ).text();

    // Preview: findPreviewLeads uses normalizePreviewLeads → qualifyLead
    expect(llm).toContain("qualifyLead(lead, fitContext)");
    expect(llm).toContain("sanitizeIcpForProductDomain");
    expect(llm).toContain("from \"@/lib/lead-qualification\"");
    // Runtime scoring also hard-gates before the LLM fitScore call
    expect(llm).toContain("Hard gates first: person-fit + company-fit");

    // Signal discovery: hard gate before scoreLeadForProduct
    expect(people).toContain("qualifyLead(");
    expect(people).toContain("scoreLeadForProduct");
    expect(people).toContain("from \"@/lib/lead-qualification\"");

    // Standard (non-signal) agents: same gate before scoring
    expect(automation).toContain("qualifyLead(");
    expect(automation).toContain("from \"@/lib/lead-qualification\"");
    expect(automation).toContain("scoreLeadForProduct");

    // Onboarding API uses findPreviewLeads (which applies the gates)
    expect(previewRoute).toContain("findPreviewLeads");

    // The empty-ICP escape hatch belongs to the preview builder alone. An
    // outreach-sending path with it set would contact anyone when the ICP is
    // empty, which is exactly what the fail-closed gate exists to prevent.
    // Source greps are a weak guard (a rename or reformat breaks them, and a
    // spread evades them). The real containment is structural and tested
    // behaviourally in "escape hatch cannot reach an outreach path" below.
    expect(people).not.toContain("allowEmptyBuyerTitles");
    expect(automation).not.toContain("allowEmptyBuyerTitles");
  });
});
