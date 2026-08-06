/**
 * Deterministic person-fit + company-fit gates for Scout lead quality.
 *
 * Works for any B2B SaaS product the user pastes (sales tools, warehouse WMS,
 * dental software, marketing platforms, legal tech, …). Gates enforce the
 * product's own ICP — not a universal sales persona.
 *
 * Pure functions, no I/O, no `server-only`: production preview/people-engine
 * and unit tests share this code. LLM fitScore may rank within passers only.
 */

export type LeadFitContext = {
  buyerTitles: string[];
  roleVocabulary?: string[];
  competitors?: string[];
  exclusions?: string[];
  industries?: string[];
  needTriggers?: string[];
  endMarkets?: string[];
  useCases?: string[];
  productOverview?: string;
  keywords?: string[];
  painPointsText?: string;
  /** Own product company — employees here are never leads. */
  productCompanyName?: string;
  /**
   * Opt-in escape hatch for the ONBOARDING PREVIEW ONLY.
   *
   * The title gate fails closed on an empty buyerTitles list, because for
   * discovery and agents an empty ICP means "contact anyone" — the one outcome
   * that must never happen automatically. The preview is different: it sends no
   * outreach, and it runs before an ICP exists (website analysis can fall back
   * to an empty one), so failing closed there renders an empty step and reads as
   * a broken product rather than a safe default.
   *
   * When set AND buyerTitles is empty, the title match is skipped. Every other
   * gate — competitor, exclusion, off-domain, product-company — still applies.
   * Never set this on a path that can send a message.
   */
  allowEmptyBuyerTitles?: boolean;
};

export type LeadCandidate = {
  name?: string;
  title?: string;
  company?: string;
  location?: string;
  reason?: string;
  fitScore?: number;
  /** Profile summary / headline from LinkedIn search or enrich. */
  summary?: string;
  /**
   * Company About / description when available (enrichment, registry).
   * Used for need-trigger and end-market checks — without it those checks
   * soft-pass so Unipile discovery is not emptied when About is missing.
   */
  companyAbout?: string;
};

export type LeadGateResult = {
  pass: boolean;
  reasons: string[];
};

const ROLE_STOP_WORDS = new Set(["a", "an", "and", "at", "for", "in", "of", "the", "to"]);
const ROLE_LEADERSHIP_WORDS = new Set([
  "chief",
  "director",
  "head",
  "lead",
  "leader",
  "manager",
  "officer",
  "president",
  "vp",
  "founder",
  "cofounder",
  "owner",
  "principal",
]);

// Baseline role-family synonyms, single-token only.
//
// "revops"/"salesops" live with sales/revenue — NOT with bare "operation"/"ops".
// Grouping revops with generic ops made Warehouse/IT/Business Operations Manager
// match Revenue/Sales Operations Manager via a 50% hit on the shared "operation"
// stem after leadership normalization.
const ROLE_SYNONYM_GROUPS: string[][] = [
  ["sale", "revenue", "commercial", "bd", "ae", "sdr", "bdr", "revops", "salesops"],
  ["growth", "gtm", "pipeline", "demandgen"],
  ["marketing", "brand"],
  ["founder", "cofounder", "owner", "ceo"],
  ["product", "pm"],
  ["cs", "customersuccess", "retention"],
  // Generic ops only — warehouse, IT, business ops. Not sales RevOps.
  ["operation", "ops"],
  ["engineer", "engineering", "developer", "software", "technical", "cto", "technologist"],
  ["people", "hr", "talent", "recruiting"],
  ["finance", "cfo", "controller", "accounting"],
  [
    "video",
    "videography",
    "videographer",
    "cinematographer",
    "filmmaker",
    "motion",
    "animation",
    "animator",
    "colorist",
    "vfx",
  ],
  ["design", "designer", "graphic", "visual", "illustration", "illustrator", "creative"],
  // Vertical B2B SaaS domains — keep separate so warehouse ≠ sales ≠ legal.
  ["warehouse", "fulfillment", "inventory", "dispatcher", "picker", "logistics", "wms", "freight", "shipping"],
  ["legal", "paralegal", "attorney", "lawyer", "counsel", "litigation", "docket"],
  ["dental", "dentist", "hygienist", "orthodont"],
  ["teacher", "curriculum", "educator", "principal", "school"],
  ["restaurant", "hospitality", "chef", "bartender", "server"],
];

/**
 * Weak function words that appear across many unrelated jobs. A match on these
 * alone (e.g. both sides share "operation") must never qualify a title when the
 * target also carries a domain anchor like revenue/sales/engineering.
 */
const WEAK_FUNCTION_TOKENS = new Set([
  "operation",
  "ops",
  "business",
  "general",
  "staff",
  "team",
  "service",
  "project",
  "program",
  "system",
  "admin",
  "administration",
  "coordinator",
  "specialist",
  "associate",
  "office",
  "support",
]);

/** Product / lead domain labels used for cross-domain rejection. */
export type ProductDomain =
  | "sales_gtm"
  | "healthcare_ops"
  | "warehouse"
  | "marketing"
  | "legal"
  | "hr"
  | "finance"
  | "video_creative"
  | "engineering"
  | "dental"
  | "education"
  | "hospitality"
  | "general_b2b";

/**
 * Domain detectors. Prefer product overview + use cases over buyer titles when
 * classifying the PRODUCT (titles can be hallucinated). Lead titles are
 * classified separately for mismatch checks.
 */
const DOMAIN_SIGNAL_PATTERNS: Record<Exclude<ProductDomain, "general_b2b">, RegExp> = {
  sales_gtm:
    /\b(lead[\s-]?gen(?:eration)?|outbound|prospect(?:ing)?|cold[\s-]?email|sales[\s-]?engagement|sales[\s-]?intelligence|linkedin[\s-]?outreach|pipeline[\s-]?generat|sdr\b|bdr\b|account[\s-]?executive|go[\s-]?to[\s-]?market|\bgtm\b|demand[\s-]?gen|revops|sales[\s-]?ops|buyer[\s-]?intent|contact[\s-]?data|email[\s-]?finder|sequenc(?:e|ing)|apollo\.?io|zoominfo|salesloft|outreach\.io|clay\.com|\bscout\b)\b/i,
  healthcare_ops:
    /\b(hospital|clinic|nursing|clinical|patient\s+care|ehr\b|emr\b|hipaa|nurse\b|physician|admission|unit\s+coordinator|bedside|healthcare\s+ops|medical\s+staffing|shift\s+coverage\s+for\s+nurses)\b/i,
  warehouse:
    /\b(warehouse|fulfillment|inventory|dispatcher|picker|logistics|wms\b|shipping|freight|3pl|pick[\s-]?pack|stockroom)\b/i,
  marketing:
    /\b(marketing|content\s+marketing|seo\b|brand\s+manager|social\s+media|campaign\s+manager|demand\s+gen|copywriter)\b/i,
  legal:
    /\b(legal|law\s*firm|paralegal|attorney|lawyer|counsel|litigation|docket|case\s+management)\b/i,
  hr: /\b(\bhr\b|human\s+resources|recruiting|talent\s+acquisition|people\s+ops|payroll|ats\b)\b/i,
  finance:
    /\b(finance|accounting|invoice|bookkeep|cfo\b|controller|accounts\s+payable|accounts\s+receivable)\b/i,
  video_creative:
    /\b(video\s+edit|filmmaker|colorist|motion\s+design|animation|videograph|creative\s+agency)\b/i,
  engineering:
    /\b(software\s+engineer|devops|sre\b|platform\s+eng|kubernetes|backend|frontend\s+engineer)\b/i,
  dental: /\b(dental|dentist|hygienist|orthodont|oral\s+health)\b/i,
  education: /\b(school|teacher|curriculum|edtech|educator|student\s+information)\b/i,
  hospitality: /\b(restaurant|hotel|hospitality|chef|shift\s+lead|general\s+manager\s+restaurant)\b/i,
};

const SALES_LEADGEN_PRODUCT_PATTERN = DOMAIN_SIGNAL_PATTERNS.sales_gtm;

/** Care-provider employers (deliver care, not software). */
const CARE_PROVIDER_COMPANY_PATTERN =
  /\b(hospital|hospitals|clinic|clinics|medical\s+cent(?:er|re)|health\s+system|healthcare\s+system|nursing\s+home|urgent\s+care|hospice|surgery\s+cent(?:er|re)|nhs\b|foundation\s+trust|health\s+trust|piedmont|kaiser\s+permanente|mayo\s+clinic|cleveland\s+clinic|kelsey[\s-]?seybold|frimley\s+park|midtown\s+hospital|children'?s\s+hospital|veterans?\s+affairs|\bva\s+medical)\b/i;

/** Clinical / nursing / admission care-delivery roles (not "healthcare SaaS AE"). */
const CARE_ROLE_TITLE_PATTERN =
  /\b(nurse|nursing|clinical|clinician|rn\b|lpn\b|cna\b|admission|admissions|patient[\s-]?care|bedside|charge\s+nurse|unit\s+coordinator|ward\s+|physician|doctor|surgeon|therapist|phlebotom|radiolog|anesthesi|midwife|paramedic|emt\b|hospitalist|medical\s+director|chief\s+nursing|cno\b|don\b|director\s+of\s+nursing)\b/i;

/** Scheduling / roster titles that are care-ops when paired with a care employer. */
const CARE_SCHEDULING_TITLE_PATTERN =
  /\b(schedul(?:e|ing|er)?|roster|staffing\s+coordinator|bed\s+management|patient\s+flow)\b/i;

/** Pure sales/GTM titles (for domain classification of a lead or ICP title list). */
const SALES_BUYER_TITLE_PATTERN =
  /\b(sales|sdr|bdr|account\s+executive|\bae\b|revenue|growth|\bgtm\b|go[\s-]?to[\s-]?market|outbound|prospect|pipeline|demand[\s-]?gen|revops|sales[\s-]?ops|business\s+development|\bbd\b|cro\b|head\s+of\s+sales|vp\s+sales)\b/i;

const CARE_BUYER_TITLE_PATTERN =
  /\b(nurse|nursing|clinical|admission|hospital|patient|ward|bedside|physician|surgeon|therapist|scheduler|scheduling\s+manager|unit\s+coordinator)\b/i;

/** Pure GTM sales titles without founder/CEO (those buy many products). */
const PURE_SALES_TITLE_PATTERN =
  /\b(sdr|bdr|sales\s+development|business\s+development\s+rep|account\s+executive|\bae\b|sales\s+ops|revops|outbound\s+sales|head\s+of\s+sales|vp\s+sales|director\s+of\s+sales)\b/i;

function roleTokens(value: string) {
  const normalized = value
    .toLowerCase()
    .replace(/vice[ -]president/g, "vp")
    .replace(/co-?founder/g, "cofounder")
    .replace(/go-?to-?market/g, "gtm")
    .replace(/demand[ -]?gen(?:eration)?/g, "demandgen")
    .replace(/business[ -]development/g, "bd")
    .replace(/account[ -]executive/g, "ae")
    .replace(/customer[ -]success/g, "customersuccess")
    .replace(/client[ -]success/g, "customersuccess")
    // Sales-domain ops compounds before bare "ops" splitting.
    // Match "sales operations" (ope…) and "sales ops" — these are different stems.
    .replace(/rev(?:enue)?[ -]?ops/g, "revops")
    .replace(/sales[ -]?operations?/g, "salesops")
    .replace(/sales[ -]?ops\b/g, "salesops")
    .replace(/human[ -]resources?/g, "hr");

  // Compounds we mint in the normalizer above — never strip a trailing "s"
  // ("salesops" must not become "salesop", which is not in any synonym group).
  const protectedCompounds = new Set([
    "salesops",
    "revops",
    "demandgen",
    "customersuccess",
    "cofounder",
  ]);

  return new Set(
    normalized
      .split(/[^a-z0-9]+/)
      .filter((token) => token && !ROLE_STOP_WORDS.has(token))
      .map((token) => {
        const singular = protectedCompounds.has(token)
          ? token
          : token.endsWith("ies")
            ? `${token.slice(0, -3)}y`
            : token.length > 3 &&
                token.endsWith("s") &&
                !token.endsWith("ss") &&
                !token.endsWith("us") &&
                !token.endsWith("is")
              ? token.slice(0, -1)
              : token;
        return ROLE_LEADERSHIP_WORDS.has(singular) ? "leadership" : singular;
      }),
  );
}

function expandRoleTokens(tokens: Set<string>, extraGroups: string[][] = []) {
  const expanded = new Set(tokens);
  for (const group of [...ROLE_SYNONYM_GROUPS, ...extraGroups]) {
    if (group.some((token) => tokens.has(token))) {
      for (const token of group) expanded.add(token);
    }
  }
  return expanded;
}

function roleVocabularyTokens(roleVocabulary: string[]) {
  const tokens = new Set<string>();
  for (const entry of roleVocabulary) {
    for (const token of roleTokens(entry)) {
      if (token !== "leadership") tokens.add(token);
    }
  }
  return tokens;
}

function withVocabularyStems(tokens: Set<string>, vocabulary: Set<string>) {
  if (!vocabulary.size) return tokens;
  const stemmed = new Set(tokens);
  for (const token of tokens) {
    for (const word of vocabulary) {
      if (word.length >= 4 && token.length > word.length && token.startsWith(word)) {
        stemmed.add(word);
      }
    }
  }
  return stemmed;
}

/** Domain-bearing content tokens (not weak shared words like "operation"). */
function strongContentTokens(tokens: string[]) {
  return tokens.filter((token) => !WEAK_FUNCTION_TOKENS.has(token));
}

/**
 * When the target title has strong domain tokens (sale, revenue, engineer, …),
 * the candidate must hit at least one of them (synonym-aware). A bare shared
 * weak token like "operation" is never enough to claim a Sales/RevOps match.
 */
function hasRequiredDomainAnchor(
  contentTarget: string[],
  candidateExpanded: Set<string>,
  extraGroups: string[][],
): boolean {
  const strongTarget = strongContentTokens(contentTarget);
  if (!strongTarget.length) return true; // target is only weak words — ratio logic decides
  const strongExpanded = expandRoleTokens(new Set(strongTarget), extraGroups);
  // Only strong tokens count as domain anchors (drop weak ones synonym expansion may add).
  for (const token of strongExpanded) {
    if (WEAK_FUNCTION_TOKENS.has(token)) continue;
    if (candidateExpanded.has(token)) return true;
  }
  return false;
}

/**
 * Title / function match against ICP buyer titles.
 *
 * Fail-closed: empty buyerTitles means no role matches. Callers that want to
 * keep unscored candidates when filters are not configured yet must check
 * length themselves (people-engine ranking does).
 */
export function matchesTargetTitle(
  title: string,
  targetTitles: string[],
  roleVocabulary: string[] = [],
) {
  if (!targetTitles.length) return false;
  const vocabulary = roleVocabularyTokens(roleVocabulary);
  const extraGroups = vocabulary.size ? [Array.from(vocabulary)] : [];
  const rawCandidate = roleTokens(title);
  const candidate = expandRoleTokens(withVocabularyStems(rawCandidate, vocabulary), extraGroups);
  if (!candidate.size) return false;

  return targetTitles.some((targetTitle) => {
    const target = roleTokens(targetTitle);
    if (!target.size) return false;

    const contentTarget = Array.from(target).filter((token) => token !== "leadership");
    const contentCandidate = Array.from(rawCandidate).filter((token) => token !== "leadership");
    const expandedTarget = expandRoleTokens(target, extraGroups);

    // Pure seniority targets (CEO / Founder / Owner) only match other pure
    // seniority titles. Without this, every "* Manager" shares the normalized
    // "leadership" token and Clinical Manager would match Founder — the exact
    // fail-open that let hospital managers through a sales ICP.
    if (!contentTarget.length) {
      if (contentCandidate.length > 0) return false;
      return Array.from(target).some((token) => candidate.has(token));
    }

    // Domain anchor gate: "Warehouse Operations Manager" must not match
    // "Revenue Operations Manager" via the shared weak token "operation".
    if (!hasRequiredDomainAnchor(contentTarget, candidate, extraGroups)) {
      return false;
    }

    // At least one function/domain token must match (synonym-aware). Leadership
    // words alone must never make "Marketing Manager" match "Head of Sales".
    const contentHits = contentTarget.filter((token) => candidate.has(token)).length;
    if (contentHits === 0) {
      const reverseHits = contentCandidate.filter((token) => expandedTarget.has(token)).length;
      if (reverseHits === 0) return false;
      // Reverse hits must include a strong domain token when the target has one.
      if (!hasRequiredDomainAnchor(contentTarget, expandRoleTokens(new Set(contentCandidate), extraGroups), extraGroups)) {
        return false;
      }
      return reverseHits / Math.max(contentCandidate.length, 1) >= 0.5;
    }

    if (contentHits / contentTarget.length >= 0.5) return true;
    if (contentTarget.every((token) => candidate.has(token))) return true;

    const candidateHits = contentCandidate.filter((token) => expandedTarget.has(token)).length;
    return contentCandidate.length > 0 && candidateHits / contentCandidate.length >= 0.6;
  });
}

/** Escape a string for safe use inside a RegExp. */
function escapeRegExp(value: string) {
  return value.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
}

/**
 * Care-type exclusion words that also appear inside unrelated brand names
 * ("hospitality", "clinical", "The Clinic App"). Token match alone is not
 * enough — only real care-provider employers should be blocked by these.
 */
const AMBIGUOUS_CARE_EXCLUSIONS = new Set([
  "hospital",
  "hospitals",
  "clinic",
  "clinics",
  "nhs",
]);

/** Software/SaaS brand signals — company is a product company, not a care site. */
const SOFTWARE_COMPANY_SIGNAL =
  /\b(software|saas|labs?|app|apps|platform|tech|technologies|digital|data|systems?|solutions?|analytics|cloud|ai\b|devtools?|api\b)\b/i;

/** Strong care-facility signals (not mere use of clinic/hospital in a brand). */
const STRONG_CARE_FACILITY =
  /\b(hospital|hospitals|medical\s+cent(?:er|re)|health\s+system|healthcare\s+system|nursing\s+home|nhs\b|foundation\s+trust|urgent\s+care|hospice|midtown\s+hospital)\b/i;

/**
 * Exclusion match with whole-token / word-boundary semantics.
 * - "hospital" must not match "Hospitality Software Inc"
 * - "clinic" must not match "Clinical Data Labs"
 * - Ambiguous care words on software brands ("The Clinic App Co") do not block
 */
export function companyMatchesExclusion(company: string, exclusion: string): boolean {
  const name = company.trim().toLowerCase();
  const excl = exclusion.trim().toLowerCase();
  if (!name || !excl) return false;
  if (name === excl) return true;

  // Multi-word phrases ("staffing agency", "nursing home"): word-boundary phrase.
  if (/\s/.test(excl)) {
    const phrase = escapeRegExp(excl).replace(/\s+/g, "\\s+");
    return new RegExp(`\\b${phrase}\\b`, "i").test(name);
  }

  // Single token: whole-token match only (hospital ⊄ hospitality, clinic ⊄ clinical).
  const tokens = name.split(/[^a-z0-9]+/).filter(Boolean);
  if (!tokens.includes(excl)) {
    // Also allow word-boundary match for hyphenated forms without tokenizing gaps.
    if (!new RegExp(`\\b${escapeRegExp(excl)}\\b`, "i").test(name)) return false;
  }

  if (AMBIGUOUS_CARE_EXCLUSIONS.has(excl)) {
    // Real care facilities stay blocked; software brands using the word do not.
    if (SOFTWARE_COMPANY_SIGNAL.test(company) && !STRONG_CARE_FACILITY.test(company)) {
      return false;
    }
    // Token or boundary matched a care word on a non-software (or strong-care) employer.
    return tokens.includes(excl) || new RegExp(`\\b${escapeRegExp(excl)}\\b`, "i").test(name);
  }

  return tokens.includes(excl) || new RegExp(`\\b${escapeRegExp(excl)}\\b`, "i").test(name);
}

/**
 * True when a company is one of the product's competitors, or matches an
 * exclusion. Brand names arrive in many shapes ("Apollo", "Apollo.io"), so both
 * sides are normalized; substring check requires 4+ characters so a short brand
 * can't swallow an unrelated company name.
 *
 * Exclusions use token/word-boundary matching (see companyMatchesExclusion) so
 * "hospital" does not kill "Hospitality Software Inc".
 */
export function isBlockedCompany(company: string, competitors: string[], exclusions: string[]) {
  const name = company.trim().toLowerCase();
  if (!name) return false;
  const nameNorm = name.replace(/\s+/g, "");

  for (const raw of exclusions) {
    if (companyMatchesExclusion(company, raw)) return true;
  }

  for (const raw of competitors) {
    const competitor = raw.trim().toLowerCase();
    if (!competitor) continue;
    if (name === competitor) return true;
    const competitorNorm = competitor
      .replace(/\.(io|com|ai|co|dev|app)\b/g, "")
      .replace(/\s+/g, "");
    if (competitorNorm.length < 4) continue;
    if (nameNorm.includes(competitorNorm) || competitorNorm.includes(nameNorm)) return true;
  }

  return false;
}

/** Full ICP blob (includes buyer titles — use carefully for product domain). */
export function icpTextBlob(context: LeadFitContext): string {
  return [
    context.productOverview || "",
    context.painPointsText || "",
    ...(context.useCases || []),
    ...(context.buyerTitles || []),
    ...(context.keywords || []),
    ...(context.needTriggers || []),
    ...(context.endMarkets || []),
    ...(context.industries || []),
  ].join(" ");
}

/**
 * Product-facing text only (overview, use cases, need triggers, end markets).
 * Buyer titles are excluded so a hallucinated clinical title list cannot make
 * a warehouse SaaS look like a healthcare product.
 */
export function productDomainBlob(context: LeadFitContext): string {
  return [
    context.productOverview || "",
    context.painPointsText || "",
    ...(context.useCases || []),
    ...(context.keywords || []),
    ...(context.needTriggers || []),
    ...(context.endMarkets || []),
    ...(context.industries || []),
  ].join(" ");
}

/** Domains detected in arbitrary text. */
export function detectDomainsInText(text: string): ProductDomain[] {
  const found: ProductDomain[] = [];
  for (const [domain, pattern] of Object.entries(DOMAIN_SIGNAL_PATTERNS) as Array<
    [Exclude<ProductDomain, "general_b2b">, RegExp]
  >) {
    if (pattern.test(text)) found.push(domain);
  }
  return found.length ? found : ["general_b2b"];
}

/**
 * Domains of the PRODUCT itself (what it does / who it sells to).
 * Does not trust buyerTitles alone — those are often wrong when the model drifts.
 */
export function detectProductDomains(context: LeadFitContext): ProductDomain[] {
  return detectDomainsInText(productDomainBlob(context));
}

/** Domains suggested by a job title (and optional company). */
export function detectLeadDomains(title: string, company = ""): ProductDomain[] {
  return detectDomainsInText(`${title} ${company}`);
}

export function isSalesLeadGenProduct(context: LeadFitContext): boolean {
  return detectProductDomains(context).includes("sales_gtm");
}

/** Product is sold into healthcare care delivery (nurses, clinics, hospitals). */
export function isHealthcareBuyerProduct(context: LeadFitContext): boolean {
  return detectProductDomains(context).includes("healthcare_ops");
}

export function isCareProviderCompany(company: string): boolean {
  return CARE_PROVIDER_COMPANY_PATTERN.test(company || "");
}

export function isCareRoleTitle(title: string): boolean {
  return CARE_ROLE_TITLE_PATTERN.test(title || "");
}

export function isCareSchedulingTitle(title: string): boolean {
  return CARE_SCHEDULING_TITLE_PATTERN.test(title || "");
}

/**
 * Off-domain care false positives for ANY non-healthcare B2B SaaS product.
 *
 * Clinical Manager / Nurse Manager / hospital admission schedulers are not
 * buyers of warehouse WMS, marketing platforms, legal tech, sales tools, etc.
 * Only products actually sold into care delivery keep those personas.
 *
 * Non-care titles at hospitals (e.g. Marketing Director for a marketing SaaS)
 * are NOT blocked here — title matching decides.
 */
export function isOffDomainCareLead(
  title: string,
  company: string,
  context: LeadFitContext,
): boolean {
  // Healthcare-ops products legitimately buy nurse managers, clinical leads, etc.
  if (isHealthcareBuyerProduct(context)) return false;

  const careTitle = isCareRoleTitle(title);
  const careSchedule = isCareSchedulingTitle(title);
  const careCompany = isCareProviderCompany(company);

  // Care-delivery roles are never buyers of non-healthcare SaaS.
  if (careTitle) return true;
  // Hospital scheduling/roster roles at care providers (not "calendar scheduler" at SaaS).
  if (careSchedule && careCompany) return true;

  // Sales/lead-gen tools: care-provider employers are not software buyers for outbound.
  // Other B2B SaaS (marketing, HR, finance) may sell into hospital admin — leave those.
  if (careCompany && isSalesLeadGenProduct(context)) {
    if (!SALES_BUYER_TITLE_PATTERN.test(title || "") && !/founder|ceo|cmo|cro/i.test(title || "")) {
      return true;
    }
  }
  return false;
}

/**
 * Strong vertical product (warehouse, dental, legal, …) should not keep pure
 * GTM sales titles the model defaulted to. Founder/CEO stay allowed.
 */
export function isVerticalNonSalesProduct(context: LeadFitContext): boolean {
  const domains = detectProductDomains(context);
  if (domains.includes("sales_gtm")) return false;
  const vertical: ProductDomain[] = [
    "warehouse",
    "dental",
    "legal",
    "education",
    "hospitality",
    "video_creative",
    "healthcare_ops",
  ];
  return domains.some((d) => vertical.includes(d));
}

/** Exclusion strings that name a role rather than a company type. */
/**
 * Canonical filler names. An ungrounded model asked for five named people will
 * pad the list rather than return fewer, and it pads with these — the fast
 * onboarding preview returned "John Doe, SDR Manager at Ramp". Showing an
 * invented person next to a real employer is worse than showing four leads:
 * the one thing the preview has to prove is that Scout finds real humans.
 *
 * Deliberately narrow. These are placeholder idioms, not merely common names;
 * anything vaguer would drop real people, and the grounded pass already carries
 * a verified profile URL.
 */
const PLACEHOLDER_NAMES = new Set([
  "john doe",
  "jane doe",
  "john smith",
  "jane smith",
  "john q public",
  "joe bloggs",
  "jane bloggs",
  "richard roe",
  "mary major",
  "first last",
  "firstname lastname",
  "full name",
  "test user",
  "sample name",
  "example person",
  // Punctuation is stripped before lookup, so store the normalized forms.
  "n a",
  "unknown",
]);

/** True for obvious placeholder / invented-person names. */
export function isPlaceholderPersonName(name: string): boolean {
  const raw = String(name || "").trim();
  // Any script counts as a name. Testing for [a-z] rejected every real profile
  // written in Chinese, Cyrillic, Greek, Arabic, Hebrew, Japanese, Korean or
  // Devanagari — for a LinkedIn product that silently deletes a large share of
  // the addressable market, in discovery as well as preview.
  if (!/\p{L}/u.test(raw)) return true;

  // Digits are kept so the indexed forms below stay detectable ("Person 1").
  const normalized = raw
    .toLowerCase()
    .replace(/[^a-z0-9\s]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
  // Non-Latin names normalize to empty here; already known to contain letters.
  if (!normalized) return false;
  if (PLACEHOLDER_NAMES.has(normalized)) return true;
  // "Person 1", "Lead 2", "Candidate A" — the index is required, so real names
  // that merely start with one of these words ("Lead Belly") are not caught.
  if (/^(person|lead|candidate|contact|prospect|name)\s+(\d+|[a-z])$/.test(normalized)) {
    return true;
  }
  return false;
}

function titleHitsExclusion(title: string, exclusions: string[]): boolean {
  const t = title.trim().toLowerCase();
  if (!t) return false;
  for (const raw of exclusions) {
    const exclusion = raw.trim().toLowerCase();
    if (!exclusion || exclusion.length < 4) continue;
    // Role-like exclusions: "student", "recruiter", "intern", "nurse"
    if (t.includes(exclusion) || exclusion.includes(t)) return true;
  }
  return false;
}

/**
 * Person-fit: title must match THIS product's buyer function.
 * Empty buyerTitles fails closed. Care-delivery roles rejected for any
 * non-healthcare B2B SaaS product (not only sales tools).
 */
export function personFitsIcp(lead: LeadCandidate, context: LeadFitContext): LeadGateResult {
  const reasons: string[] = [];
  const title = String(lead.title || "").trim();
  const name = String(lead.name || "").trim();
  const company = String(lead.company || "").trim();

  if (!name) {
    return { pass: false, reasons: ["Lead is missing a name."] };
  }
  if (isPlaceholderPersonName(name)) {
    return { pass: false, reasons: ["Name is a placeholder, not a real person."] };
  }
  if (!title) {
    return { pass: false, reasons: ["Lead is missing a job title."] };
  }

  const buyerTitles = (context.buyerTitles || []).map((t) => t.trim()).filter(Boolean);
  if (!buyerTitles.length && !context.allowEmptyBuyerTitles) {
    return {
      pass: false,
      reasons: ["No buyer titles configured; title gate fails closed."],
    };
  }

  if (isOffDomainCareLead(title, company, context)) {
    return {
      pass: false,
      reasons: [
        "Clinical, nursing, admission, or hospital care-delivery roles are off-domain for this product.",
      ],
    };
  }

  if (titleHitsExclusion(title, context.exclusions || [])) {
    return { pass: false, reasons: ["Title matches an explicit exclusion."] };
  }

  if (!buyerTitles.length) {
    // Preview-only path (allowEmptyBuyerTitles): no titles to match against, so
    // the exclusion and off-domain checks above are the whole person gate.
    reasons.push("No buyer titles configured; preview title gate skipped.");
    return { pass: true, reasons };
  }

  if (!matchesTargetTitle(title, buyerTitles, context.roleVocabulary || [])) {
    return {
      pass: false,
      reasons: ["Title does not match the product's buyer job functions."],
    };
  }

  reasons.push("Title matches ICP buyer function.");
  return { pass: true, reasons };
}

/**
 * Token/phrase hit for need-trigger or end-market language against a text blob.
 * Multi-word triggers require the phrase (word-boundary). Single tokens need
 * length ≥ 4 so short noise ("AI", "B2B") does not free-pass everything.
 */
function textMatchesNeedLanguage(blob: string, phrases: string[]): boolean {
  const text = blob.toLowerCase();
  if (!text.trim()) return false;
  for (const raw of phrases) {
    const phrase = raw.trim().toLowerCase();
    if (!phrase || phrase.length < 3) continue;
    if (/\s/.test(phrase)) {
      const re = new RegExp(`\\b${escapeRegExp(phrase).replace(/\s+/g, "\\s+")}\\b`, "i");
      if (re.test(text)) return true;
      continue;
    }
    if (phrase.length < 4) continue;
    if (new RegExp(`\\b${escapeRegExp(phrase)}\\b`, "i").test(text)) return true;
  }
  return false;
}

function usableNeedPhrases(values: string[] | undefined): string[] {
  return (values || []).map((v) => String(v || "").trim()).filter((v) => v.length >= 3);
}

/**
 * Company-fit: not competitor, not exclusion, not off-domain care employer,
 * and (when About text exists) need-trigger / end-market language. Works for
 * any B2B SaaS ICP.
 *
 * Policy mirrors the historical Unipile company-fit gate:
 * - competitors / exclusions: always hard
 * - need triggers / end markets: enforced only when company About (or a rich
 *   summary blob) is present; missing About soft-passes so search-only Unipile
 *   rows are not all dropped
 * - with neither needTriggers nor endMarkets configured, need check is off
 */
export function companyFitsIcp(lead: LeadCandidate, context: LeadFitContext): LeadGateResult {
  const company = String(lead.company || "").trim();
  const title = String(lead.title || "").trim();
  const reasons: string[] = [];

  // Independent / freelance leads with no company are allowed through company-fit
  // when the person already passed person-fit (prosumer products).
  if (!company) {
    return { pass: true, reasons: ["No company on profile; company-fit skipped."] };
  }

  const productCompany = (context.productCompanyName || "").trim().toLowerCase();
  if (productCompany && company.toLowerCase() === productCompany) {
    return { pass: false, reasons: ["Lead works at the product company."] };
  }

  if (isBlockedCompany(company, context.competitors || [], context.exclusions || [])) {
    return {
      pass: false,
      reasons: ["Company is a competitor or matches an exclusion."],
    };
  }

  if (isOffDomainCareLead(title, company, context)) {
    return {
      pass: false,
      reasons: ["Employer or role is off-domain for this product's buyer market."],
    };
  }

  const triggers = usableNeedPhrases(context.needTriggers);
  const endMarkets = usableNeedPhrases(context.endMarkets);
  const needPhrases = triggers.length ? triggers : endMarkets;
  // ONLY genuine company description text. Not `reason`, not `summary`.
  //
  // Both of those are prose about the PERSON — `reason` is model-authored
  // ("owns outbound pipeline day to day"), `summary` is their LinkedIn
  // headline/About. Judging a company by them inverts this gate: the phrases
  // being matched are company-shaped ("runs an outbound sales motion", "hires
  // SDRs or AEs"), so a person's bio can essentially never contain one, and
  // every candidate hard-fails. That emptied the onboarding preview for
  // gtm.usekairo.in (SDR @ Datadog, RevOps @ Intercom, Founder @ Vanta all
  // dropped), and it was doing the same thing on the discovery and automation
  // paths, where the caller built `companyAbout` out of profileContext.about —
  // which unipile.ts sets from the person's own profile summary.
  //
  // With no real company text the check soft-passes, which is the documented
  // intent: competitor, exclusion, off-domain and title gates still apply, and
  // the LLM score still ranks. Better to rank a company we cannot describe than
  // to reject every candidate whose profile happens to be well filled in.
  const companyBlob = String(lead.companyAbout || "").trim();

  if (needPhrases.length && companyBlob) {
    const blob = [companyBlob, company, title].join(" ");
    const hitTrigger = triggers.length ? textMatchesNeedLanguage(blob, triggers) : false;
    const hitEndMarket = endMarkets.length ? textMatchesNeedLanguage(blob, endMarkets) : false;
    if (!hitTrigger && !hitEndMarket) {
      return {
        pass: false,
        reasons: [
          "Company about does not match need triggers or end markets (title-only is not enough).",
        ],
      };
    }
    reasons.push(
      hitTrigger
        ? "Need trigger matched in company context."
        : "End-market matched in company context.",
    );
  } else if (needPhrases.length && !companyBlob) {
    // Soft-pass: Unipile often has no company About without a separate enrich.
    reasons.push("Need triggers configured but no company about; soft-passed.");
  }

  reasons.push("Company clears competitor, exclusion, and domain checks.");
  return { pass: true, reasons };
}

/**
 * Combined hard gate used by preview normalize and discovery qualification.
 * LLM score is never consulted here.
 */
export function qualifyLead(lead: LeadCandidate, context: LeadFitContext): LeadGateResult {
  const person = personFitsIcp(lead, context);
  if (!person.pass) return person;
  const company = companyFitsIcp(lead, context);
  if (!company.pass) return company;
  return {
    pass: true,
    reasons: [...person.reasons, ...company.reasons],
  };
}

/** Default exclusions injected for sales/lead-gen ICPs. */
export const SALES_LEADGEN_DEFAULT_EXCLUSIONS = [
  "hospital",
  "hospitals",
  "clinic",
  "clinics",
  "nursing home",
  "NHS",
  "staffing agency",
  "student",
  "recruiter",
  "recruiting agency",
];

/** Sane default buyer titles when a sales product's ICP was empty or clinical. */
export const SALES_LEADGEN_DEFAULT_BUYER_TITLES = [
  "Sales Development Representative",
  "Business Development Representative",
  "Account Executive",
  "Account Executive (SMB)",
  "Head of Sales",
  "VP Sales",
  "Director of Sales",
  "Founder",
  "CEO",
  "Head of Growth",
  "Revenue Operations Manager",
  "Sales Operations Manager",
  "Outbound Sales Manager",
  "GTM Lead",
];

/**
 * Post-process website/ICP analysis for ANY B2B SaaS product domain.
 *
 * - Strip care-delivery buyer titles when the product is not healthcare-ops
 * - Strip pure GTM sales titles when the product is a clear vertical
 *   (warehouse, dental, legal, …) so discovery does not search for SDRs
 * - Sales/lead-gen products keep sales-specific defaults + care exclusions
 * - Never rewrite a warehouse/dental/legal product into sales personas
 */
export function sanitizeIcpForProductDomain<T extends Record<string, unknown>>(analysis: T): T {
  const buyerTitles = Array.isArray(analysis.buyerTitles)
    ? (analysis.buyerTitles as string[]).map((t) => String(t || "").trim()).filter(Boolean)
    : [];
  const useCases = Array.isArray(analysis.useCases)
    ? (analysis.useCases as string[]).map((t) => String(t || "").trim()).filter(Boolean)
    : [];
  const keywords = Array.isArray(analysis.keywords)
    ? (analysis.keywords as string[]).map((t) => String(t || "").trim()).filter(Boolean)
    : [];
  const needTriggers = Array.isArray(analysis.needTriggers)
    ? (analysis.needTriggers as string[]).map((t) => String(t || "").trim()).filter(Boolean)
    : [];
  const endMarkets = Array.isArray(analysis.endMarkets)
    ? (analysis.endMarkets as string[]).map((t) => String(t || "").trim()).filter(Boolean)
    : [];
  const industries = Array.isArray(analysis.industries)
    ? (analysis.industries as string[]).map((t) => String(t || "").trim()).filter(Boolean)
    : [];
  const exclusions = Array.isArray(analysis.exclusions)
    ? (analysis.exclusions as string[]).map((t) => String(t || "").trim()).filter(Boolean)
    : [];
  const roleVocabulary = Array.isArray(analysis.roleVocabulary)
    ? (analysis.roleVocabulary as string[]).map((t) => String(t || "").trim()).filter(Boolean)
    : [];
  const productOverview = String(analysis.productOverview || "");

  const context: LeadFitContext = {
    buyerTitles,
    useCases,
    keywords,
    needTriggers,
    endMarkets,
    industries,
    productOverview,
    exclusions,
    roleVocabulary,
    painPointsText: String(analysis.painPointsText || ""),
  };

  const productDomains = detectProductDomains(context);
  const isSales = productDomains.includes("sales_gtm");
  const isHealthcare = productDomains.includes("healthcare_ops");
  const isVertical = isVerticalNonSalesProduct(context);

  let cleanedTitles = [...buyerTitles];
  let cleanedVocabulary = [...roleVocabulary];
  let cleanedTriggers = [...needTriggers];
  let cleanedEndMarkets = [...endMarkets];
  const cleanedExclusions = [...exclusions];

  // Any non-healthcare product: drop care-delivery titles the model invented.
  if (!isHealthcare) {
    cleanedTitles = cleanedTitles.filter((title) => !CARE_BUYER_TITLE_PATTERN.test(title));
    cleanedVocabulary = cleanedVocabulary.filter(
      (word) =>
        !CARE_BUYER_TITLE_PATTERN.test(word) &&
        !/^(nurse|clinical|hospital|patient|ward)$/i.test(word),
    );
    cleanedTriggers = cleanedTriggers.filter((t) => !CARE_BUYER_TITLE_PATTERN.test(t));
  }

  // Vertical non-sales products: drop pure GTM sales titles (keep Founder/CEO).
  if (isVertical) {
    cleanedTitles = cleanedTitles.filter((title) => !PURE_SALES_TITLE_PATTERN.test(title));
    cleanedVocabulary = cleanedVocabulary.filter(
      (word) => !/^(sdr|bdr|ae|revops|salesops|outbound)$/i.test(word),
    );
  }

  // Sales/lead-gen products: ensure a usable sales title list + care exclusions.
  if (isSales) {
    const salesTitleCount = cleanedTitles.filter((t) => SALES_BUYER_TITLE_PATTERN.test(t)).length;
    if (cleanedTitles.length < 4 || salesTitleCount < 3) {
      cleanedTitles = [...SALES_LEADGEN_DEFAULT_BUYER_TITLES];
    }
    const exclusionSet = new Set(cleanedExclusions.map((e) => e.toLowerCase()));
    for (const item of SALES_LEADGEN_DEFAULT_EXCLUSIONS) {
      if (!exclusionSet.has(item.toLowerCase())) {
        cleanedExclusions.push(item);
        exclusionSet.add(item.toLowerCase());
      }
    }
    if (!cleanedTriggers.length) {
      cleanedTriggers = [
        "runs an outbound sales motion",
        "hires SDRs or AEs",
        "uses LinkedIn or email for prospecting",
      ];
    }
    cleanedEndMarkets = cleanedEndMarkets.filter((t) => !CARE_PROVIDER_COMPANY_PATTERN.test(t));
    if (!cleanedEndMarkets.length) {
      cleanedEndMarkets = ["B2B SaaS and services companies running outbound sales"];
    }
    if (!cleanedVocabulary.length) {
      cleanedVocabulary = [
        "sales",
        "sdr",
        "bdr",
        "revenue",
        "growth",
        "gtm",
        "outbound",
        "pipeline",
        "ae",
      ];
    }
  }

  // Non-sales: leave titles as cleaned (may be empty if model failed — fail closed
  // at qualify time rather than inventing sales personas for a warehouse tool).
  return {
    ...analysis,
    buyerTitles: cleanedTitles,
    exclusions: cleanedExclusions,
    roleVocabulary: cleanedVocabulary,
    needTriggers: cleanedTriggers,
    endMarkets: cleanedEndMarkets,
  };
}

/**
 * Build a LeadFitContext from a product profile-shaped object (preview input
 * or ProductProfile). Shared so preview and discovery pass the same fields.
 */
export function fitContextFromProfile(profile: {
  buyerTitles?: string[] | null;
  roleVocabulary?: string[] | null;
  competitors?: string[] | null;
  exclusions?: string[] | null;
  industries?: string[] | null;
  needTriggers?: string[] | null;
  endMarkets?: string[] | null;
  useCases?: string[] | null;
  description?: string | null;
  productOverview?: string | null;
  keywords?: string[] | null;
  companyName?: string | null;
  painPointsText?: string | null;
}): LeadFitContext {
  return {
    buyerTitles: profile.buyerTitles || [],
    roleVocabulary: profile.roleVocabulary || [],
    competitors: profile.competitors || [],
    exclusions: profile.exclusions || [],
    industries: profile.industries || [],
    needTriggers: profile.needTriggers || [],
    endMarkets: profile.endMarkets || [],
    useCases: profile.useCases || [],
    productOverview: profile.productOverview || profile.description || "",
    keywords: profile.keywords || [],
    painPointsText: profile.painPointsText || "",
    productCompanyName: profile.companyName || "",
  };
}
