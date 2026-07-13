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
