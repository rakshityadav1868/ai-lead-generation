/**
 * Self-hosted single-workspace mode (password gate, no multi-tenant Clerk).
 *
 * If both Clerk keys are present, hosted auth wins even when RUN_LOCALLY=TRUE.
 * That restores Google / email login without requiring operators to remember to
 * flip the flag after pasting keys.
 */
export function isLocalMode(env: NodeJS.ProcessEnv = process.env) {
  const clerkPublishable = env.NEXT_PUBLIC_CLERK_PUBLISHABLE_KEY?.trim();
  const clerkSecret = env.CLERK_SECRET_KEY?.trim();
  if (clerkPublishable && clerkSecret) {
    return false;
  }
  return env.RUN_LOCALLY?.trim().toUpperCase() === "TRUE";
}

/**
 * True for a self-hosted deployment, regardless of which auth provider it uses.
 *
 * Deliberately separate from isLocalMode(). That one answers "which auth
 * provider" and flips to hosted the moment Clerk keys are present. Billing has
 * to answer a different question — "is this someone's own install?" — and
 * conflating them silently un-entitled every self-hosted workspace the moment
 * an operator pasted Clerk keys to get Google login: entitlementsFor() stopped
 * returning the self-hosted bypass, no workspace had a `billing` record, so
 * hasActiveSubscription() went false and the automation tick skipped every
 * agent with no error anywhere. RUN_LOCALLY is the operator's own statement
 * about the deployment, so it stays authoritative for billing.
 */
export function isSelfHostedDeployment(env: NodeJS.ProcessEnv = process.env) {
  if (env.RUN_LOCALLY?.trim().toUpperCase() !== "TRUE") return false;
  // Interlock. RUN_LOCALLY alone fails OPEN: .env.example ships RUN_LOCALLY=TRUE
  // uncommented, so an operator who copies it, pastes Clerk + Whop keys and
  // never comments out that line would hand every workspace an unlimited free
  // plan — silently, while the billing routes still take money. Previously
  // isLocalMode()'s Clerk check happened to prevent that; keying on RUN_LOCALLY
  // alone removed the only interlock.
  //
  // A configured billing provider is the honest signal that someone else is
  // metering this deployment, and it is the right one: auth provider says
  // nothing about billing, which is the whole reason these were split.
  return !env.WHOP_API_KEY?.trim();
}

/** Explicit opt-in for a passwordless self-hosted welcome screen. */
export function isLocalOpenAccessAllowed(env: NodeJS.ProcessEnv = process.env) {
  return env.LOCAL_ALLOW_OPEN_ACCESS?.trim().toLowerCase() === "true";
}

/**
 * Password is required unless the operator explicitly allows open access.
 * Blank LOCAL_APP_PASSWORD alone is no longer enough to expose a public instance.
 */
export function isLocalPasswordRequired(env: NodeJS.ProcessEnv = process.env) {
  if (isLocalOpenAccessAllowed(env)) {
    return Boolean(env.LOCAL_APP_PASSWORD?.trim());
  }
  return true;
}

export function isAutomationDisabled(env: NodeJS.ProcessEnv = process.env) {
  return env.AUTOMATION_DISABLED?.trim().toLowerCase() === "true";
}
