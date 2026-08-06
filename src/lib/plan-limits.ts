import type { WorkspaceBilling } from "@/lib/server/types";
import { isUnmeteredSelfHostedDeployment } from "./runtime-mode.ts";

export type PlanLimits = {
  linkedInAccounts: number;
  agents: number;
  campaigns: number;
  dailyDiscoveredLeads: number;
};

export function planLimits(plan: WorkspaceBilling["plan"] | undefined): PlanLimits {
  // Must agree with entitlementsFor: this is the enforcement half. Callers reach
  // planLimits() directly (data.ts caps, automation daily-lead cap, agents UI),
  // so keying it off a different flag meant a self-hosted operator was told
  // "unlimited" and then capped at the solo tier of 1 agent / 1 account.
  if (isUnmeteredSelfHostedDeployment()) {
    return {
      linkedInAccounts: Number.POSITIVE_INFINITY,
      agents: Number.POSITIVE_INFINITY,
      campaigns: Number.POSITIVE_INFINITY,
      dailyDiscoveredLeads: Number.POSITIVE_INFINITY,
    };
  }
  if (plan === "enterprise") {
    return {
      linkedInAccounts: Number.POSITIVE_INFINITY,
      agents: Number.POSITIVE_INFINITY,
      campaigns: Number.POSITIVE_INFINITY,
      dailyDiscoveredLeads: Number.POSITIVE_INFINITY,
    };
  }

  if (plan === "startup") {
    return {
      linkedInAccounts: 3,
      agents: 3,
      campaigns: Number.POSITIVE_INFINITY,
      dailyDiscoveredLeads: 75,
    };
  }

  return {
    linkedInAccounts: 1,
    agents: 1,
    campaigns: 1,
    dailyDiscoveredLeads: 50,
  };
}

export function formatPlanLimit(limit: number) {
  return Number.isFinite(limit) ? String(limit) : "unlimited";
}
