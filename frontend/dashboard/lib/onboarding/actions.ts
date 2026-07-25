"use server";

// Onboarding server actions - every step reads/writes PostgreSQL and starts
// backend jobs on the Go pipeline server. The UI never owns data.

import { revalidatePath } from "next/cache";
import { getSql } from "@/lib/db/client";
import { getOnboardingContext, setOnboardingStep, type Step } from "./state";
import { MAX_WEEKLY_INVITES } from "./constants";
import { createClient } from "@/lib/supabase/server";

const GO_API_URL = process.env.GO_API_URL ?? "http://localhost:8090";

type JobStart = { job_id?: string; error?: string };

async function startGoJob(path: string, body: unknown): Promise<JobStart> {
  try {
    const res = await fetch(`${GO_API_URL}${path}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
      cache: "no-store",
    });
    const data = (await res.json()) as JobStart;
    if (!res.ok) {
      return { error: data.error ?? `backend returned ${res.status}` };
    }
    return data;
  } catch {
    return {
      error:
        "The pipeline backend is not reachable. Start it with `go run ./cmd/server` in the project root.",
    };
  }
}

// ─── Step 1 - Business understanding ─────────────────────────────────────────

export async function startBusinessAnalysis(websiteUrl: string): Promise<JobStart> {
  const ctx = await getOnboardingContext();
  if (!ctx) return { error: "Not signed in." };
  return startGoJob("/v1/business/analyze", {
    user_id: ctx.dbUserId,
    email: ctx.user.email,
    name: ctx.user.name,
    website_url: websiteUrl,
  });
}

export type BusinessProfileDraft = {
  id: string;
  name: string;
  tagline: string;
  description: string;
  website_url: string;
  industry: string;
  value_proposition: string;
  features: string[];
  competitors: string[];
  pain_points: string[];
  target_industries: string[];
  target_company_sizes: string[];
  keywords: string[];
  pricing: string[];
  social_proof: string[];
};

export async function getBusinessProfileDraft(
  profileId: string
): Promise<BusinessProfileDraft | null> {
  const sql = getSql();
  const [row] = await sql<
    {
      id: string;
      name: string;
      tagline: string | null;
      description: string | null;
      website_url: string;
      industry: string | null;
      features: unknown[];
      pricing: unknown[];
      target_customers: unknown[];
      competitors: string[];
      pain_points: string[];
      target_industries: string[];
      target_company_sizes: string[];
      keywords: string[];
    }[]
  >`
    select id, name, tagline, description, website_url, industry,
           features, pricing, target_customers, competitors, pain_points,
           target_industries, target_company_sizes, keywords
    from business_profiles where id = ${profileId}`;
  if (!row) return null;

  // Normalises a DB value that may be null, a JSON string, or a parsed array.
  const toArr = (v: unknown): unknown[] => {
    if (!v) return [];
    if (Array.isArray(v)) return v;
    if (typeof v === "string") {
      try { return JSON.parse(v) as unknown[]; } catch { return []; }
    }
    return [];
  };

  const names = (items: unknown): string[] =>
    toArr(items)
      .map((it) =>
        typeof it === "object" && it !== null && "name" in it
          ? String((it as { name: unknown }).name)
          : String(it)
      )
      .filter(Boolean);

  const pricingLabels = (items: unknown): string[] =>
    toArr(items).map((it) => {
      if (typeof it !== "object" || it === null) return String(it);
      const t = it as { name?: string; model?: string; starting_price?: string };
      return [t.name, t.model, t.starting_price].filter(Boolean).join(" · ");
    });

  const namedCustomers = (items: unknown): string[] =>
    toArr(items)
      .filter(
        (it) =>
          typeof it === "object" && it !== null && (it as { named?: boolean }).named
      )
      .map((it) => String((it as { name?: string }).name ?? ""))
      .filter(Boolean);


  return {
    id: row.id,
    name: row.name,
    tagline: row.tagline ?? "",
    description: row.description ?? "",
    website_url: row.website_url,
    industry: row.industry ?? (toArr(row.target_industries) as string[])[0] ?? "",
    value_proposition: row.tagline ?? "",
    features: names(row.features),
    competitors: toArr(row.competitors) as string[],
    pain_points: toArr(row.pain_points) as string[],
    target_industries: toArr(row.target_industries) as string[],
    target_company_sizes: toArr(row.target_company_sizes) as string[],
    keywords: toArr(row.keywords) as string[],
    pricing: pricingLabels(row.pricing),
    social_proof: namedCustomers(row.target_customers),
  };
}

export async function saveBusinessProfile(
  profileId: string,
  edits: {
    name: string;
    tagline: string;
    description: string;
    industry: string;
    features: string[];
    competitors: string[];
    pain_points: string[];
    target_industries: string[];
    target_company_sizes: string[];
    keywords: string[];
  }
): Promise<{ ok: boolean; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx) return { ok: false, error: "Not signed in." };

  const sql = getSql();
  await sql`
    update business_profiles set
      name = ${edits.name},
      tagline = ${edits.tagline},
      description = ${edits.description},
      industry = ${edits.industry},
      features = ${JSON.stringify(edits.features.map((name) => ({ name, confidence: 100 })))},
      competitors = ${edits.competitors},
      pain_points = ${edits.pain_points},
      target_industries = ${edits.target_industries},
      target_company_sizes = ${edits.target_company_sizes},
      keywords = ${edits.keywords}
    where id = ${profileId}`;

  await setOnboardingStep(ctx.dbUserId, "goals", { businessProfileId: profileId });
  return { ok: true };
}

// ─── Step 2 - Campaign goals ─────────────────────────────────────────────────

export async function startCampaignSuggestion(): Promise<JobStart> {
  const ctx = await getOnboardingContext();
  if (!ctx) return { error: "Not signed in." };
  if (!ctx.businessProfileId) return { error: "Finish the business step first." };
  return startGoJob("/v1/campaign/suggest", {
    user_id: ctx.dbUserId,
    business_profile_id: ctx.businessProfileId,
  });
}

export type CampaignAnswers = {
  name: string;
  goal: string; // meetings | pipeline | replies | revenue | relationships
  tone: string; // professional | friendly | founder | technical | direct
  priority: string; // reply_rate | meetings | pipeline | revenue
  pain_points: string[];
  objections: string[];
  /** Closed product category for competitor/partner detection (once per campaign). */
  product_category?: string;

  // ── About you ─────────────────────────────────────────────────────────────
  // These describe the person and their team, not the campaign. Targeting comes
  // from the ICP; these shape positioning — a solo founder and a 200-person
  // sales org selling the same product need different framing.
  /** Where they heard about us. Attribution only; never used for targeting. */
  q_source?: string;
  /** Their job. */
  q_role?: string;
  /** Their own team size. Not the target company size. */
  q_company_size?: string;
  /** Free text: what they want the product to do for them. */
  q_goal?: string;
};

/** Omentir's onboarding question options, kept verbatim. */
export const ONBOARDING_SOURCES = [
  "LinkedIn",
  "Google",
  "A founder friend",
  "Twitter / X",
  "YouTube",
  "Reddit",
  "Newsletter / blog",
  "Product Hunt",
  "Other",
];
export const ONBOARDING_ROLES = [
  "Founder",
  "Sales",
  "Marketing",
  "Operator",
  "Growth",
  "Agency owner",
  "Recruiter",
  "Freelancer / consultant",
  "Other",
];
export const ONBOARDING_TEAM_SIZES = [
  "Just me",
  "2-10",
  "11-50",
  "51-200",
  "201-500",
  "500+",
];

// Maps onboarding goals onto the pipeline's campaign goal enum.
const GOAL_MAP: Record<string, string> = {
  meetings: "book_demos",
  pipeline: "find_new_customers",
  replies: "find_new_customers",
  revenue: "sell_product",
  relationships: "find_partners",
};

const TONE_MAP: Record<string, string> = {
  professional: "professional",
  friendly: "friendly",
  founder: "personalized",
  technical: "consultative",
  direct: "direct",
};

export async function saveCampaignGoals(
  answers: CampaignAnswers
): Promise<{ campaignId?: string; jobId?: string; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx) return { error: "Not signed in." };
  if (!ctx.businessProfileId) return { error: "Finish the business step first." };

  const productCat = (answers.product_category || "").trim();
  if (!productCat) {
    return { error: "Pick your product category (AI fills this from your business — edit if wrong)." };
  }

  const sql = getSql();
  const answersJson = JSON.stringify({ ...answers, onboarding_goal: answers.goal });

  let campaignId = ctx.campaignId;
  if (campaignId) {
    await sql`
      update campaigns set
        business_profile_id = ${ctx.businessProfileId},
        name = ${answers.name},
        goal = ${GOAL_MAP[answers.goal] ?? "find_new_customers"},
        communication_style = ${TONE_MAP[answers.tone] ?? "professional"},
        custom_instructions = '',
        qualification_preferences = ${answersJson},
        product_category = ${productCat},
        icp = null,
        strategy = null
      where id = ${campaignId}`;
  } else {
    const [row] = await sql<{ id: string }[]>`
      insert into campaigns (
        user_id, business_profile_id, name, goal,
        communication_style, custom_instructions, qualification_preferences,
        product_category, status
      ) values (
        ${ctx.dbUserId}, ${ctx.businessProfileId}, ${answers.name},
        ${GOAL_MAP[answers.goal] ?? "find_new_customers"},
        ${TONE_MAP[answers.tone] ?? "professional"},
        '', ${answersJson}, ${productCat}, 'draft'
      ) returning id`;
    campaignId = row.id;
  }

  // Who the user is, stored once on the workspace rather than per campaign.
  // Written BEFORE the strategy job so a job failure never discards answers the
  // user already typed. Only a real answer overwrites, so re-running the goals
  // step cannot blank what was already collected.
  await sql`
    update onboarding_states set
      q_source       = coalesce(nullif(${answers.q_source ?? ""}, ''), q_source),
      q_role         = coalesce(nullif(${answers.q_role ?? ""}, ''), q_role),
      q_company_size = coalesce(nullif(${answers.q_company_size ?? ""}, ''), q_company_size),
      q_goal         = coalesce(nullif(${answers.q_goal ?? ""}, ''), q_goal)
    where user_id = ${ctx.dbUserId}`;

  const job = await startGoJob("/v1/campaign/strategy", {
    user_id: ctx.dbUserId,
    campaign_id: campaignId,
  });
  if (job.error) return { error: job.error };

  await setOnboardingStep(ctx.dbUserId, "goals", { campaignId });
  return { campaignId, jobId: job.job_id };
}

export async function finishGoalsStep(): Promise<{ ok: boolean }> {
  const ctx = await getOnboardingContext();
  if (!ctx) return { ok: false };
  await setOnboardingStep(ctx.dbUserId, "icp");
  return { ok: true };
}

export async function getCampaignStrategy(): Promise<Record<string, unknown> | null> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return null;
  const sql = getSql();
  const [row] = await sql<{ strategy: unknown }[]>`
    select strategy from campaigns where id = ${ctx.campaignId}`;
  if (!row || !row.strategy) return null;
  if (typeof row.strategy === "string") {
    try {
      return JSON.parse(row.strategy) as Record<string, unknown>;
    } catch {
      return null;
    }
  }
  return row.strategy as Record<string, unknown>;
}

// ─── Step 3 - ICP ────────────────────────────────────────────────────────────

export async function startICPGeneration(): Promise<JobStart> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return { error: "No campaign yet - finish the goals step." };
  return startGoJob("/v1/icp/generate", {
    user_id: ctx.dbUserId,
    campaign_id: ctx.campaignId,
  });
}

/** Per-industry buyer framing from ICP generation (software buyer vs pure operator). */
export type IndustryEntry = {
  industry: string;
  buyer_framing?: string;
  /** When true, company-fit requires a software/tech buyer signal beyond sector tag. */
  requires_software_buyer?: boolean;
  note?: string;
};

export type ICPDraft = {
  buyer_personas: { title: string; department?: string; seniority?: string; why?: string }[];
  job_titles: string[];
  /**
   * Who the ideal *company* sells to / serves (business model), not job titles.
   * e.g. "AI labs that train own models", "agencies building client sites".
   */
  end_markets?: string[];
  /**
   * Company conditions that make them a real product buyer (need trigger).
   * e.g. "trains or hosts own models (GPU)", "builds websites for clients".
   * Title match alone is not enough when these are set.
   */
  need_triggers?: string[];
  /** Short sector labels for Clay filters (e.g. "Financial Services"). */
  industries: string[];
  /** Structured industry metadata (vendor vs operator / software buyer). Optional. */
  industry_entries?: IndustryEntry[];
  company_sizes: string[];
  company_types: string[];
  regions: string[];
  exclusions: string[];
  /** Same-category competitors — never treat as leads. */
  competitors: string[];
  keywords: string[];
  buying_signals: string[];
  /** Strategic job-change window; product default 150 days. */
  job_change_max_days?: number;

  // ── People discovery ──────────────────────────────────────────────────────
  // The fields above gate which *companies* qualify. These decide which
  // *people* the LinkedIn search actually goes and finds, and are tuned for
  // recall — the company gates above are what remove wrong-fit.

  /** 3-6 persona summaries: economic buyer, day-to-day owner, champion. */
  target_buyers?: string[];
  /**
   * 8-15 real LinkedIn job titles for people whose job needs the product,
   * including seniority variants. Wider than job_titles (4-8 budget holders):
   * a narrow list is the main reason a people search returns nobody.
   */
  buyer_titles?: string[];
  /** 4-8 pain phrases written the way a prospect posts them on LinkedIn. */
  pain_points?: string[];
  /** 8-14 LinkedIn people-search phrases, 1-3 words each. */
  search_keywords?: string[];
  // employee_min/max removed — size is company_sizes only (SMB / Mid / Enterprise).
};

const VAGUE_REGIONS = new Set([
  "global",
  "worldwide",
  "anywhere",
  "all",
  "world",
  "international",
  "",
]);

/** Client-side ICP gate aligned with campaign.Validate (discovery-ready). */
function validateICPDraft(icp: ICPDraft): string | null {
  if (!icp.job_titles?.length) {
    return "Add at least one buyer job title (required for job-change leads).";
  }
  const realTriggers = (icp.need_triggers ?? []).filter(
    (t) => t.trim() && !/edit:|add concrete/i.test(t),
  );
  if (!realTriggers.length) {
    return "Add at least one need trigger (company condition that creates demand — not a job title).";
  }
  const realMarkets = (icp.end_markets ?? []).filter((t) => t.trim());
  if (!realMarkets.length) {
    return "Add at least one end market (who the ideal company sells to / their business model).";
  }
  if (!icp.industries?.length) {
    return "Add at least one industry.";
  }
  if (!icp.regions?.length) {
    return "Add at least one concrete region (e.g. United States) - not empty.";
  }
  const onlyVague = icp.regions.every((r) =>
    VAGUE_REGIONS.has(String(r).trim().toLowerCase())
  );
  if (onlyVague) {
    return "Regions must be concrete countries (e.g. United States), not only Global.";
  }
  if (!(icp.company_sizes?.length > 0)) {
    return "Add at least one company size (SMB, Mid Market, or Enterprise).";
  }
  const days = icp.job_change_max_days ?? 150;
  if (days < 1 || days > 365) {
    return "job_change_max_days must be between 1 and 365 (default 150).";
  }
  return null;
}

export async function getICPDraft(): Promise<ICPDraft | null> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return null;
  const sql = getSql();
  // If icp was double-encoded as a jsonb string, unwrap once so need_triggers show.
  const [row] = await sql<{ icp: unknown }[]>`
    select case
      when jsonb_typeof(icp) = 'string' then (icp #>> '{}')::jsonb
      else icp
    end as icp
    from campaigns where id = ${ctx.campaignId}`;
  if (!row || !row.icp) return null;
  let draft: ICPDraft | null = null;
  if (typeof row.icp === "string") {
    try {
      draft = JSON.parse(row.icp) as ICPDraft;
    } catch {
      return null;
    }
  } else {
    draft = row.icp as ICPDraft;
  }
  if (draft) {
    // Legacy fields — size is company_sizes labels only.
    delete (draft as { employee_min?: number }).employee_min;
    delete (draft as { employee_max?: number }).employee_max;
  }
  return draft;
}

export async function saveICP(
  icp: ICPDraft
): Promise<{ jobId?: string; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return { error: "No campaign yet." };

  // Harden ICP before discovery use (titles, geo, size, 150d window).
  // Strip legacy employee_min/max — size is market labels only.
  const { employee_min: _emin, employee_max: _emax, ...rest } = icp as ICPDraft & {
    employee_min?: number;
    employee_max?: number;
  };
  const normalized: ICPDraft = {
    ...rest,
    job_change_max_days: icp.job_change_max_days ?? 150,
    end_markets: icp.end_markets ?? [],
    need_triggers: icp.need_triggers ?? [],
    competitors: icp.competitors ?? [],
    target_buyers: icp.target_buyers ?? [],
    buyer_titles: icp.buyer_titles ?? [],
    pain_points: icp.pain_points ?? [],
    search_keywords: icp.search_keywords ?? [],
    buying_signals:
      icp.buying_signals?.length > 0
        ? icp.buying_signals
        : ["job_change", "hiring"],
  };
  const gate = validateICPDraft(normalized);
  if (gate) return { error: gate };

  const sql = getSql();
  // Use sql.json() so jsonb is stored as an object — JSON.stringify alone becomes
  // a jsonb *string* and discovery cannot read need_triggers/end_markets.
  await sql`
    update campaigns set
      icp = ${sql.json(normalized)},
      industries = ${normalized.industries},
      countries = ${normalized.regions},
      company_sizes = ${normalized.company_sizes},
      decision_maker_roles = ${normalized.job_titles},
      buying_signals = ${normalized.buying_signals},
      -- Positive intent-signal seeds: competitor LinkedIn pages whose post
      -- engagers are high-intent leads, and pain-point phrases whose public
      -- posters are high-intent leads. (Competitors are ALSO kept in exclusions
      -- below so they're never contacted as buyers.)
      competitor_urls = ${normalized.competitors},
      pain_keywords = ${normalized.keywords},
      exclusions = ${sql.json({
        companies: normalized.competitors,
        keywords: normalized.exclusions,
      })}
    where id = ${ctx.campaignId}`;

  // Clear only onboarding job rows — never wipe existing Contacts / companies.
  // Discovery appends new people and skips LinkedIn URL duplicates.
  await sql`delete from onboarding_jobs where campaign_id = ${ctx.campaignId}`;

  // Auto-build search plan from ICP (no separate Plan review step).
  const roles = normalized.job_titles.map((title) => ({ title, priority: "high" }));
  const signals = (normalized.buying_signals ?? []).map((label) => ({
    label,
    weight: 70,
  }));
  const exclusions = {
    companies: normalized.competitors ?? [],
    keywords: normalized.exclusions ?? [],
  };
  const rawPlan = {
    target_industries: normalized.industries,
    search_regions: normalized.regions,
    target_company_sizes: normalized.company_sizes,
    decision_maker_roles: roles,
    buying_signals: signals,
    excluded_companies: exclusions.companies,
    excluded_keywords: exclusions.keywords,
  };
  try {
    await sql`
      insert into lead_search_plans (
        campaign_id, plan_key, generator, strategy,
        search_regions, target_industries, target_company_sizes,
        decision_maker_roles, buying_signals, exclusions, raw
      ) values (
        ${ctx.campaignId},
        'icp-auto',
        'icp',
        'Search plan from your ICP',
        ${normalized.regions},
        ${normalized.industries},
        ${normalized.company_sizes},
        ${sql.json(roles)},
        ${sql.json(signals)},
        ${sql.json(exclusions)},
        ${sql.json(rawPlan)}
      )
      on conflict (campaign_id, plan_key) do update set
        strategy = excluded.strategy,
        search_regions = excluded.search_regions,
        target_industries = excluded.target_industries,
        target_company_sizes = excluded.target_company_sizes,
        decision_maker_roles = excluded.decision_maker_roles,
        buying_signals = excluded.buying_signals,
        exclusions = excluded.exclusions,
        raw = excluded.raw,
        updated_at = now()`;
  } catch (err: any) {
    return { error: `Could not build search plan from ICP: ${err.message}` };
  }

  // Optional AI plan enrichment in the background (does not block the user).
  void startGoJob("/v1/plan/generate", {
    user_id: ctx.dbUserId,
    campaign_id: ctx.campaignId,
  });

  await setOnboardingStep(ctx.dbUserId, "launch");
  return {};
}

// ─── Step 4 - Lead planner ───────────────────────────────────────────────────

export type PlanDraft = {
  id: string;
  strategy: string;
  target_industries: string[];
  search_regions: string[];
  target_company_sizes: string[];
  roles: string[];
  signals: string[];
  competitors: string[];
  negative_filters: string[];
  exclusions: string[];
  queries: { query: string; source?: string; priority?: string }[];
  max_companies: number;
};

function parseJsonArray<T>(val: unknown): T[] {
  if (!val) return [];
  if (Array.isArray(val)) return val as T[];
  if (typeof val === "string") {
    try {
      const parsed = JSON.parse(val);
      if (Array.isArray(parsed)) return parsed as T[];
    } catch {}
  }
  return [];
}

function parseJsonObject(val: unknown): Record<string, any> {
  if (!val) return {};
  if (typeof val === "object" && val !== null && !Array.isArray(val)) return val as Record<string, any>;
  if (typeof val === "string") {
    try {
      const parsed = JSON.parse(val);
      if (typeof parsed === "object" && parsed !== null && !Array.isArray(parsed)) return parsed;
    } catch {}
  }
  return {};
}

export async function getPlanDraft(): Promise<PlanDraft | null> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return null;
  const sql = getSql();
  const [row] = await sql<
    {
      id: string;
      strategy: string | null;
      target_industries: string[];
      search_regions: string[];
      target_company_sizes: string[];
      decision_maker_roles: unknown;
      buying_signals: unknown;
      search_queries: unknown;
      exclusions: unknown;
      max_companies: number | null;
      raw: { excluded_keywords?: string[] } | null;
    }[]
  >`
    select id, strategy, target_industries, search_regions, target_company_sizes,
           decision_maker_roles, buying_signals, search_queries, exclusions,
           max_companies, raw
    from lead_search_plans
    where campaign_id = ${ctx.campaignId}
    order by updated_at desc limit 1`;
  if (!row) return null;

  const excl = parseJsonObject(row.exclusions);
  const roles = parseJsonArray<{ title?: string }>(row.decision_maker_roles);
  const signals = parseJsonArray<{ label?: string }>(row.buying_signals);
  const queries = parseJsonArray<{ query?: string; source?: string; priority?: string }>(row.search_queries);

  return {
    id: row.id,
    strategy: row.strategy ?? "",
    target_industries: row.target_industries ?? [],
    search_regions: row.search_regions ?? [],
    target_company_sizes: row.target_company_sizes ?? [],
    roles: roles.map((r) => r.title ?? "").filter(Boolean),
    signals: signals.map((s) => s.label ?? "").filter(Boolean),
    competitors: (excl.companies as string[]) ?? [],
    negative_filters: (excl.keywords as string[]) ?? [],
    exclusions: (excl.industries as string[]) ?? [],
    queries: queries
      .map((q) => ({ query: q.query ?? "", source: q.source, priority: q.priority }))
      .filter((q) => q.query),
    max_companies: row.max_companies ?? 0,
  };
}

export async function savePlan(
  planId: string,
  edits: {
    target_industries: string[];
    search_regions: string[];
    target_company_sizes: string[];
    roles: string[];
    signals: string[];
    competitors: string[];
    negative_filters: string[];
    exclusions: string[];
  }
): Promise<{ jobId?: string; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return { error: "No campaign yet." };

  const sql = getSql();
  const roles = edits.roles.map((title) => ({ title, priority: "high" }));
  const signals = edits.signals.map((label) => ({ label, weight: 70 }));
  const exclusions = {
    industries: edits.exclusions,
    companies: edits.competitors,
    keywords: edits.negative_filters,
  };
  let planRow: { raw: unknown } | undefined;
  try {
    [planRow] = await sql<{ raw: unknown }[]>`
      select raw from lead_search_plans where id = ${planId}`;
  } catch (err: any) {
    return { error: `Could not load the plan: ${err.message}` };
  }
  if (!planRow) {
    return { error: "Plan not found - regenerate it from the ICP step." };
  }

  let rawObj: any = {};
  if (planRow && planRow.raw) {
    if (typeof planRow.raw === "string") {
      try {
        rawObj = JSON.parse(planRow.raw);
      } catch {}
    } else if (typeof planRow.raw === "object" && planRow.raw !== null) {
      rawObj = planRow.raw;
    }
  }

  // Update rawObj fields with native arrays
  rawObj.target_industries = edits.target_industries;
  rawObj.search_regions = edits.search_regions;
  rawObj.target_company_sizes = edits.target_company_sizes;
  rawObj.decision_maker_roles = roles;
  rawObj.buying_signals = signals;
  rawObj.excluded_companies = edits.competitors;
  rawObj.excluded_keywords = edits.negative_filters;
  rawObj.excluded_industries = edits.exclusions;

  // decision_maker_roles / buying_signals / exclusions / raw are jsonb columns.
  // They must be wrapped with sql.json() so the driver encodes them as a single
  // JSON value: a bare JS array would be sent as a Postgres array (type mismatch)
  // and a JSON *string* would be double-encoded (stored as a quoted string),
  // both of which leave the Go discovery job unable to parse the plan. text[]
  // columns (industries/regions/sizes) stay as native arrays.
  try {
    await sql`
      update lead_search_plans set
        target_industries = ${edits.target_industries},
        search_regions = ${edits.search_regions},
        target_company_sizes = ${edits.target_company_sizes},
        decision_maker_roles = ${sql.json(roles)},
        buying_signals = ${sql.json(signals)},
        exclusions = ${sql.json(exclusions)},
        raw = ${sql.json(rawObj)}
      where id = ${planId}`;
  } catch (err: any) {
    return { error: `Could not save the plan: ${err.message}` };
  }

  // Plan approved - do not wipe Contacts. Discovery appends + dedupes by LinkedIn.
  await sql`delete from onboarding_jobs where campaign_id = ${ctx.campaignId}`;

  // Skip LinkedIn cookie step - go straight to launch.
  await setOnboardingStep(ctx.dbUserId, "launch");
  return {};
}

/** Normalize pasted li_at (quotes, li_at= prefix, accidental newlines/spaces). */
function normalizeLinkedInCookie(raw: string): string {
  let v = (raw ?? "").trim();
  if (
    (v.startsWith('"') && v.endsWith('"')) ||
    (v.startsWith("'") && v.endsWith("'"))
  ) {
    v = v.slice(1, -1).trim();
  }
  if (/^li_at\s*=/i.test(v)) {
    v = v.replace(/^li_at\s*=/i, "").trim();
  }
  // Bad multi-line paste from DevTools - keep token only.
  v = v.replace(/\s+/g, "");
  return v;
}

function maskCookieHint(liAt: string): string {
  const v = (liAt ?? "").trim();
  if (!v) return "";
  if (v.length > 12) return `${v.slice(0, 6)}…${v.slice(-4)}`;
  return "•••• saved";
}

function validateLinkedInCookie(liAt: string): string | null {
  const v = normalizeLinkedInCookie(liAt);
  if (!v) return "Paste your LinkedIn li_at cookie.";
  if (v.length < 40) return "That li_at value looks too short - paste the full cookie.";
  // Real LinkedIn li_at cookies are long base64-ish tokens (often start with AQED…).
  if (/\s/.test(v)) return "li_at should be a single cookie value with no spaces.";
  return null;
}

// connectLinkedInAccount saves the user's single LinkedIn session (li_at) and
// advances to launch. No discovery preview job is started - the Watcher picks
// up watcher_jobs registered at launch (docs/new_arc.md).
export async function connectLinkedInAccount(input: {
  liAt?: string;
  email?: string;
}): Promise<{ error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return { error: "No campaign yet." };

  const sql = getSql();
  const liAt = normalizeLinkedInCookie(input.liAt ?? "");
  const email = (input.email ?? "").trim();

  // Allow continue with previously saved cookie when the form leaves li_at blank.
  if (!liAt) {
    const [row] = await sql<{ linkedin_li_at: string | null }[]>`
      select linkedin_li_at from onboarding_states where user_id = ${ctx.dbUserId}`;
    if (!row?.linkedin_li_at) {
      return { error: "Paste your LinkedIn li_at cookie to connect one account." };
    }
  } else {
    const bad = validateLinkedInCookie(liAt);
    if (bad) return { error: bad };
    await sql`
      update onboarding_states set
        linkedin_li_at = ${liAt},
        linkedin_email = coalesce(nullif(${email}, ''), linkedin_email)
      where user_id = ${ctx.dbUserId}`;
  }
  if (email) {
    await sql`
      update onboarding_states set linkedin_email = ${email}
      where user_id = ${ctx.dbUserId}`;
  }

  await setOnboardingStep(ctx.dbUserId, "launch");
  return {};
}

export type LinkedInSenderStatus = {
  connected: boolean;
  email: string;
  /** Masked account hint when connected (never full secret / Unipile id). */
  cookieHint: string;
  /** True when connected via platform Unipile Hosted Auth (preferred). */
  viaUnipile?: boolean;
};

/** Agent Settings LinkedIn status - Hosted Auth preferred over legacy cookie. */
export async function getLinkedInSenderStatus(): Promise<LinkedInSenderStatus> {
  const empty: LinkedInSenderStatus = { connected: false, email: "", cookieHint: "" };
  try {
    const ctx = await getOnboardingContext();
    if (!ctx?.dbUserId) return empty;
    const sql = getSql();
    const [row] = await sql<{
      linkedin_li_at: string | null;
      linkedin_email: string | null;
      unipile_account_id: string | null;
    }[]>`
      select linkedin_li_at, linkedin_email, unipile_account_id from onboarding_states
      where user_id = ${ctx.dbUserId}::uuid`;
    const liAt = (row?.linkedin_li_at ?? "").trim();
    const email = (row?.linkedin_email ?? "").trim();
    const unipile = (row?.unipile_account_id ?? "").trim();
    if (unipile) {
      const hint =
        unipile.length > 6 ? `${unipile.slice(0, 3)}…${unipile.slice(-3)}` : "••••";
      return { connected: true, email, cookieHint: hint, viaUnipile: true };
    }
    if (!liAt) return { connected: false, email, cookieHint: "" };
    return { connected: true, email, cookieHint: maskCookieHint(liAt), viaUnipile: false };
  } catch {
    return empty;
  }
}

/**
 * Start platform Unipile Hosted Auth - user only logs into LinkedIn.
 * They never create a Unipile account or paste API keys.
 */
export async function startLinkedInConnect(opts?: {
  successPath?: string;
  failurePath?: string;
  /** IANA timezone from the user's browser (required for per-user work hours). */
  timezone?: string;
  /** Optional ISO-3166 alpha-2 for Unipile residential proxy near the user. */
  country?: string;
}): Promise<{ ok: boolean; url?: string; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return { ok: false, error: "Not signed in." };

  const appUrl = (process.env.NEXT_PUBLIC_APP_URL || process.env.APP_URL || "").replace(/\/$/, "");
  const success =
    opts?.successPath?.startsWith("http")
      ? opts.successPath
      : `${appUrl}${opts?.successPath || "/agents?linkedin=connected"}`;
  const failure =
    opts?.failurePath?.startsWith("http")
      ? opts.failurePath
      : `${appUrl}${opts?.failurePath || "/agents?linkedin=failed"}`;

  try {
    const res = await fetch(`${GO_API_URL}/v1/linkedin/connect/link`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        user_id: ctx.dbUserId,
        success_url: success || undefined,
        failure_url: failure || undefined,
        // Per-user only - never a global product timezone.
        timezone: (opts?.timezone || "").trim() || undefined,
        country: (opts?.country || "").trim().toUpperCase().slice(0, 2) || undefined,
      }),
      cache: "no-store",
    });
    const data = (await res.json()) as { url?: string; error?: string };
    if (!res.ok || !data.url) {
      return {
        ok: false,
        error:
          data.error ||
          "Could not start LinkedIn connect. Ensure the server has UNIPILE_API_KEY + UNIPILE_DSN.",
      };
    }
    return { ok: true, url: data.url };
  } catch {
    return {
      ok: false,
      error: "Pipeline backend unreachable. Start with `go run ./cmd/server`.",
    };
  }
}

/**
 * Update the workspace LinkedIn account used for discovery (voyagerwatcher)
 * and outreach.
 *
 * - Email can be changed alone (label) when a cookie is already saved.
 * - New li_at is required only when connecting the first time or replacing the session.
 * - Returns the row actually written (source of truth) so the UI cannot fall back
 *   to a stale parent prop after save.
 */
export async function updateLinkedInAccount(input: {
  email: string;
  liAt?: string;
}): Promise<{
  ok: boolean;
  error?: string;
  email?: string;
  connected?: boolean;
  cookieHint?: string;
}> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return { ok: false, error: "Not signed in." };

  const email = (input.email ?? "").trim().toLowerCase();
  const liAt = normalizeLinkedInCookie(input.liAt ?? "");

  if (!email || !email.includes("@")) {
    return { ok: false, error: "Enter the LinkedIn account email (label for this sender)." };
  }

  const sql = getSql();
  const [existing] = await sql<{ linkedin_li_at: string | null }[]>`
    select linkedin_li_at from onboarding_states
    where user_id = ${ctx.dbUserId}::uuid`;
  if (!existing) {
    return { ok: false, error: "Onboarding row missing - refresh and try again." };
  }
  const haveCookie = !!(existing.linkedin_li_at ?? "").trim();

  let saved:
    | { linkedin_li_at: string | null; linkedin_email: string | null }
    | undefined;

  if (liAt) {
    const bad = validateLinkedInCookie(liAt);
    if (bad) return { ok: false, error: bad };
    const rows = await sql<{ linkedin_li_at: string | null; linkedin_email: string | null }[]>`
      update onboarding_states set
        linkedin_li_at = ${liAt},
        linkedin_email = ${email},
        updated_at = now()
      where user_id = ${ctx.dbUserId}::uuid
      returning linkedin_li_at, linkedin_email`;
    saved = rows[0];
  } else if (haveCookie) {
    // Email-only update - keep existing session cookie.
    const rows = await sql<{ linkedin_li_at: string | null; linkedin_email: string | null }[]>`
      update onboarding_states set
        linkedin_email = ${email},
        updated_at = now()
      where user_id = ${ctx.dbUserId}::uuid
      returning linkedin_li_at, linkedin_email`;
    saved = rows[0];
  } else {
    return {
      ok: false,
      error: "Paste your LinkedIn li_at cookie to connect (required the first time).",
    };
  }

  if (!saved) {
    return { ok: false, error: "Save failed - no row updated. Refresh and try again." };
  }

  const savedLi = (saved.linkedin_li_at ?? "").trim();
  const savedEmail = (saved.linkedin_email ?? "").trim();
  if (savedEmail.toLowerCase() !== email) {
    return {
      ok: false,
      error: "Email did not persist - please try again.",
    };
  }
  if (liAt && savedLi !== liAt) {
    return {
      ok: false,
      error: "Cookie did not persist - please paste li_at again.",
    };
  }

  revalidatePath("/settings");
  revalidatePath("/agents");
  revalidatePath("/dashboard");
  revalidatePath("/agents", "layout");
  if (ctx.campaignId) {
    // Agent detail pages cache agent.settings.linkedinAccount from onboarding.
    revalidatePath("/agents", "page");
  }

  return {
    ok: true,
    email: savedEmail,
    connected: savedLi.length > 0,
    cookieHint: maskCookieHint(savedLi) || (savedLi ? "•••• saved" : ""),
  };
}

/** Disconnect LinkedIn (clears Unipile binding + legacy cookie). */
export async function disconnectLinkedInAccount(): Promise<{ ok: boolean; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return { ok: false, error: "Not signed in." };

  // Prefer Go path so unipile_account_id is cleared with the same code as the API.
  try {
    await fetch(`${GO_API_URL}/v1/linkedin/disconnect`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ user_id: ctx.dbUserId }),
      cache: "no-store",
    });
  } catch {
    /* fall through to local SQL */
  }

  const sql = getSql();
  const rows = await sql`
    update onboarding_states set
      linkedin_li_at = null,
      linkedin_email = null,
      unipile_account_id = null,
      unipile_connected_at = null,
      updated_at = now()
    where user_id = ${ctx.dbUserId}::uuid
    returning user_id`;
  if (rows.length === 0) {
    return { ok: false, error: "Nothing to disconnect." };
  }
  revalidatePath("/settings");
  revalidatePath("/agents");
  revalidatePath("/dashboard");
  revalidatePath("/agents", "layout");
  return { ok: true };
}

// registerWatcherJobs seeds watcher_jobs from campaign ICP (legacy path).
// Discovery at launch already seeds job-change + Matches your ICP.
export async function registerWatcherJobs(): Promise<{ count: number; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return { count: 0, error: "No campaign yet." };

  const sql = getSql();
  const [camp] = await sql<
    {
      competitor_urls: string[] | null;
      pain_keywords: string[] | null;
      decision_maker_roles: string[] | null;
      industries: string[] | null;
      countries: string[] | null;
      company_sizes: string[] | null;
      icp: unknown;
    }[]
  >`
    select competitor_urls, pain_keywords, decision_maker_roles,
           industries, countries, company_sizes, icp
    from campaigns where id = ${ctx.campaignId}`;

  const competitors = camp?.competitor_urls ?? [];
  const keywords = (camp?.pain_keywords ?? []).slice(0, 5); // cap for cost/volume
  const titles = (camp?.decision_maker_roles ?? []).slice(0, 6);
  const industries = camp?.industries ?? [];
  const locations = camp?.countries ?? [];
  const sizes = camp?.company_sizes ?? [];

  let jobChangeDays = 150;
  if (camp?.icp && typeof camp.icp === "object" && camp.icp !== null) {
    const d = camp.icp as { job_change_max_days?: number };
    if (d.job_change_max_days && d.job_change_max_days > 0) {
      jobChangeDays = d.job_change_max_days;
    }
  }

  const payload = {
    icp_titles: titles,
    icp_industries: industries,
    icp_locations: locations,
    icp_sizes: sizes,
    job_change_max_days: jobChangeDays,
  };

  // Clear prior pending jobs for this campaign so re-launch is idempotent-ish.
  await sql`
    delete from watcher_jobs
    where campaign_id = ${ctx.campaignId} and status in ('pending', 'active')`;

  let count = 0;

  // 1) Job change - one job per top title (discovery already seeded a batch at launch).
  for (const title of titles.slice(0, 4)) {
    if (!title?.trim()) continue;
    await sql`
      insert into watcher_jobs (campaign_id, job_kind, target_keyword, status, payload)
      values (
        ${ctx.campaignId},
        'job_change',
        ${title.trim()},
        'pending',
        ${JSON.stringify(payload)}
      )`;
    count++;
  }

  // 2) Hiring
  for (const title of titles.slice(0, 3)) {
    if (!title?.trim()) continue;
    await sql`
      insert into watcher_jobs (campaign_id, job_kind, target_keyword, status, payload)
      values (
        ${ctx.campaignId},
        'hiring',
        ${title.trim()},
        'pending',
        ${JSON.stringify(payload)}
      )`;
    count++;
  }

  // 3) Competitor engagement (cap 3 company pages)
  for (const u of competitors.slice(0, 3)) {
    if (!u?.trim()) continue;
    await sql`
      insert into watcher_jobs (campaign_id, job_kind, target_url, status, payload)
      values (
        ${ctx.campaignId},
        'competitor_posts',
        ${u.trim()},
        'pending',
        ${JSON.stringify(payload)}
      )`;
    count++;
  }

  // Optional pain keywords (secondary volume)
  for (const kw of keywords.slice(0, 3)) {
    if (!kw?.trim()) continue;
    await sql`
      insert into watcher_jobs (campaign_id, job_kind, target_keyword, status, payload)
      values (
        ${ctx.campaignId},
        'pain_keywords',
        ${kw.trim()},
        'pending',
        ${JSON.stringify(payload)}
      )`;
    count++;
  }

  return { count };
}

/** @deprecated discovery preview removed - kept as alias for any stale imports */
export async function enableOutreachAndPreview(): Promise<{
  jobId?: string;
  error?: string;
}> {
  const res = await connectLinkedInAccount({});
  if (res.error) return { error: res.error };
  return {};
}



// Re-runs the fast preview pass - used to recover from a failed preview without
// walking back through the plan + LinkedIn steps.
export async function startPreviewDiscovery(): Promise<JobStart> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return { error: "No campaign yet." };

  const sql = getSql();
  await sql`delete from onboarding_jobs where campaign_id = ${ctx.campaignId} and kind = 'discovery_preview'`;

  return startGoJob("/v1/discovery/run", {
    user_id: ctx.dbUserId,
    campaign_id: ctx.campaignId,
    preview: true,
    max_queries: 5,
    max_companies: 10,
  });
}

// Starts the full discovery run after the user reviews the preview. Every query
// runs against the full company budget; results upsert over the preview leads.
export async function startFullDiscovery(): Promise<JobStart> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return { error: "No campaign yet." };
  return startGoJob("/v1/discovery/run", {
    user_id: ctx.dbUserId,
    campaign_id: ctx.campaignId,
  });
}

// Called when the dashboard detects ?resume=1 (user signed in again after
// signing out mid-discovery). Checks if a full discovery already ran for
// the campaign; if not, starts one so remaining queries execute automatically.
export async function resumeDiscoveryIfNeeded(): Promise<JobStart> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return { error: "No campaign found." };
  const sql = getSql();

  // Check if a non-preview discovery job already succeeded for this campaign.
  const [existing] = await sql<{ id: string; status: string }[]>`
    select id, status from onboarding_jobs
    where campaign_id = ${ctx.campaignId}
      and kind = 'discovery'
      and status in ('running', 'done')
    order by created_at desc
    limit 1`;

  if (existing?.status === "done") {
    // Full discovery already completed - no need to re-run.
    return { job_id: existing.id };
  }
  if (existing?.status === "running") {
    // Already in progress - return the running job so the widget can track it.
    return { job_id: existing.id };
  }

  // No full run yet - fire one now with all queries.
  return startGoJob("/v1/discovery/run", {
    user_id: ctx.dbUserId,
    campaign_id: ctx.campaignId,
  });
}

// ─── Step 5 - Discovery review ───────────────────────────────────────────────

export type DiscoveryReview = {
  summary: { companies: number; people: number; qualified: number; hot_leads: number };
  opportunities: {
    company_id: string;
    name: string;
    industry: string;
    location: string;
    employee_count: string;
    decision: string;
    overall_score: number | null;
    reasoning: string;
    signal: string;
    best_contact: string;
    best_contact_title: string;
    best_contact_linkedin: string;
    status: string;
  }[];
};

// One provider-neutral signal as persisted on people.signals (jsonb). Go marshals
// the struct field names verbatim, so keys are lowercase (kind, label), but we
// handle PascalCase as well for safety.
type PersonSignal = {
  kind?: string;
  Kind?: string;
  label?: string;
  Label?: string;
  text?: string;
  Text?: string;
};

// Derive the clean, standardized SIGNAL label shown in discovery - the same two
// framings the dashboard uses. Gated on the contact's REAL signals:
//   • verified recent job change (join language / role-start window)
//   • otherwise an ICP-matched, active contact → LinkedIn activity
function deriveContactSignal(signals: unknown): string {
  const list: PersonSignal[] = Array.isArray(signals) ? signals : [];
  const find = (kind: string) =>
    list.find((s) => (s?.kind ?? s?.Kind) === kind);

  // Priority: real buying triggers first (freshest intent), then Matches your ICP.
  const jc = find("job_change");
  if (jc) return "Strategic window: job change under 150 days";
  if (find("hiring") || find("icp_match")) return "Matches your ICP";
  return "Matches your ICP";
}

export async function getDiscoveryReview(limit = 4): Promise<DiscoveryReview | null> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return null;
  const sql = getSql();

  const [summary] = await sql<
    { companies: number; people: number; qualified: number; hot_leads: number }[]
  >`
    select
      (select count(*)::int from companies where campaign_id = ${ctx.campaignId}) as companies,
      (select count(*)::int from people where campaign_id = ${ctx.campaignId}) as people,
      (select count(*)::int from qualifications
        where campaign_id = ${ctx.campaignId}
          and upper(decision) in ('QUALIFIED', 'HOT_LEAD')) as qualified,
      (select count(*)::int from qualifications
        where campaign_id = ${ctx.campaignId} and upper(decision) = 'HOT_LEAD') as hot_leads`;

  // distinct on (company): keep the single best qualification per company so the
  // same company (and its contact) never appears twice - even if both the preview
  // and full run produced a qualification row for it. Then take the top N.
  const rows = await sql<
    (Omit<DiscoveryReview["opportunities"][number], "signal"> & {
      contact_signals: unknown;
    })[]
  >`
    select * from (
      select distinct on (c.id)
             c.id as company_id, c.name, coalesce(c.industry, '') as industry,
             coalesce(c.headquarters, '') as location,
             coalesce(c.employee_count, '') as employee_count,
             q.decision, q.overall_score,
             coalesce(q.reasoning, '') as reasoning,
             coalesce(p.signals, '[]'::jsonb) as contact_signals,
             coalesce(p.name, '') as best_contact,
             coalesce(p.title, '') as best_contact_title,
             coalesce(p.linkedin_url, '') as best_contact_linkedin,
             c.status
      from qualifications q
      join companies c on c.id = q.company_id
      left join people p on p.id = q.best_contact_id
      where q.campaign_id = ${ctx.campaignId}
        and upper(coalesce(q.decision, '')) <> 'REJECT'
      order by c.id, (upper(q.decision) = 'HOT_LEAD') desc, q.overall_score desc nulls last
    ) t
    order by (t.best_contact <> '') desc, (upper(t.decision) = 'HOT_LEAD') desc,
             t.overall_score desc nulls last
    limit ${limit}`;

  // Turn each best contact's real signals into the clean SIGNAL label.
  const opportunities: DiscoveryReview["opportunities"] = rows.map(
    ({ contact_signals, ...o }) => ({
      ...o,
      signal: deriveContactSignal(contact_signals),
    })
  );

  return { summary, opportunities };
}

export async function getCampaignName(): Promise<string> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return "Lead Gen";
  const sql = getSql();
  const [row] = await sql<{ name: string | null }[]>`
    select name from campaigns where id = ${ctx.campaignId}`;
  return row?.name?.trim() || "Lead Gen";
}

export async function setCompanyDecision(
  companyId: string,
  accept: boolean
): Promise<{ ok: boolean }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return { ok: false };
  const sql = getSql();
  await sql`
    update companies
    set status = ${accept ? "qualified" : "not_a_fit"}
    where id = ${companyId} and campaign_id = ${ctx.campaignId}`;
  return { ok: true };
}

export async function finishDiscoveryStep(): Promise<{ ok: boolean }> {
  const ctx = await getOnboardingContext();
  if (!ctx) return { ok: false };
  await setOnboardingStep(ctx.dbUserId, "launch");
  return { ok: true };
}

// ─── Step 4 - Agent launch ───────────────────────────────────────────────────

export async function startAgentLaunch(
  agentName: string
): Promise<JobStart & { agentId?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return { error: "No campaign yet." };
  const sql = getSql();
  const name = agentName.trim() || "GTM Agent";
  await sql`update campaigns set status = 'active' where id = ${ctx.campaignId}`;

  // Create/refresh the agent row immediately so the UI can open the workspace
  // while discovery continues in the background.
  const [agent] = await sql<{ id: string }[]>`
    insert into agents (
      campaign_id, name, status, last_run_at,
      companies_processed, contacts_found, qualified_count,
      drafts_generated, replies_count, meetings_count
    ) values (
      ${ctx.campaignId}, ${name}, 'running', now(),
      0, 0, 0, 0, 0, 0
    )
    on conflict (campaign_id) do update set
      name = excluded.name,
      status = 'running',
      last_run_at = now()
    returning id`;

  // Discovery-only path - do not seed Voyager/Watcher jobs.
  // LinkedIn is only used later for invite + message (Agent Settings connect).
  const job = await startGoJob("/v1/agent/launch", {
    user_id: ctx.dbUserId,
    campaign_id: ctx.campaignId,
    agent_name: name,
  });
  if (job.error) return { error: job.error };
  return { ...job, agentId: agent?.id };
}

export async function completeOnboarding(): Promise<{ ok: boolean }> {
  const ctx = await getOnboardingContext();
  if (!ctx) return { ok: false };
  await setOnboardingStep(ctx.dbUserId, "done");
  return { ok: true };
}

// ─── Job polling + resume ────────────────────────────────────────────────────

export type JobView = {
  id: string;
  kind: string;
  status: "queued" | "running" | "done" | "error";
  stage: string;
  stage_label: string;
  progress: number;
  stages: { key: string; label: string; status: string }[];
  result: Record<string, unknown> | null;
  error: string;
};

export async function getJob(jobId: string): Promise<JobView | null> {
  const sql = getSql();
  const [row] = await sql<
    {
      id: string;
      kind: string;
      status: JobView["status"];
      stage: string | null;
      stage_label: string | null;
      progress: number;
      stages: JobView["stages"];
      result: Record<string, unknown> | null;
      error: string | null;
    }[]
  >`
    select id, kind, status, stage, stage_label, progress, stages, result, error
    from onboarding_jobs where id = ${jobId}`;
  if (!row) return null;
  return {
    id: row.id,
    kind: row.kind,
    status: row.status,
    stage: row.stage ?? "",
    stage_label: row.stage_label ?? "",
    progress: row.progress,
    stages: row.stages ?? [],
    result: row.result,
    error: row.error ?? "",
  };
}

// Latest job of a kind for the current user - lets a refreshed page resume
// polling a still-running backend task.
export async function getLatestJob(kind: string): Promise<JobView | null> {
  const ctx = await getOnboardingContext();
  if (!ctx) return null;
  const sql = getSql();
  const [row] = await sql<{ id: string }[]>`
    select id from onboarding_jobs
    where user_id = ${ctx.dbUserId} and kind = ${kind}
    order by created_at desc limit 1`;
  if (!row) return null;
  return getJob(row.id);
}

// Latest still-active discovery job (preview or full) for the current campaign.
// Powers the app-wide floating progress widget: as long as one of these is
// queued/running, the widget stays up on every dashboard route; once it flips to
// done/error the lookup returns null and the widget disappears.
export async function getActiveDiscoveryJob(): Promise<JobView | null> {
  const ctx = await getOnboardingContext();
  if (!ctx?.campaignId) return null;
  const sql = getSql();
  const [row] = await sql<{ id: string }[]>`
    select id from onboarding_jobs
    where campaign_id = ${ctx.campaignId}
      and kind in ('discovery', 'discovery_preview')
      and status in ('queued', 'running')
    order by created_at desc limit 1`;
  if (!row) return null;
  return getJob(row.id);
}

// ─── LinkedIn invitation weekly cap ──────────────────────────────────────────

export type LinkedInInviteSettings = {
  limit: number;
  usedThisWeek: number;
};

export async function getLinkedInInviteSettings(): Promise<LinkedInInviteSettings> {
  const ctx = await getOnboardingContext();
  if (!ctx) return { limit: MAX_WEEKLY_INVITES, usedThisWeek: 0 };
  const sql = getSql();
  const [limitRow] = await sql<{ linkedin_weekly_invite_limit: number | null }[]>`
    select linkedin_weekly_invite_limit from onboarding_states where user_id = ${ctx.dbUserId}`;
  let usedThisWeek = 0;
  if (ctx.campaignId) {
    const [usedRow] = await sql<{ n: number }[]>`
      select count(*)::int as n from linkedin_invites
      where campaign_id = ${ctx.campaignId}
        and status = 'sent'
        and sent_at > now() - interval '7 days'`;
    usedThisWeek = usedRow?.n ?? 0;
  }
  const raw = limitRow?.linkedin_weekly_invite_limit ?? MAX_WEEKLY_INVITES;
  return {
    // Clamp legacy rows that still have 150 so the UI stays under the product max.
    limit: Math.min(Math.max(raw, 1), MAX_WEEKLY_INVITES),
    usedThisWeek,
  };
}

// Persists the weekly invitation cap. The cap can only be lowered - anything
// above 150 is rejected, matching LinkedIn's safe ceiling (and the DB CHECK).
export async function saveLinkedInInviteLimit(
  value: number
): Promise<{ ok: boolean; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx) return { ok: false, error: "Not signed in." };
  if (!Number.isFinite(value) || !Number.isInteger(value)) {
    return { ok: false, error: "Enter a whole number." };
  }
  if (value < 1) return { ok: false, error: "Must be at least 1." };
  if (value > MAX_WEEKLY_INVITES) {
    return { ok: false, error: `LinkedIn caps safe sending at ${MAX_WEEKLY_INVITES} per week.` };
  }
  const sql = getSql();
  await sql`
    update onboarding_states
    set linkedin_weekly_invite_limit = ${value}
    where user_id = ${ctx.dbUserId}`;
  return { ok: true };
}

export async function goBackToPlan(): Promise<void> {
  // Plan step removed - send user back to ICP.
  const ctx = await getOnboardingContext();
  if (!ctx) return;
  await setOnboardingStep(ctx.dbUserId, "icp");
}

export async function cancelJob(jobId: string): Promise<{ ok: boolean; error?: string }> {
  try {
    const GO_API_URL = process.env.GO_API_URL ?? "http://localhost:8090";
    const res = await fetch(`${GO_API_URL}/v1/jobs/${jobId}/cancel`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
    });
    if (!res.ok) {
      const err = await res.json().catch(() => ({}));
      return { ok: false, error: err.error || "Failed to cancel job." };
    }
    return { ok: true };
  } catch (err: any) {
    return { ok: false, error: err.message };
  }
}

