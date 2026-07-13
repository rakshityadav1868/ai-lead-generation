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

/** Priority rank for Agent signal feed (lower = higher priority). */
function signalPriority(kind: string): number {
  switch (kind) {
    case "competitor_engagement":
      return 1;
    case "hiring":
    case "job_change":
    case "pain_post":
      return 2;
    case "funding":
      return 3;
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
