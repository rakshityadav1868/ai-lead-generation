import "server-only";

import { isUnmeteredSelfHostedDeployment } from "@/lib/runtime-mode";
import { planLimits, type PlanLimits } from "@/lib/plan-limits";
import type { Workspace } from "./types";

export type Entitlements = {
  planId: "self-hosted" | NonNullable<Workspace["billing"]>["plan"] | "solo";
  subscriptionActive: boolean;
  billingManaged: boolean;
  limits: PlanLimits;
};

const unlimited: PlanLimits = {
  linkedInAccounts: Number.POSITIVE_INFINITY,
  agents: Number.POSITIVE_INFINITY,
  campaigns: Number.POSITIVE_INFINITY,
  dailyDiscoveredLeads: Number.POSITIVE_INFINITY,
};

// One-shot so a per-workspace call in a hot loop can't flood the log.
let warnedAboutContradictoryBillingConfig = false;
let warnedAboutSelfHostedBypass = false;

/**
 * The self-hosted bypass is refused when a billing provider is configured, and
 * that refusal is otherwise invisible: the workspace simply has no `billing`
 * record, so it reads as unsubscribed and the automation tick skips every agent
 * with no error anywhere. That silent failure is the exact bug this module was
 * just fixed for, so say it out loud instead.
 */
function warnIfContradictoryBillingConfig() {
  if (warnedAboutContradictoryBillingConfig) return;
  if (process.env.RUN_LOCALLY?.trim().toUpperCase() !== "TRUE") return;
  if (!process.env.WHOP_API_KEY?.trim()) return;
  warnedAboutContradictoryBillingConfig = true;
  console.warn(
    "[entitlements] RUN_LOCALLY=TRUE but WHOP_API_KEY is set, so billing is enforced and " +
      "the self-hosted bypass is refused. Workspaces without a billing record will have no " +
      "active subscription and their agents will not run. Unset one of the two.",
  );
}

export function entitlementsFor(workspace: Pick<Workspace, "billing">): Entitlements {
  warnIfContradictoryBillingConfig();
  // Deployment shape, not auth provider: a self-hosted install that adds
  // Clerk for Google login is still self-hosted and still unmetered.
  if (isUnmeteredSelfHostedDeployment()) {
    // Say it once. This grants every workspace an unlimited, always-active plan
    // and disables billing globally — if that ever happens on a deployment
    // meant to charge (a typo'd or rotated WHOP_API_KEY would do it), the only
    // other symptom is revenue quietly going to zero.
    if (!warnedAboutSelfHostedBypass) {
      warnedAboutSelfHostedBypass = true;
      console.warn(
        "[entitlements] self-hosted mode (RUN_LOCALLY=TRUE, no billing provider): " +
          "billing is disabled and every workspace gets unlimited entitlements.",
      );
    }
    return {
      planId: "self-hosted",
      subscriptionActive: true,
      billingManaged: false,
      limits: unlimited,
    };
  }
  const active = workspace.billing?.status === "active" || workspace.billing?.status === "bypassed";
  const plan = workspace.billing?.plan || "solo";
  return { planId: plan, subscriptionActive: active, billingManaged: true, limits: planLimits(plan) };
}
