/**
 * Closed product-category enum (matches Go companyclass + Goals dropdown).
 * Infer from business-profile text when campaign_suggest omits product_category
 * (old backend or model drift). Never hard-default to lead_generation.
 */

export const PRODUCT_CATEGORY_VALUES = [
  "lead_generation",
  "sales_engagement",
  "data_enrichment",
  "crm",
  "sales_intelligence",
  "marketing_automation",
  "customer_support",
  "recruiting_ats",
  "analytics_bi",
  "payments_billing",
  "project_management",
  "security_compliance",
  "devtools",
  "vertical_saas",
  "services_agency",
  "other",
] as const;

export type ProductCategoryValue = (typeof PRODUCT_CATEGORY_VALUES)[number];

type Rule = { cat: ProductCategoryValue; keys: string[] };

// More specific families first; lead_generation last among sales tools.
const RULES: Rule[] = [
  {
    cat: "recruiting_ats",
    keys: [
      "applicant tracking",
      "ai-native ats",
      "all-in-one ats",
      "recruiting platform",
      "ats for",
      "talent acquisition",
      "hiring teams",
      "ai recruiting",
      "source to hire",
    ],
  },
  {
    cat: "security_compliance",
    keys: [
      "consent management",
      "cookie consent",
      "gdpr",
      "ccpa",
      "privacy compliance",
      "compliance platform",
      "security platform",
      "data privacy",
      "pre-consent",
      "third-party script",
    ],
  },
  {
    cat: "devtools",
    keys: [
      "gpu cloud",
      "gpu cluster",
      "model inference",
      "mlops",
      "developer tools",
      "for developers",
      "fine-tune",
      "train models",
      "inference api",
      "cuda",
      "kubernetes for ai",
    ],
  },
  {
    cat: "vertical_saas",
    keys: [
      "road maintenance",
      "for banks",
      "credit union",
      "lending",
      "loan ",
      "for lenders",
      "for dental",
      "for clinics",
      "industry-specific",
      "monetization",
      "billing workflow",
      "unified monetization",
    ],
  },
  {
    cat: "sales_engagement",
    keys: [
      "sales engagement",
      "dialer",
      "sequenc",
      "cold call",
      "power dial",
      "follow-up automation",
      "sales coaching",
      "sales enablement",
    ],
  },
  {
    cat: "data_enrichment",
    keys: ["enrichment", "contact data", "data api", "email finder"],
  },
  {
    cat: "sales_intelligence",
    keys: ["sales intelligence", "intent data", "buyer signals"],
  },
  {
    cat: "crm",
    keys: ["crm platform", "customer relationship management"],
  },
  {
    cat: "marketing_automation",
    keys: ["marketing automation", "email marketing platform", "ad targeting"],
  },
  {
    cat: "customer_support",
    keys: ["customer support", "helpdesk", "customer success platform"],
  },
  {
    cat: "analytics_bi",
    keys: ["business intelligence", "analytics platform", "data warehouse"],
  },
  {
    cat: "payments_billing",
    keys: ["payments platform", "billing software", "subscription billing", "invoicing"],
  },
  {
    cat: "project_management",
    keys: ["project management", "workflow for teams"],
  },
  {
    cat: "services_agency",
    keys: ["consultancy", "professional services firm", "agency services"],
  },
  {
    cat: "lead_generation",
    keys: [
      "lead generation",
      "prospecting platform",
      "pipeline generator",
      "find decision makers",
      "outbound lead",
      "ai outbound",
      "never stop finding",
      "qualified leads",
    ],
  },
];

/** Infer closed product category from free text (business profile / about). */
export function inferProductCategoryFromText(text: string): ProductCategoryValue {
  const blob = text.toLowerCase();
  if (!blob.trim()) return "other";
  for (const r of RULES) {
    for (const k of r.keys) {
      if (blob.includes(k)) return r.cat;
    }
  }
  return "other";
}

export function isValidProductCategory(v: string | undefined | null): v is ProductCategoryValue {
  return !!v && (PRODUCT_CATEGORY_VALUES as readonly string[]).includes(v);
}
