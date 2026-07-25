"use server";

// GTM data assembly - reads exclusively from PostgreSQL via the repository
// layer (lib/db/repositories) and maps rows into the UI shapes in lib/data.ts.
// No JSON files: the database is the single source of truth. UI components
// never touch this directly; they call lib/api/* server actions.

import { cache } from "react";
import {
  Agent,
  Company,
  Contact,
  Draft,
  Activity,
  Conversation,
  AgentStatus,
  ContactStatus,
  CompanyStatus,
} from "../data";
import {
  AgentRepository,
  BusinessRepository,
  CompanyRepository,
  InboxRepository,
  OutreachRepository,
  PeopleRepository,
  PlannerRepository,
  QualificationRepository,
} from "../db/repositories";
import { getOnboardingContext } from "../onboarding/state";
import type {
  AgentRow,
  CompanyRow,
  CompanySignalRow,
  ConversationRow,
  OutreachRow,
  PersonRow,
  QualificationRow,
} from "../db/types";

export interface GtmData {
  agents: Agent[];
  companies: Company[];
  contacts: Contact[];
  drafts: Draft[];
  conversations: Conversation[];
  activities: Activity[];
}

const EMPTY: GtmData = {
  agents: [],
  companies: [],
  contacts: [],
  drafts: [],
  conversations: [],
  activities: [],
};

// ── Formatting helpers ───────────────────────────────────────────────────────

function timeAgo(iso: string | null | undefined): string {
  if (!iso) return "-";
  const then = new Date(iso).getTime();
  if (Number.isNaN(then)) return "-";
  const mins = Math.max(0, Math.floor((Date.now() - then) / 60000));
  if (mins < 1) return "just now";
  if (mins < 60) return `${mins} min ago`;
  const hours = Math.floor(mins / 60);
  if (hours < 24) return `${hours}h ago`;
  const days = Math.floor(hours / 24);
  if (days === 1) return "Yesterday";
  if (days < 30) return `${days} days ago`;
  const months = Math.floor(days / 30);
  return `${months}mo ago`;
}

function domainOf(website: string | null, fallback: string): string {
  const src = website || "";
  const cleaned = src
    .replace(/^https?:\/\//, "")
    .replace(/^www\./, "")
    .replace(/\/.*$/, "");
  return cleaned || fallback;
}

function splitCsv(v: string | null): string[] {
  if (!v) return [];
  return v
    .split(/[;,]/)
    .map((s) => s.trim())
    .filter(Boolean);
}

type PersonSignalEntry = {
  kind?: string;
  Kind?: string;
  label?: string;
  Label?: string;
  text?: string;
  Text?: string;
  url?: string;
  URL?: string;
  why?: string;
  Why?: string;
  proof?: string;
  Proof?: string;
  snippet?: string;
};

// Derive the clean SIGNAL label from a contact's REAL people.signals (jsonb).
// Signals persist as {kind, label, url, why} from warm-lead promote.
function deriveContactSignal(signals: unknown): string {
  return signalLabel(signals);
}

function asSignalList(signals: unknown): PersonSignalEntry[] {
  return Array.isArray(signals) ? (signals as PersonSignalEntry[]) : [];
}

function isHttpUrl(s: string): boolean {
  const t = (s || "").trim().toLowerCase();
  return t.startsWith("https://") || t.startsWith("http://");
}

/** Extract LinkedIn /in/{slug} for avatar resolution (unavatar / CDN). */
function linkedInSlugFromUrl(raw: string): string {
  const s = (raw || "").trim();
  if (!s) return "";
  const m = s.match(/linkedin\.com\/in\/([^/?#]+)/i);
  if (!m?.[1]) return "";
  try {
    return decodeURIComponent(m[1].replace(/\/+$/, ""));
  } catch {
    return m[1].replace(/\/+$/, "");
  }
}

function isPostUrl(u: string): boolean {
  return (
    /\/feed\/update\//i.test(u) ||
    /activity:/i.test(u) ||
    /ugcPost:/i.test(u) ||
    /\/posts\//i.test(u)
  );
}

/**
 * First real http(s) proof link. Prefers post permalinks over profile.
 * Order: signals.url → linkedin_signals join → reason_discovered → profile.
 */
function extractProofUrl(
  signals: unknown,
  reasonDiscovered: string | null | undefined,
  linkedinUrl: string,
  proofFromSignalsTable?: string | null
): string {
  const candidates: string[] = [];
  const list = asSignalList(signals);
  // Prefer URL attached to competitor_engagement / post kinds first.
  const preferKinds = new Set(["competitor_engagement", "post", "pain_post"]);
  for (const s of list) {
    const kind = (s?.kind ?? s?.Kind ?? "").toLowerCase();
    if (!preferKinds.has(kind)) continue;
    const u = (s?.url ?? s?.URL ?? "").trim();
    if (isHttpUrl(u)) candidates.push(u);
  }
  for (const s of list) {
    const u = (s?.url ?? s?.URL ?? "").trim();
    if (isHttpUrl(u)) candidates.push(u);
  }
  if (proofFromSignalsTable && isHttpUrl(proofFromSignalsTable)) {
    candidates.push(proofFromSignalsTable.trim());
  }
  // Prefer LinkedIn post/feed proof over profile when both exist.
  const post = candidates.find((u) => isPostUrl(u));
  if (post) return post;
  // Non-profile http links next (e.g. company feed that still might open).
  const nonProfile = candidates.find((u) => !/\/in\//i.test(u));
  if (nonProfile) return nonProfile;
  if (candidates[0]) return candidates[0];

  // Legacy: "Found via X (source: https://...)" or "… | proof: https://..."
  const reason = reasonDiscovered || "";
  const m =
    reason.match(/proof:\s*(https?:\/\/\S+)/i) ||
    reason.match(/source:\s*(https?:\/\/\S+)/i) ||
    reason.match(/(https?:\/\/(?:www\.)?linkedin\.com\/\S+)/i);
  if (m?.[1]) {
    const u = m[1].replace(/[)\].,;]+$/, "");
    if (isHttpUrl(u)) return u;
  }
  // Last resort: profile (people-search leads).
  if (isHttpUrl(linkedinUrl)) return linkedinUrl;
  return "";
}

function extractProofKind(signals: unknown, proofUrl: string): string {
  const list = asSignalList(signals);
  for (const s of list) {
    const p = (s?.proof ?? s?.Proof ?? "").trim();
    if (p) return p;
  }
  const low = proofUrl.toLowerCase();
  if (low.includes("/feed/update/") || low.includes("activity:") || low.includes("/posts/")) {
    return "post";
  }
  if (low.includes("/in/")) return "profile";
  return proofUrl ? "link" : "";
}

/** Strip internal provider brand names from user-facing copy. */
function scrubProviderBrand(s: string): string {
  return s
    .replace(/\b[Cc]lay\b\s*[·•|:-]?\s*/g, "")
    .replace(/\s{2,}/g, " ")
    .trim();
}

/** Prefer explicit why on signal; strip "proof:" / "source:" URLs from reason_discovered. */
function extractWhy(
  signals: unknown,
  reasonDiscovered: string | null | undefined,
  signalLabelText: string
): string {
  const list = asSignalList(signals);
  const kinds = list.map((s) => (s?.kind ?? s?.Kind ?? "").toLowerCase());
  // Job-change: only shown after backend verified real join language / insight.
  if (kinds.includes("job_change")) {
    for (const s of list) {
      const w = scrubProviderBrand((s?.why ?? s?.Why ?? "").trim());
      if (w && /job change/i.test(w)) return w;
    }
    return "Strategic window: job change under 150 days";
  }
  if (kinds.includes("hiring")) {
    for (const s of list) {
      const w = scrubProviderBrand((s?.why ?? s?.Why ?? s?.text ?? s?.Text ?? "").trim());
      if (w && /hiring/i.test(w)) return w.length > 140 ? "Hiring for ICP title" : w;
    }
    return "Hiring for ICP title";
  }
  if (kinds.includes("icp_match")) {
    for (const s of list) {
      const w = scrubProviderBrand((s?.why ?? s?.Why ?? s?.text ?? s?.Text ?? "").trim());
      if (w && /matches your icp|matches icp/i.test(w)) return "Matches your ICP";
      if (w) return w.includes("ICP") || w.includes("icp") ? "Matches your ICP" : w;
    }
    return "Matches your ICP";
  }
  for (const s of list) {
    const w = scrubProviderBrand((s?.why ?? s?.Why ?? "").trim());
    if (w) return w;
  }
  let reason = scrubProviderBrand((reasonDiscovered || "").trim());
  if (reason) {
    reason = reason
      .replace(/\s*\|\s*proof:\s*https?:\/\/\S+/gi, "")
      .replace(/\s*\(source:\s*https?:\/\/[^)]+\)/gi, "")
      .trim();
    if (reason) return scrubProviderBrand(reason);
  }
  return signalLabelText || "Matches your ICP";
}

/** Product signal kinds only - anything else is legacy crawler / competitor noise. */
const PRODUCT_SIGNAL_KINDS = new Set([
  "job_change",
  "hiring",
  "icp_match",
]);

function productSignalKinds(signals: unknown): string[] {
  return asSignalList(signals)
    .map((s) => (s?.kind ?? s?.Kind ?? "").toLowerCase())
    .filter((k) => PRODUCT_SIGNAL_KINDS.has(k));
}

function hasProductSignal(signals: unknown, reasonDiscovered?: string | null): boolean {
  if (productSignalKinds(signals).length > 0) return true;
  // Job-change / hiring / Matches ICP why text without kind on older rows
  const r = (reasonDiscovered || "").toLowerCase();
  if (/job change under|strategic window/i.test(r)) return true;
  if (/hiring for icp|hiring: open/i.test(r)) return true;
  if (/matches your icp|matches icp/i.test(r)) return true;
  return false;
}

// signalLabel is the shared SIGNAL-column derivation (used by the dashboard and
// the onboarding discovery review) so both read the same real signal.
function signalLabel(signals: unknown): string {
  const list = asSignalList(signals);
  const find = (kind: string) =>
    list.find((s) => (s?.kind ?? s?.Kind) === kind);

  if (find("job_change")) {
    return "Strategic window: job change under 150 days";
  }
  if (find("hiring")) {
    return "Hiring for ICP title";
  }
  if (find("icp_match")) {
    return "Matches your ICP";
  }
  return "Matches your ICP";
}

/**
 * SOURCE column - product channels only (never a provider brand name).
 * Allowed values:
 *   - Job change <150d
 *   - Hiring
 *   - Matches ICP
 */
function sourceChannel(signals: unknown): string {
  const kinds = productSignalKinds(signals);
  if (kinds.includes("job_change")) return "Job change <150d";
  if (kinds.includes("hiring")) return "Hiring";
  if (kinds.includes("icp_match")) return "Matches ICP";
  return "Matches ICP";
}

/**
 * True when the row's score came from the Unipile engine's LLM scorer rather
 * than the keyword heuristic below. Those rows carry a "unipile" source tag and
 * the scorer's evidence in confidence_reasons.
 */
function hasLLMFitScore(sources: string[] | null, reasons: string[] | null): boolean {
  const tagged = (sources ?? []).some((s) => s.trim().toLowerCase() === "unipile");
  return tagged && (reasons ?? []).length > 0;
}

/**
 * Real fit score (0–100) for Contacts fire icons.
 * 3🔥 ≥80 · 2🔥 55–79 · 1🔥 <55
 * Weights signal type, title seniority / ICP-ish language, and hiring proof.
 *
 * This is the LEGACY path, for rows with no genuine score (Clay / crawler).
 * Leads scored by the Unipile engine bypass it entirely — see the caller.
 * Blending an LLM verdict into this would corrupt it three ways: the stored
 * value only carries 15% weight, `icp_match` is capped at 70 (every Unipile
 * lead is icp_match, so 3🔥 would be unreachable), and the seniority table is
 * written for sales titles and mis-scores every other buyer function.
 */
function scoreContactFire(input: {
  stored?: number | null;
  signalKinds: string[];
  title: string;
  company: string;
  why: string;
  proofUrl: string;
  source: string;
}): number {
  const kinds = input.signalKinds;
  const title = (input.title || "").toLowerCase();
  const why = (input.why || "").toLowerCase();
  const proof = (input.proofUrl || "").toLowerCase();
  const company = (input.company || "").trim();

  let score = 42;
  if (kinds.includes("job_change") || /job change/i.test(input.source)) {
    score = 68;
  } else if (kinds.includes("hiring") || /^hiring$/i.test(input.source)) {
    score = 58;
  } else if (kinds.includes("icp_match") || /matches icp/i.test(input.source)) {
    score = 42;
  }

  // Seniority / ICP buyer weight — big gap junior → exec
  if (/chief revenue|\bcro\b|chief sales|\bcso\b/.test(title)) score += 20;
  else if (/\bvp\b|vice president|\bsvp\b|\bevp\b/.test(title)) score += 16;
  else if (/head of sales|head of revenue|head of growth/.test(title)) score += 14;
  else if (/director/.test(title)) score += 12;
  else if (/sales manager|revenue manager|regional sales/.test(title)) score += 6;
  else if (/account executive|enterprise sales|strategic sales/.test(title)) score += 4;
  else if (/\bsdr\b|\bbdr\b|sales development|sales operations|sales ops/.test(title)) score -= 2;
  else if (/business development/.test(title)) score += 2;
  else if (/sales|revenue|commercial/.test(title)) score += 3;
  else if (!title || title === "decision maker") score -= 10;

  if (
    /sales|revenue|gtm|go-to-market|commercial|partnerships/.test(title) &&
    !/\bsdr\b|\bbdr\b|sales development|sales operations|sales ops/.test(title)
  ) {
    score += 3;
  }

  if (kinds.includes("job_change") || /job change|strategic window/.test(why)) {
    if (/role since|within|current role|job change/.test(why)) score += 5;
    if (/interim|acting|temp/.test(title)) score -= 5;
    if (/\bsdr\b|\bbdr\b|sales development|specialist|coordinator|associate/.test(title) && score > 76) {
      score = 76;
    }
  }

  if (kinds.includes("hiring") || /hiring/.test(why) || /hiring/i.test(input.source)) {
    if (
      /\/jobs\//.test(proof) ||
      /job/.test(proof) ||
      /\/feed\/update\//.test(proof) ||
      /activity:/.test(proof) ||
      /\/posts\//.test(proof) ||
      /careers/.test(proof)
    ) {
      score += 16;
    } else if (/^https?:\/\//.test(proof)) {
      score += 3;
    }
    if (/hiring:|open "|open role|hiring for/.test(why)) score += 3;
  }

  // ICP-only never hits 3🔥 (no timed buying trigger).
  if (kinds.includes("icp_match") && !kinds.includes("job_change") && !kinds.includes("hiring")) {
    if (score > 70) score = 70;
  }

  if (company && !/^warm|unknown|n\/?a$/i.test(company)) score += 2;
  else score -= 5;

  // Tiny stable spread from title chars so mid-band isn't identical.
  if (title) {
    let h = 0;
    for (let i = 0; i < title.length; i++) h = (h * 31 + title.charCodeAt(i)) % 5;
    score += h - 2;
  }

  // If DB already has a non-flat stored score, blend slightly toward it.
  const stored = input.stored ?? 0;
  if (stored > 0 && stored < 100 && stored !== 85 && stored !== 86 && stored !== 88 && stored !== 95) {
    score = Math.round(score * 0.85 + stored * 0.15);
  }

  if (score > 98) score = 98;
  if (score < 28) score = 28;
  return score;
}

// ── Row → UI mapping ─────────────────────────────────────────────────────────

function mapCompanyStatus(row: CompanyRow): CompanyStatus {
  if (row.status === "qualified") return "Qualified";
  if (row.status === "not_a_fit") return "Not a fit";
  return "Reviewing";
}

/** Who typically buys this product — used for relation matrix (not full Clay ICP). */
function defaultBuyersForProduct(cat: string): string[] {
  switch (cat) {
    case "lead_generation":
    case "sales_engagement":
    case "sales_intelligence":
    case "data_enrichment":
    case "crm":
      return ["software_tech", "enterprise", "developers"];
    case "marketing_automation":
      return ["software_tech", "enterprise", "retail_ecommerce", "agencies_services"];
    default:
      return ["software_tech", "enterprise"];
  }
}

/** Complementary GTM products only (Partner requires this + buyer overlap). */
function isComplementaryProduct(userCat: string, coCat: string): boolean {
  if (userCat === coCat) return false;
  const pairs: Record<string, string[]> = {
    lead_generation: ["sales_engagement", "data_enrichment", "sales_intelligence", "crm"],
    sales_engagement: ["lead_generation", "data_enrichment", "sales_intelligence", "crm"],
    data_enrichment: ["lead_generation", "sales_engagement", "sales_intelligence", "crm"],
    sales_intelligence: ["lead_generation", "sales_engagement", "data_enrichment", "crm"],
    crm: ["lead_generation", "sales_engagement", "data_enrichment", "marketing_automation"],
  };
  return (pairs[userCat] || []).includes(coCat);
}

function mapUserBuyerIndustries(labels: string[], productCategory?: string): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  for (const lab of labels) {
    const low = (lab || "").toLowerCase();
    let v = "";
    // For GTM products, do NOT map "Financial Services" into buyer set —
    // that was marking bank software (Onyx) as Partner. Keep software/IT only.
    if (/software|saas|tech|it service/.test(low)) v = "software_tech";
    else if (/professional service|agency/.test(low)) v = "agencies_services";
    else if (/enterprise|smb|mid.?market/.test(low)) v = "enterprise";
    // finance_banking only if user product is vertical/fintech, not lead gen
    else if (
      /financ|bank/.test(low) &&
      productCategory &&
      !["lead_generation", "sales_engagement", "data_enrichment", "crm"].includes(
        productCategory,
      )
    ) {
      v = "finance_banking";
    }
    if (v && !seen.has(v)) {
      seen.add(v);
      out.push(v);
    }
  }
  if (out.length === 0 && productCategory) {
    return defaultBuyersForProduct(productCategory);
  }
  // Intersect with product defaults when both exist.
  if (productCategory) {
    const def = new Set(defaultBuyersForProduct(productCategory));
    const inter = out.filter((x) => def.has(x));
    if (inter.length > 0) return inter;
  }
  return out;
}

/**
 * Relation matrix — Partner requires buyer_overlap AND complementary category.
 * Normal → no badge.
 */
function relationOf(
  productCategory: string | null | undefined,
  companyBuyers: string[] | null | undefined,
  userCategory: string,
  userBuyers: string[],
): string {
  const co = (productCategory || "").toLowerCase().trim();
  const us = (userCategory || "").toLowerCase().trim();
  if (!us || us === "other" || !co || co === "other") return "unknown";

  let ub = (userBuyers || []).map((x) => x.toLowerCase());
  if (ub.length === 0) ub = defaultBuyersForProduct(us);

  const buyers = (companyBuyers || []).map((x) => x.toLowerCase());
  const sameCat = co === us;
  const sameBuyer = ub.length > 0 && buyers.some((b) => ub.includes(b));

  if (sameCat && sameBuyer) return "competitor";
  if (sameCat && !sameBuyer) return "different_market"; // Adjacent
  if (!sameCat && sameBuyer && isComplementaryProduct(us, co)) return "partner";
  return "normal";
}

function buildGtmData(
  agentRows: AgentRow[],
  companyRows: CompanyRow[],
  signalRows: CompanySignalRow[],
  personRows: PersonRow[],
  qualificationRows: QualificationRow[],
  outreachRows: OutreachRow[],
  conversationRows: ConversationRow[],
  profileWebsite: string,
  planContext: {
    qualificationRules: string;
    buyingSignalLabels: string[];
    userProductCategory?: string;
    userBuyerIndustries?: string[];
  }
): GtmData {
  const userCat = planContext.userProductCategory || "";
  const userBuyers = planContext.userBuyerIndustries || [];
  const qualByCompany = new Map<string, QualificationRow>();
  for (const q of qualificationRows) qualByCompany.set(q.company_id, q);

  const signalsByCompany = new Map<string, CompanySignalRow[]>();
  for (const s of signalRows) {
    const list = signalsByCompany.get(s.company_id) ?? [];
    list.push(s);
    signalsByCompany.set(s.company_id, list);
  }

  const peopleByCompany = new Map<string, PersonRow[]>();
  for (const p of personRows) {
    const list = peopleByCompany.get(p.company_id) ?? [];
    list.push(p);
    peopleByCompany.set(p.company_id, list);
  }

  const outreachByPerson = new Map<string, OutreachRow>();
  for (const o of outreachRows) {
    if (o.person_id && !outreachByPerson.has(o.person_id)) {
      outreachByPerson.set(o.person_id, o);
    }
  }

  const agentIdByCampaign = new Map<string, string>();

  // ── Agents ────────────────────────────────────────────────────────────────
  const agents: Agent[] = agentRows.map((a) => {
    agentIdByCampaign.set(a.campaign_id, a.id);
    const exclusions = (a.exclusions ?? {}) as { competitors?: string[] };
    const icpParts = [
      a.industries.join(", "),
      a.company_sizes.join(" / "),
      a.countries.join(", "),
    ].filter(Boolean);
    return {
      id: a.id,
      name: a.name || a.campaign_name,
      status: (a.status === "paused" ? "Paused" : "Running") as AgentStatus,
      icp: icpParts.join(", ") || "All companies",
      companiesToday: a.companies_today,
      qualifiedContacts: a.qualified_count,
      lastActivity: timeAgo(a.last_run_at),
      healthy: a.healthy,
      leadsSourcingEnabled: a.leads_sourcing_enabled ?? true,
      ...(a.health_note ? { healthNote: a.health_note } : {}),
      stats: {
        companies: a.companies_processed,
        people: a.contacts_found,
        qualified: a.qualified_count,
        contacted: a.contacted_count,
        replies: a.replies_count,
        meetings: a.meetings_count,
      },
      settings: {
        website: profileWebsite,
        industries: a.industries,
        countries: a.countries.length ? a.countries : ["Global"],
        companySize: a.company_sizes.join(", "),
        decisionMakers: a.decision_maker_roles,
        buyingSignals: planContext.buyingSignalLabels.length
          ? planContext.buyingSignalLabels
          : a.buying_signals,
        competitors: exclusions.competitors ?? [],
        qualificationRules: planContext.qualificationRules,
        schedule: a.status === "paused" ? "Paused" : "Continuous",
        // Senders - user onboarding LinkedIn (outreach), not BACKUP discovery cookies.
        linkedinAccount: "",
        linkedinConnected: false,
        googleAccount: "",
        googleConnected: false,
        excludeFirstDegree: true,
        campaignLanguage: "English",
        campaignGoal: "warm_conversations",
        messageTone: "professional",
        llmProvider: "Claude (Anthropic)",
      },
    };
  });

  const defaultAgentId = agents[0]?.id ?? "agent";
  const agentFor = (campaignId: string) =>
    agentIdByCampaign.get(campaignId) ?? defaultAgentId;

  // ── Companies ─────────────────────────────────────────────────────────────
  const JUNK_COMPANY_NAME_RE =
    /\[\[|^\s*#|^(directory|table of contents|navigation|index|sidebar|header|footer|readme|template|untitled|overview|introduction|getting started|quick start|faq|changelog|license|contributing)/i;

  const companies: Company[] = companyRows
    .filter((row) => {
      const name = row.name ?? "";
      const website = row.website ?? "";
      // Skip if name looks like a doc artifact or wiki link
      if (JUNK_COMPANY_NAME_RE.test(name)) return false;
      // Skip if name or website contains wiki-link syntax
      if (/\[\[/.test(name) || /\[\[/.test(website)) return false;
      // Skip if name is way too long to be a company name (scraped paragraph)
      if (name.length > 120) return false;
      // Skip completely empty names
      if (!name.trim()) return false;
      // Skip placeholder domains generated by the scraper when no real domain found
      if (/candidate_company_/i.test(website)) return false;
      // Skip if domain is a graph node placeholder
      if (/^[a-f0-9]{16,}/.test(website)) return false;
      return true;
    })
    .map((row) => {
    const q = qualByCompany.get(row.id) ?? null;
    const status = mapCompanyStatus(row);
    const domain = domainOf(row.website, `${row.graph_node_id}.com`);
    const dbSignals = signalsByCompany.get(row.id) ?? [];
    const when = timeAgo(row.discovered_at ?? row.created_at);

    const signalLabels: string[] = (
      q?.buying_signals?.length ? q.buying_signals : dbSignals.map((s) => s.label)
    )
      // Filter out news dumps: skip labels that are very long or contain multiple '|'
      .filter((lbl) => lbl.length < 200 && (lbl.match(/\|/g) ?? []).length < 3)
      // Trim to a readable length
      .map((lbl) => lbl.length > 120 ? lbl.slice(0, 117) + "…" : lbl);
    const signals = signalLabels.length
      ? signalLabels.map((label) => ({
          label,
          detail: "Signal matched GTM context",
          when,
        }))
      : [{ label: "Interest detected", detail: "ICP match verified", when }];

    const timeline = [
      { when, event: "Company discovered via ICP filters" },
      { when, event: "Website GTM stack analyzed" },
    ];
    if (status === "Qualified") {
      timeline.push({
        when: q ? timeAgo(q.decided_at) : when,
        event: `Qualified with ${q?.confidence ?? row.confidence ?? 85}% confidence`,
      });
    }

    return {
      id: row.id,
      name: row.name,
      domain,
      location: row.headquarters || row.country || "Global",
      industry: row.industry || "Technology",
      signal: signalLabels[0] || "ICP criteria match",
      evidence:
        q?.reasoning ?? row.about ?? row.description ??
        "LinkedIn public info matched.",
      status,
      confidence: q?.confidence ?? row.confidence ?? 80,
      discoveredAt: when,
      agentId: agentFor(row.campaign_id),
      profile: {
        description: row.about || row.description || "No description available.",
        products: splitCsv(row.products ?? row.specialities).slice(0, 3),
        technologies: (row.technologies ?? []).slice(0, 5),
        signals,
        timeline,
        decisionMakerIds: (peopleByCompany.get(row.id) ?? []).map((p) => p.id),
      },
    };
  });

  const companyById = new Map<string, Company>();
  for (const c of companies) companyById.set(c.id, c);

  // Group personRows by company_id to select the single best contact per company.
  // Only people with a real LinkedIn /in/ profile can appear as Contacts.
  const hasLinkedInProfile = (p: PersonRow) =>
    /\/in\//i.test((p.linkedin_url ?? "").trim());

  const bestPersonByCompany = new Map<string, PersonRow>();
  for (const p of personRows) {
    if (!hasLinkedInProfile(p)) continue;
    const existing = bestPersonByCompany.get(p.company_id);
    if (!existing) {
      bestPersonByCompany.set(p.company_id, p);
      continue;
    }

    // Prioritize:
    // 1. is_best_contact flag
    if (p.is_best_contact && !existing.is_best_contact) {
      bestPersonByCompany.set(p.company_id, p);
      continue;
    }
    if (!p.is_best_contact && existing.is_best_contact) {
      continue;
    }

    // 2. outreach presence (already has messages/drafts ready/sent)
    const hasOutreach = outreachByPerson.has(p.id);
    const hasExistingOutreach = outreachByPerson.has(existing.id);
    if (hasOutreach && !hasExistingOutreach) {
      bestPersonByCompany.set(p.company_id, p);
      continue;
    }
    if (!hasOutreach && hasExistingOutreach) {
      continue;
    }

    // 3. higher confidence score
    const score = p.confidence ?? 0;
    const existingScore = existing.confidence ?? 0;
    if (score > existingScore) {
      bestPersonByCompany.set(p.company_id, p);
    }
  }

  const bestPersonIds = new Set(
    Array.from(bestPersonByCompany.values()).map((p) => p.id)
  );

  // ── Contacts + drafts ─────────────────────────────────────────────────────
  const contacts: Contact[] = [];
  const drafts: Draft[] = [];
  const tints: ("leaf" | "amber" | "violet")[] = ["leaf", "amber", "violet"];

  personRows.forEach((p, index) => {
    // Skip if not the selected best contact for the company.
    if (!bestPersonIds.has(p.id)) return;
    // Hard rule: no LinkedIn profile URL → never show in Contacts.
    if (!hasLinkedInProfile(p)) return;

    // ── Skip garbage rows ─────────────────────────────────────────────────────
    // The crawler sometimes scrapes markdown / wiki table-of-contents entries,
    // anchor links, or internal doc headings as if they were real people.
    const JUNK_NAME_RE =
      /\[\[|^\s*#|^(directory\s*structure|directory|table of contents|navigation|index|sidebar|header|footer|readme|template|untitled|overview|introduction|getting started|quick start|faq|changelog|license|contributing|available positions?|open (positions?|roles?)|expansion rate|growth rate|see all|show more|followers|employees|partnerships|technical lead)$/i;
    const JUNK_COMPANY_RE = /\[\[/;
    const nameTrim = (p.name ?? "").trim();
    const looksHuman =
      /^[\p{L}][\p{L}'.-]*(?:\s+[\p{L}][\p{L}'.-]*){1,3}$/u.test(nameTrim);

    if (
      JUNK_NAME_RE.test(nameTrim) ||
      JUNK_COMPANY_RE.test(p.company_name ?? "") ||
      JUNK_COMPANY_RE.test(p.company_website ?? "") ||
      !looksHuman ||
      // No spaces AND no capital letter = probably not a human name
      (!/\s/.test(nameTrim) && !/[A-Z]/.test(nameTrim)) ||
      // Job-title-as-name
      /^(technical lead|partnerships|available positions|expansion rate)$/i.test(nameTrim)
    ) return;
    // ─────────────────────────────────────────────────────────────────────────


    const company = companyById.get(p.company_id);
    const companyName = p.company_name;
    const domain = domainOf(p.company_website, "company.com");
    const initials = p.name
      .split(" ")
      .map((n) => n[0])
      .join("")
      .toUpperCase()
      .slice(0, 2);

    const email =
      p.email || `${p.name.toLowerCase().replace(/\s+/g, ".")}@${domain}`;

    // Use the real LinkedIn URL from DB. If it's missing, leave blank - never
    // fabricate a company page URL for a person.
    const rawLinkedin = p.linkedin_url ?? "";
    const linkedinUrl = rawLinkedin.startsWith("http")
      ? rawLinkedin
      : rawLinkedin
      ? `https://www.linkedin.com/in/${rawLinkedin.replace(/^.*\/in\//, "")}`
      : "";
    const linkedin = linkedinUrl
      ? linkedinUrl.replace("https://www.linkedin.com/in/", "")
      : "";

    const outreach = outreachByPerson.get(p.id);
    const q = qualByCompany.get(p.company_id);
    const companyQualified = company?.status === "Qualified";

    // Signal: clean, standardized label derived from the contact's REAL signals
    // (recent job change → strategic window; else active-in-ICP framing).
    const signal = deriveContactSignal(p.signals);
    const proofUrl = extractProofUrl(
      p.signals,
      p.reason_discovered,
      linkedinUrl,
      p.proof_source_url
    );
    const proofKind = extractProofKind(p.signals, proofUrl);
    const why = extractWhy(p.signals, p.reason_discovered, signal);
    const sourceLabel = sourceChannel(p.signals);

    let status: ContactStatus = "Qualified";
    if (outreach) {
      if (outreach.status === "replied") status = "Replied";
      else if (outreach.status === "sent") status = "Contacted";
      else status = "Draft Ready";
    } else if (companyQualified && p.is_best_contact) {
      status = "Draft Ready";
    }

    // Profile photo: DB column → signals[].photo → LinkedIn slug via unavatar.
    // Avatar component cascades to ui-avatars when unavatar is rate-limited (429).
    let photoUrl = (p.photo_url ?? "").trim();
    if (photoUrl && !/^https?:\/\//i.test(photoUrl)) {
      photoUrl = "";
    }
    // Strip hard-404 unavatar flag from older rows.
    if (photoUrl) {
      photoUrl = photoUrl
        .replace(/\?fallback=false/i, "")
        .replace(/&fallback=false/i, "");
    }
    if (!photoUrl && Array.isArray(p.signals)) {
      for (const s of p.signals as { photo?: string }[]) {
        const ph = (s?.photo ?? "").trim();
        if (ph.startsWith("http")) {
          photoUrl = ph.replace(/\?fallback=false/i, "").replace(/&fallback=false/i, "");
          break;
        }
      }
    }
    if (!photoUrl && linkedinUrl) {
      const slug = linkedInSlugFromUrl(linkedinUrl);
      if (slug) {
        photoUrl = `https://unavatar.io/linkedin/${encodeURIComponent(slug)}`;
      }
    }
    // Guaranteed image URL so new rows always have something to show.
    if (!photoUrl && nameTrim) {
      photoUrl = `https://ui-avatars.com/api/?name=${encodeURIComponent(nameTrim)}&background=1B7A4E&color=fff&size=128&bold=true&format=png`;
    }

    // Only show product intent rows (job_change / matches ICP).
    // Hide competitor post rows, legacy crawler people, and junk signal kinds.
    if (!hasProductSignal(p.signals, p.reason_discovered)) {
      return;
    }

    const role = p.title || p.role || "Decision Maker";
    // A real LLM fit judgement is used verbatim; only rows without one fall
    // back to the keyword heuristic.
    const scoredByLLM = hasLLMFitScore(p.sources, p.confidence_reasons);
    const confidence = scoredByLLM
      ? (p.confidence ?? 0)
      : scoreContactFire({
          stored: p.confidence,
          signalKinds: productSignalKinds(p.signals),
          title: role,
          company: companyName,
          why,
          proofUrl,
          source: sourceLabel,
        });
    // Shown as the "why this scored what it did" evidence. Heuristic rows have
    // no real evidence to show, so they stay empty rather than inventing some.
    const scoreReasons = scoredByLLM ? (p.confidence_reasons ?? []) : [];

    const vis = (p.visibility_state || "visible").toLowerCase();
    const isHidden = vis === "auto_hidden" || vis === "hidden";
    const classConf = typeof p.class_confidence === "number" ? p.class_confidence : undefined;
    // "review" only when we have a real classification but low confidence (<0.5).
    // Missing-about (conf 0 / empty reason) is a different state — not "review" spam.
    const missingAbout =
      !p.class_reason ||
      /missing company about/i.test(p.class_reason || "") ||
      (classConf === 0 && !p.class_sells_to_type);
    const relation = relationOf(
      p.class_product_category,
      p.class_sells_to_industry,
      userCat,
      userBuyers,
    );
    const catConf =
      typeof p.class_product_category_confidence === "number"
        ? p.class_product_category_confidence
        : undefined;
    const classFlag =
      !missingAbout &&
      !isHidden &&
      ((!!p.class_builds_own_tooling) ||
        (typeof classConf === "number" && classConf > 0 && classConf < 0.5) ||
        relation === "competitor" ||
        relation === "partner" ||
        (typeof catConf === "number" && catConf > 0 && catConf < 0.5));

    // Consistent structured buyer line (always same shape when we have fields).
    let classReason = "";
    if (missingAbout || /missing company about/i.test(p.class_reason || "")) {
      classReason = "missing company about text";
    } else if (p.class_sells_to_type || p.class_sells_to_industry?.length) {
      const parts = [
        p.class_sells_to_type ? `Sells ${p.class_sells_to_type}` : "",
        p.class_sells_to_industry?.length
          ? p.class_sells_to_industry.slice(0, 2).join(", ")
          : "",
        p.class_buyer_market_size && p.class_buyer_market_size !== "unknown"
          ? `market ${p.class_buyer_market_size}`
          : "",
        p.class_sales_motion && p.class_sales_motion !== "unknown"
          ? p.class_sales_motion.replace(/_/g, " ")
          : "",
      ].filter(Boolean);
      classReason = parts.join(" · ");
      // Prefer short buyer prose when it is better than structured skeleton.
      const prose = (p.class_reason || "").trim();
      if (
        prose &&
        prose.length <= 70 &&
        !/domain|likely b2b|assume b2b|sells b2b ·/i.test(prose)
      ) {
        classReason = prose;
        // Always append market size when missing from prose.
        if (
          p.class_buyer_market_size &&
          p.class_buyer_market_size !== "unknown" &&
          !/market /i.test(prose)
        ) {
          classReason += ` · market ${p.class_buyer_market_size}`;
        }
      }
    } else if (p.class_reason) {
      classReason = p.class_reason;
    }

    contacts.push({
      id: p.id,
      name: p.name,
      initials,
      tint: tints[index % tints.length],
      photoUrl,
      company: companyName,
      role,
      email,
      linkedin,
      linkedinUrl,
      confidence,
      scoreReasons,
      why,
      signal,
      status,
      agentId: agentFor(p.campaign_id),
      foundAt: timeAgo(p.created_at),
      createdAt: p.created_at ?? "",
      source: sourceLabel,
      proofUrl,
      proofKind,
      campaignId: p.campaign_id,
      classCompanyId: p.class_company_id || undefined,
      classification:
        p.class_sells_to_type || classReason || p.class_product_category
          ? {
              sellsToType: p.class_sells_to_type ?? undefined,
              industries: p.class_sells_to_industry ?? undefined,
              buyerMarketSize: p.class_buyer_market_size ?? undefined,
              salesMotion: p.class_sales_motion ?? undefined,
              isSoftware: p.class_is_software ?? undefined,
              buildsOwnTooling: p.class_builds_own_tooling ?? undefined,
              productCategory: p.class_product_category || undefined,
              productCategoryConfidence: catConf,
              confidence: classConf,
              reason: classReason || undefined,
            }
          : undefined,
      visibilityState: vis,
      hideReason: p.hide_reason || undefined,
      hideRule: p.hide_rule || undefined,
      isHidden,
      classFlag,
      relation,
    });

    // Real drafts come from outreach_messages; when the pipeline has qualified
    // a best contact but outreach has not run yet, synthesize a preview draft
    // from the qualification context (same behavior the JSON dashboard had).
    if (outreach) {
      drafts.push({
        id: outreach.id,
        contactId: p.id,
        subject: outreach.subject || `Outreach for ${companyName}`,
        email: outreach.email_body || "",
        linkedinMessage: outreach.linkedin_message || "",
        why:
          q?.explanation?.why_person_selected ||
          "Highest ranking technical buyer matching targeting filters.",
      });
    } else if (status === "Draft Ready" && q) {
      const firstName = p.name.split(" ")[0];
      const angle = q.explanation?.suggested_outreach_angle;
      const subject = angle
        ? `AI telemetry for ${companyName} - ${angle}`
        : `Observability instrumentation for ${companyName}`;
      const emailBody = `Hi ${firstName},

Saw ${companyName} matches our ideal customer profile for instrumentation.

${q.outreach_context || "I noticed your engineering team is scaling. Our platform provides zero-configuration OpenTelemetry instrumentation built specifically for tracking AI agents."}

${q.explanation?.why_company_qualifies || "We help you capture hallucinations, tool call failures, and latency directly from your traces without code clutter."}

Would you be open to a brief look?

Best,
Alex`;
      drafts.push({
        id: `dr_${p.id}`,
        contactId: p.id,
        subject,
        email: emailBody,
        linkedinMessage: `Hi ${firstName} - saw ${companyName} is working on some interesting tech. We help instrument agent traces using OpenTelemetry. Open to a quick look?`,
        why:
          q.explanation?.why_person_selected ||
          "Highest ranking technical buyer matching targeting filters.",
      });
    }
  });

  // ── Conversations ─────────────────────────────────────────────────────────
  const conversations: Conversation[] = conversationRows.map((cv) => {
    const messages = (cv.messages ?? []).map((m) => ({
      from: (m.direction === "inbound" ? "them" : "scout") as "them" | "scout",
      text: m.body || "",
      time: timeAgo(m.sent_at),
    }));
    const last = cv.messages?.[cv.messages.length - 1];
    return {
      id: cv.id,
      contactId: cv.person_id ?? "",
      channel: (cv.channel === "linkedin" ? "LinkedIn" : "Email") as
        | "Email"
        | "LinkedIn",
      preview: last?.body || cv.subject || "",
      time: timeAgo(cv.last_message_at ?? cv.created_at),
      unread: cv.status === "replied",
      messages,
    };
  });

  // ── Activity feed (derived from real pipeline timestamps) ────────────────
  const activities: Activity[] = [];
  companies.slice(0, 5).forEach((co) => {
    activities.push({
      id: `act_dis_${co.id}`,
      type: "discovered",
      text: "Company discovered",
      detail: `${co.name} (${co.industry}) matches GTM parameters.`,
      time: co.discoveredAt,
      agentId: co.agentId,
    });
  });
  contacts.slice(0, 5).forEach((ct) => {
    activities.push({
      id: `act_dm_${ct.id}`,
      type: "decision-maker",
      text: "Decision maker found",
      detail: `${ct.name} (${ct.role}) at ${ct.company}.`,
      time: ct.foundAt,
      agentId: ct.agentId,
    });
  });
  companies
    .filter((c) => c.status === "Qualified")
    .slice(0, 5)
    .forEach((co) => {
      activities.push({
        id: `act_qual_${co.id}`,
        type: "qualified",
        text: "Company qualified",
        detail: `${co.name} marked as hot lead with ${co.confidence}% confidence.`,
        time: co.discoveredAt,
        agentId: co.agentId,
      });
    });
  drafts.slice(0, 5).forEach((dr) => {
    const ct = contacts.find((c) => c.id === dr.contactId);
    activities.push({
      id: `act_out_${dr.id}`,
      type: "outreach",
      text: "Outreach draft generated",
      detail: `Draft ready for ${ct ? ct.name : "Contact"} at ${ct ? ct.company : "Company"}.`,
      time: ct ? ct.foundAt : "-",
      agentId: ct?.agentId ?? defaultAgentId,
    });
  });

  return { agents, companies, contacts, drafts, conversations, activities };
}

// ── Public API used by lib/api/* server actions ─────────────────────────────

// Request-scoped: contacts page used to call getContacts + getAgents = 2× full load.
// Layout also pulled getConversations → full processGtmData again.
export const processGtmData = cache(async (): Promise<GtmData> => {
  try {
    const ctx = await getOnboardingContext();
    if (!ctx || !ctx.campaignId) return EMPTY;

    const campaignId = ctx.campaignId;
    const businessProfileId = ctx.businessProfileId;
    const linkedinEmail = (ctx.linkedinEmail ?? "").trim();
    // Connected = real li_at session cookie (not just an email label).
    const linkedinConnected = !!ctx.linkedinConnected;

    const [
      agentRows,
      companyRows,
      signalRows,
      personRows,
      qualificationRows,
      outreachRows,
      conversationRows,
      profile,
      plan,
      campaignMeta,
    ] = await Promise.all([
      AgentRepository.getAll(campaignId),
      CompanyRepository.getAll(campaignId),
      CompanyRepository.getSignals(campaignId),
      PeopleRepository.getAll(campaignId),
      QualificationRepository.getAll(campaignId),
      OutreachRepository.getAll(campaignId),
      InboxRepository.getAll(campaignId),
      businessProfileId ? BusinessRepository.getById(businessProfileId) : null,
      PlannerRepository.getLatest(campaignId),
      (async () => {
        try {
          const { getSql } = await import("../db/client");
          const sql = getSql();
          const [crow] = await sql<{ product_category: string; industries: string[] }[]>`
            select coalesce(product_category, '') as product_category,
                   coalesce(industries, '{}') as industries
            from campaigns where id = ${campaignId}`;
          return crow ?? { product_category: "", industries: [] as string[] };
        } catch {
          return { product_category: "", industries: [] as string[] };
        }
      })(),
    ]);

    const userProductCategory = campaignMeta.product_category ?? "";
    const campaignIndustries = campaignMeta.industries ?? [];

    const planContext = {
      qualificationRules:
        plan?.strategy ||
        "Must match the campaign's target industries, sizes, and buying signals.",
      buyingSignalLabels: (plan?.buying_signals ?? [])
        .map((s) => s.label)
        .filter(Boolean),
      userProductCategory,
      userBuyerIndustries: mapUserBuyerIndustries(
        campaignIndustries,
        userProductCategory,
      ),
    };

    const data = buildGtmData(
      agentRows,
      companyRows,
      signalRows,
      personRows,
      qualificationRows,
      outreachRows,
      conversationRows,
      profile?.website_url ?? "",
      planContext
    );
    // Wire user onboarding senders onto every agent (outreach identity).
    for (const ag of data.agents) {
      ag.settings.linkedinAccount = linkedinEmail;
      ag.settings.linkedinConnected = linkedinConnected;
      // Google = signed-in workspace email when available via linkedin placeholder;
      // full Google OAuth can replace this later.
      if (!ag.settings.googleAccount && linkedinEmail.includes("@")) {
        // leave empty until user connects Google - UI shows Disconnected
      }
    }
    return data;
  } catch (err) {
    console.error(
      "[gtm] failed to load data from PostgreSQL - is DATABASE_URL set and migrated? Run `go run ./cmd/migrate` then `go run ./cmd/dbseed`.",
      err
    );
    return EMPTY;
  }
});

// Backwards-compatible accessor: the workspace's primary agent.
export async function getTracerootAgent(): Promise<Agent> {
  const data = await processGtmData();
  if (data.agents.length > 0) return data.agents[0];
  return {
    id: "agent",
    name: "GTM Agent",
    status: "Paused" as AgentStatus,
    icp: "No campaign configured yet",
    companiesToday: 0,
    qualifiedContacts: 0,
    lastActivity: "-",
    healthy: true,
    leadsSourcingEnabled: false,
    stats: { companies: 0, people: 0, qualified: 0, contacted: 0, replies: 0, meetings: 0 },
    settings: {
      website: "",
      industries: [],
      countries: [],
      companySize: "",
      decisionMakers: [],
      buyingSignals: [],
      competitors: [],
      qualificationRules: "",
      schedule: "Paused",
      linkedinAccount: "",
      linkedinConnected: false,
      googleAccount: "",
      googleConnected: false,
      excludeFirstDegree: true,
      campaignLanguage: "English",
      campaignGoal: "warm_conversations",
      messageTone: "professional",
      llmProvider: "Claude (Anthropic)",
    },
  };
}
