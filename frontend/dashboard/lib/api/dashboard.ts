"use server";

import { processGtmData } from "./helper";
import { BusinessRepository, CampaignRepository } from "../db/repositories";
import { getOnboardingContext } from "../onboarding/state";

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
  try {
    const ctx = await getOnboardingContext();
    if (!ctx) throw new Error("No onboarding context found");

    const [profile, campaign] = await Promise.all([
      ctx.businessProfileId ? BusinessRepository.getById(ctx.businessProfileId) : null,
      ctx.campaignId ? CampaignRepository.getById(ctx.campaignId) : null,
    ]);

    const isLinkedinConnected = !!(ctx?.linkedinEmail);

    return {
      workspaceName: profile?.name || "Scout HQ",
      userName: "Founder",
      email: "founder@" + (profile?.website_url || "workspace.local")
        .replace(/^https?:\/\//, "")
        .replace(/^www\./, "")
        .replace(/\/.*$/, ""),
      website: profile?.website_url || "",
      isLinkedinConnected,
      llmProvider: "claude",
      tone:
        campaign?.communication_style ||
        "Plain, specific, and short. Lead with the prospect's situation, never with features. No buzzwords.",
    };
  } catch (err) {
    console.error("[gtm] getWorkspaceSettings failed — database unavailable?", err);
    return {
      workspaceName: "Scout HQ",
      userName: "Founder",
      email: "",
      website: "",
      llmProvider: "claude",
      tone: "Plain, specific, and short. Lead with the prospect's situation, never with features. No buzzwords.",
    };
  }
}

export async function getSidebarPulse() {
  try {
    const ctx = await getOnboardingContext();
    const campaign = ctx?.campaignId ? await CampaignRepository.getById(ctx.campaignId) : null;
    const signalsCount = campaign?.buying_signals?.length || 0;
    const countries = campaign?.countries || [];
    const regionsText = countries.length > 0 ? countries.join(" & ") : "target regions";
    return { signalsCount, regionsText };
  } catch (err) {
    console.error("[gtm] getSidebarPulse failed — database unavailable?", err);
    return { signalsCount: 0, regionsText: "target regions" };
  }
}
