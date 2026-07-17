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

function asStringList(v: unknown): string[] {
  if (!v) return [];
  if (Array.isArray(v)) {
    return v
      .map((it) => {
        if (typeof it === "string") return it;
        if (it && typeof it === "object" && "name" in it) {
          return String((it as { name: unknown }).name ?? "");
        }
        return String(it);
      })
      .filter(Boolean);
  }
  return [];
}

export async function getWorkspaceSettings() {
  const empty = {
    workspaceName: "Scout HQ",
    userName: "Founder",
    website: "",
    isLinkedinConnected: false,
    linkedinEmail: "",
    llmProvider: "claude",
    tone:
      "Plain, specific, and short. Lead with the prospect's situation, never with features. No buzzwords.",
    company: {
      companyName: "",
      website: "",
      industry: "",
      companySize: "",
      valueProposition: "",
      painPoints: "",
      keyFeatures: "",
      socialProof: "",
      linkedinCompanyPage: "",
      autoEnrichEmail: true,
      preventDuplication: true,
    },
  };

  try {
    const ctx = await getOnboardingContext();
    if (!ctx) throw new Error("No onboarding context found");

    const [profile, campaign] = await Promise.all([
      ctx.businessProfileId ? BusinessRepository.getById(ctx.businessProfileId) : null,
      ctx.campaignId ? CampaignRepository.getById(ctx.campaignId) : null,
    ]);

    const isLinkedinConnected = !!(ctx?.linkedinConnected);
    const features = asStringList(profile?.features);
    const pains = asStringList(profile?.pain_points);
    const industries = profile?.target_industries?.length
      ? profile.target_industries
      : campaign?.industries ?? [];
    const sizes = profile?.target_company_sizes?.length
      ? profile.target_company_sizes
      : campaign?.company_sizes ?? [];

    return {
      workspaceName: profile?.name || "Scout HQ",
      userName: "Founder",
      website: profile?.website_url || "",
      isLinkedinConnected,
      linkedinEmail: ctx.linkedinEmail ?? "",
      llmProvider: "claude",
      tone:
        campaign?.communication_style ||
        "Plain, specific, and short. Lead with the prospect's situation, never with features. No buzzwords.",
      company: {
        companyName: profile?.name || "",
        website: profile?.website_url || "",
        industry: industries.join(", "),
        companySize: sizes[0] || sizes.join(", ") || "",
        valueProposition: profile?.tagline || profile?.description || "",
        painPoints: pains.join("\n"),
        keyFeatures: features.join("\n"),
        socialProof: "",
        linkedinCompanyPage: "",
        autoEnrichEmail: true,
        preventDuplication: true,
      },
    };
  } catch (err) {
    console.error("[gtm] getWorkspaceSettings failed - database unavailable?", err);
    return empty;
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
    console.error("[gtm] getSidebarPulse failed - database unavailable?", err);
    return { signalsCount: 0, regionsText: "target regions" };
  }
}
