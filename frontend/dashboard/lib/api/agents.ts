"use server";

import { revalidatePath } from "next/cache";
import { processGtmData } from "./helper";
import { getSql } from "@/lib/db/client";
import { getOnboardingContext } from "@/lib/onboarding/state";

// Toggle an agent's automatic lead sourcing. When enabled, the backend
// scheduler re-runs discovery on a LinkedIn-safe interval; enabling it also
// clears next_run_at so the next sweep picks it up promptly. Scoped to the
// signed-in user's own agents.
export async function setLeadsSourcing(
  agentId: string,
  enabled: boolean
): Promise<{ ok: boolean; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return { ok: false, error: "Not signed in." };
  const sql = getSql();
  const rows = await sql`
    update agents a
    set leads_sourcing_enabled = ${enabled},
        next_run_at = ${enabled ? sql`now()` : sql`next_run_at`},
        updated_at = now()
    from campaigns c
    where a.id = ${agentId}::uuid
      and c.id = a.campaign_id
      and c.user_id = ${ctx.dbUserId}::uuid
    returning a.id`;
  if (rows.length === 0) return { ok: false, error: "Agent not found." };
  revalidatePath("/agents");
  revalidatePath(`/agents/${agentId}`);
  return { ok: true };
}

export type LeadSearchStatus = {
  searching: boolean;
  agentName: string;
};

// One-shot schema self-heal: only ALTER if a cheap probe fails (missing columns).
// Never run DDL on every warm request — it was adding latency + pool pressure.
let leadSearchColumnsReady: Promise<void> | null = null;

function ensureLeadSearchColumns(): Promise<void> {
  if (!leadSearchColumnsReady) {
    leadSearchColumnsReady = (async () => {
      const sql = getSql();
      try {
        await sql`select lead_search_status, lead_search_started_at from agents limit 0`;
        return; // columns exist
      } catch {
        /* migrate path */
      }
      await sql`
        alter table agents
          add column if not exists lead_search_status text not null default 'idle'`;
      await sql`
        alter table agents
          add column if not exists lead_search_started_at timestamptz`;
    })().catch((err) => {
      // Allow a later request to retry if this attempt failed.
      leadSearchColumnsReady = null;
      throw err;
    });
  }
  return leadSearchColumnsReady;
}

// Whether voyagerwatcher is actively listening for intent signals for this
// user's campaign. Powers the app-wide calm "watching" toast (not a long wait).
// Stale "searching" older than 48h is auto-cleared (watcher crash safety).
export async function getActiveLeadSearch(): Promise<LeadSearchStatus> {
  const idle: LeadSearchStatus = { searching: false, agentName: "" };
  try {
    const ctx = await getOnboardingContext();
    if (!ctx?.campaignId || !ctx.dbUserId) return idle;

    await ensureLeadSearchColumns();
    const sql = getSql();
    const [row] = await sql<
      {
        lead_search_status: string | null;
        lead_search_started_at: string | null;
        name: string | null;
      }[]
    >`
      select a.lead_search_status, a.lead_search_started_at, a.name
      from agents a
      join campaigns c on c.id = a.campaign_id
      where a.campaign_id = ${ctx.campaignId}::uuid
        and c.user_id = ${ctx.dbUserId}::uuid
      limit 1`;
    if (!row) return idle;

    const status = (row.lead_search_status ?? "idle").toLowerCase();
    if (status !== "searching") {
      return { searching: false, agentName: row.name ?? "" };
    }

    // Auto-heal stuck flag if batch started more than 48 hours ago (safe slow fills).
    if (row.lead_search_started_at) {
      const started = new Date(row.lead_search_started_at).getTime();
      const fortyEightHours = 48 * 60 * 60 * 1000;
      if (Number.isFinite(started) && Date.now() - started > fortyEightHours) {
        await sql`
          update agents
          set lead_search_status = 'idle', updated_at = now()
          where campaign_id = ${ctx.campaignId}::uuid
            and lead_search_status = 'searching'`;
        return { searching: false, agentName: row.name ?? "" };
      }
    }

    return { searching: true, agentName: row.name ?? "" };
  } catch {
    // Never break the app shell if schema/DB is mid-migrate.
    return idle;
  }
}

export async function getAgents() {
  const data = await processGtmData();
  return data.agents || [];
}

export async function getAgent(id: string) {
  const agents = await getAgents();
  return agents.find((a) => a.id === id) || null;
}

export async function getAgentCompanies(agentId: string) {
  const data = await processGtmData();
  return data.companies.filter((c) => c.agentId === agentId);
}

export async function getAgentContacts(agentId: string) {
  const data = await processGtmData();
  return data.contacts.filter((c) => c.agentId === agentId);
}

export async function getAgentDrafts(agentId: string) {
  const data = await processGtmData();
  // Map drafts that belong to the agent's contacts
  const agentContacts = await getAgentContacts(agentId);
  const contactIds = new Set(agentContacts.map((c) => c.id));
  return data.drafts.filter((d) => contactIds.has(d.contactId));
}

export async function getAgentActivities(agentId: string) {
  const data = await processGtmData();
  return data.activities.filter((a) => a.agentId === agentId);
}

/** Live ops strip: discovery schedule + LinkedIn auto-outreach caps. */
export type AgentOpsStatus = {
  agentId: string;
  campaignId: string;
  agentRunning: boolean;
  leadsSourcingEnabled: boolean;
  /** ISO next discovery batch (≥35 new leads). */
  nextRunAt: string | null;
  lastRunAt: string | null;
  intervalHours: number;
  batchTarget: number;
  contactsCount: number;
  linkedinConnected: boolean;
  autoInvite: boolean;
  autoMessage: boolean;
  dryRun: boolean;
  invitesUsed24h: number;
  inviteCap: number;
  messagesUsed24h: number;
  messageCap: number;
  queueDepth: number;
  nextInviteWindowAt: string | null;
};

const DISCOVERY_INTERVAL_HOURS = 8;
const BATCH_TARGET = 35;
const INVITE_CAP = 10;
const MESSAGE_CAP = 10;

export async function getAgentOpsStatus(agentId: string): Promise<AgentOpsStatus | null> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return null;
  const sql = getSql();
  const [row] = await sql<
    {
      agent_id: string;
      campaign_id: string;
      agent_status: string;
      leads_sourcing_enabled: boolean | null;
      next_run_at: string | null;
      last_run_at: string | null;
      auto_invite: boolean | null;
      auto_message: boolean | null;
      dry_run: boolean | null;
      next_invite_window_at: string | null;
      invites_24h: number;
      messages_24h: number;
      queue_depth: number;
      unipile: string | null;
      li_at: string | null;
    }[]
  >`
    select
      a.id::text as agent_id,
      a.campaign_id::text as campaign_id,
      a.status as agent_status,
      coalesce(a.leads_sourcing_enabled, true) as leads_sourcing_enabled,
      a.next_run_at,
      a.last_run_at,
      coalesce(a.linkedin_auto_invite_enabled, false) as auto_invite,
      coalesce(a.linkedin_auto_message_on_accept_enabled, false) as auto_message,
      coalesce(a.linkedin_dry_run, true) as dry_run,
      a.next_invite_window_at,
      (select count(*)::int from linkedin_invites li
         join campaigns c2 on c2.id = li.campaign_id
         where c2.user_id = c.user_id
           and li.sent_at is not null
           and li.sent_at > now() - interval '24 hours') as invites_24h,
      (select count(*)::int from outreach_messages om
         join campaigns c3 on c3.id = om.campaign_id
         where c3.user_id = c.user_id
           and om.channel = 'linkedin'
           and om.status = 'sent'
           and om.sent_at is not null
           and om.sent_at > now() - interval '24 hours') as messages_24h,
      (select count(*)::int from linkedin_invites li
         where li.campaign_id = a.campaign_id and li.status = 'queued') as queue_depth,
      (select nullif(btrim(os.unipile_account_id), '') from onboarding_states os
         where os.user_id = c.user_id limit 1) as unipile,
      (select nullif(btrim(os.linkedin_li_at), '') from onboarding_states os
         where os.user_id = c.user_id limit 1) as li_at
    from agents a
    join campaigns c on c.id = a.campaign_id
    where a.id = ${agentId}::uuid
      and c.user_id = ${ctx.dbUserId}::uuid
    limit 1`;

  if (!row) return null;

  // Self-heal: UI shows 8h but DB may still hold next_run from the old 14h gap.
  // Clamp next_run_at to last_run + DISCOVERY_INTERVAL_HOURS and persist.
  let nextRunAt = row.next_run_at;
  if (row.last_run_at) {
    const lastMs = new Date(row.last_run_at).getTime();
    const maxNextMs = lastMs + DISCOVERY_INTERVAL_HOURS * 60 * 60 * 1000;
    const nextMs = row.next_run_at ? new Date(row.next_run_at).getTime() : NaN;
    if (!Number.isFinite(nextMs) || nextMs > maxNextMs + 60_000) {
      const clamped = new Date(maxNextMs).toISOString();
      nextRunAt = clamped;
      try {
        await sql`
          update agents
          set next_run_at = ${clamped}::timestamptz, updated_at = now()
          where id = ${agentId}::uuid
            and (
              next_run_at is null
              or next_run_at > ${clamped}::timestamptz + interval '1 minute'
            )`;
      } catch {
        /* non-fatal — still return clamped for display */
      }
    }
  }

  // Exact same list as the Contacts table (product filters + agent scope).
  const visible = await getAgentContacts(agentId);

  const linkedinConnected = !!(row.unipile || row.li_at);
  return {
    agentId: row.agent_id,
    campaignId: row.campaign_id,
    agentRunning: (row.agent_status || "").toLowerCase() !== "paused",
    leadsSourcingEnabled: row.leads_sourcing_enabled ?? true,
    nextRunAt,
    lastRunAt: row.last_run_at,
    intervalHours: DISCOVERY_INTERVAL_HOURS,
    batchTarget: BATCH_TARGET,
    contactsCount: visible.length,
    linkedinConnected,
    autoInvite: row.auto_invite ?? false,
    autoMessage: row.auto_message ?? false,
    dryRun: row.dry_run ?? true,
    invitesUsed24h: row.invites_24h ?? 0,
    inviteCap: INVITE_CAP,
    messagesUsed24h: row.messages_24h ?? 0,
    messageCap: MESSAGE_CAP,
    queueDepth: row.queue_depth ?? 0,
    nextInviteWindowAt: row.next_invite_window_at,
  };
}

/** Schedule the next discovery sweep ASAP (scheduler picks it up within ~15m, or sooner). */
export async function scheduleDiscoveryNow(
  agentId: string
): Promise<{ ok: boolean; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return { ok: false, error: "Not signed in." };
  const sql = getSql();
  const rows = await sql`
    update agents a
    set leads_sourcing_enabled = true,
        next_run_at = now(),
        updated_at = now()
    from campaigns c
    where a.id = ${agentId}::uuid
      and c.id = a.campaign_id
      and c.user_id = ${ctx.dbUserId}::uuid
    returning a.id, a.campaign_id::text as campaign_id, c.user_id::text as user_id`;
  if (rows.length === 0) return { ok: false, error: "Agent not found." };

  // Best-effort immediate run via Go server (falls back to 8h scheduler if offline).
  const GO_API_URL = process.env.GO_API_URL ?? "http://localhost:8090";
  const r = rows[0] as { campaign_id: string; user_id: string };
  try {
    await fetch(`${GO_API_URL}/v1/discovery/run-mixed`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ user_id: r.user_id, campaign_id: r.campaign_id }),
      cache: "no-store",
    });
  } catch {
    /* scheduler will still pick next_run_at = now() */
  }
  revalidatePath("/agents");
  revalidatePath(`/agents/${agentId}`);
  return { ok: true };
}

/**
 * Turn on auto-invite + auto-message for this agent (real sends when not dry-run).
 * Requires LinkedIn connected. Caps remain 10 invites / 10 messages per 24h.
 */
export async function enableAutoOutreach(
  agentId: string,
  enabled: boolean
): Promise<{ ok: boolean; error?: string }> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return { ok: false, error: "Not signed in." };
  const sql = getSql();

  if (enabled) {
    const [li] = await sql<{ ok: boolean }[]>`
      select (
        exists (
          select 1 from onboarding_states os
          where os.user_id = ${ctx.dbUserId}::uuid
            and (
              (os.unipile_account_id is not null and btrim(os.unipile_account_id) <> '')
              or (os.linkedin_li_at is not null and btrim(os.linkedin_li_at) <> '')
            )
        )
      ) as ok`;
    if (!li?.ok) {
      return { ok: false, error: "Connect LinkedIn first (Agent → Settings or the module above)." };
    }
  }

  const rows = await sql`
    update agents a
    set linkedin_auto_invite_enabled = ${enabled},
        linkedin_auto_message_on_accept_enabled = ${enabled},
        linkedin_dry_run = ${!enabled},
        next_invite_window_at = case
          when ${enabled} and next_invite_window_at is null then now()
          when ${enabled} then least(coalesce(next_invite_window_at, now()), now())
          else next_invite_window_at
        end,
        updated_at = now()
    from campaigns c
    where a.id = ${agentId}::uuid
      and c.id = a.campaign_id
      and c.user_id = ${ctx.dbUserId}::uuid
    returning a.id`;
  if (rows.length === 0) return { ok: false, error: "Agent not found." };
  revalidatePath("/agents");
  revalidatePath(`/agents/${agentId}`);
  return { ok: true };
}

/** Priority rank for Agent signal feed (lower = higher priority). */
function signalPriority(kind: string): number {
  switch (kind) {
    case "job_change":
      return 0;
    case "hiring":
    case "icp_match":
      return 1;
    default:
      return 99;
  }
}

export type IntentSignal = {
  id: string;
  signalKind: string;
  personName: string;
  personTitle: string;
  personLinkedInUrl: string;
  companyName: string;
  companyDomain: string;
  sourceUrl: string;
  textSnippet: string;
  observedAt: string;
  priority: number;
};

// Live ICP-matched signals for an agent campaign, ordered by priority then recency.
export async function getAgentIntentSignals(agentId: string): Promise<IntentSignal[]> {
  const ctx = await getOnboardingContext();
  if (!ctx?.dbUserId) return [];
  const sql = getSql();
  const rows = await sql<
    {
      id: string;
      signal_kind: string;
      person_name: string;
      person_title: string;
      person_linkedin_url: string;
      company_name: string;
      company_domain: string;
      source_url: string;
      text_snippet: string;
      observed_at: string;
    }[]
  >`
    select s.id, s.signal_kind, s.person_name, s.person_title, s.person_linkedin_url,
           s.company_name, s.company_domain, s.source_url, s.text_snippet, s.observed_at
    from linkedin_signals s
    join campaigns c on c.id = s.campaign_id
    join agents a on a.campaign_id = c.id
    where a.id = ${agentId}::uuid
      and c.user_id = ${ctx.dbUserId}::uuid
      and s.icp_match = true
    order by s.observed_at desc
    limit 200`;

  return rows
    .map((r) => ({
      id: r.id,
      signalKind: r.signal_kind,
      personName: r.person_name,
      personTitle: r.person_title,
      personLinkedInUrl: r.person_linkedin_url,
      companyName: r.company_name,
      companyDomain: r.company_domain,
      sourceUrl: r.source_url,
      textSnippet: r.text_snippet,
      observedAt: r.observed_at,
      priority: signalPriority(r.signal_kind),
    }))
    .sort((a, b) => a.priority - b.priority || (a.observedAt < b.observedAt ? 1 : -1));
}
