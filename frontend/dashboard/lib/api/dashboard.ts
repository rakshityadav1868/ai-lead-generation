"use server";

import { processGtmData } from "./helper";

export async function getDashboardKpis() {
  const data = await processGtmData();
  const agents = data.agents || [];
  
  const activeAgents = agents.filter((a) => a.status === "Running").length;
  const companiesDiscovered = data.companies.length;
  const decisionMakers = data.contacts.length;
  const qualifiedContacts = data.companies.filter((c) => c.status === "Qualified").length;
  const draftsReady = data.contacts.filter((c) => c.status === "Draft Ready").length;
  const replies = data.contacts.filter((c) => c.status === "Replied").length;

  return {
    activeAgents,
    companiesDiscovered,
    decisionMakers,
    qualifiedContacts,
    draftsReady,
    replies,
  };
}

export async function getRunningAgents() {
  const data = await processGtmData();
  return (data.agents || []).filter((a) => a.status === "Running");
}

export async function getRecentQualifiedContacts() {
  const data = await processGtmData();
  // Filter for qualified/draft ready contacts and return first 5
  return data.contacts.slice(0, 5);
}

export async function getRecentActivities() {
  const data = await processGtmData();
  return data.activities.slice(0, 15);
}

export async function getWorkspaceSettings() {
  const { readJsonFile } = require("./helper");
  const profile = await readJsonFile("business-profile.json") || {};
  const config = await readJsonFile("campaign-config.json") || {};
  
  return {
    workspaceName: profile.name || "Scout HQ",
    userName: "Founder",
    email: "founder@traceroot.ai",
    website: profile.website_url || "https://traceroot.ai/",
    llmProvider: "claude",
    tone: "Plain, specific, and short. Lead with the prospect's situation, never with features. No buzzwords."
  };
}

export async function getSidebarPulse() {
  const { readJsonFile } = require("./helper");
  const config = await readJsonFile("campaign-config.json") || {};
  const signalsCount = config.buying_signals?.length || 0;
  const countries = config.ideal_customer?.countries || [];
  const regionsText = countries.length > 0 ? countries.join(" & ") : "target regions";
  return {
    signalsCount,
    regionsText,
  };
}
