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
 * The operator's own statement that this is a self-hosted install.
 *
 * Deliberately separate from isLocalMode(), which answers "which auth provider"
 * and flips to hosted the moment Clerk keys appear. Conflating the two silently
 * un-entitled every self-hosted workspace as soon as an operator pasted Clerk
 * keys to get Google login, and — worse — turned off the dry-run default that
 * keeps a self-hosted box from sending real LinkedIn outreach.
 *
 * Use this for deployment-shape questions that are NOT about money: send
 * safety, onboarding shape, UI affordances. For billing use
 * isUnmeteredSelfHostedDeployment, which adds a fail-closed interlock.
 */
export function isSelfHostedRuntime(env: NodeJS.ProcessEnv = process.env) {
  return env.RUN_LOCALLY?.trim().toUpperCase() === "TRUE";
}

/**
 * A self-hosted install that nobody is billing — the only case that may hand
 * out unlimited, always-active entitlements.
 *
 * RUN_LOCALLY alone fails OPEN here: .env.example ships RUN_LOCALLY=TRUE
 * uncommented, so an operator who copies it, pastes Clerk + Whop keys and never
 * comments out that line would give every workspace a free unlimited plan while
 * the billing routes still take money. A configured billing provider is the
 * honest signal that someone else is metering this deployment — auth provider
 * never was, which is the whole reason these were split.
 *
 * Billing-only. Keep it out of send-safety decisions: an operator who sets a
 * billing key should not thereby lose an outreach kill-switch.
 */
export function isUnmeteredSelfHostedDeployment(env: NodeJS.ProcessEnv = process.env) {
  return isSelfHostedRuntime(env) && !env.WHOP_API_KEY?.trim();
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
