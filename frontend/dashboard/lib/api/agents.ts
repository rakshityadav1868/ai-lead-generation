"use server";

import { processGtmData } from "./helper";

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
