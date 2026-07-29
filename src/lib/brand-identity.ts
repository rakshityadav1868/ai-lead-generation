/**
 * Hosted product identity.
 *
 * One codebase runs both the managed product and self-hosted installs
 * (`RUN_LOCALLY=TRUE`). That is intentional.
 *
 * - Hosted mode uses these values for public brand, support, and hosted-only
 *   mail (signup welcome, contact form, founder notifications). They are not
 *   secrets - the same addresses appear on the public website.
 * - Every value comes from an env var. This repo ships no baked-in brand
 *   addresses; a deployment configures its own. `RESEND_FROM_EMAIL` is the
 *   single fallback, so a deployment that configures only Resend still sends
 *   from a real address.
 * - Local mode must never depend on these for correctness. Marketing and
 *   hosted mail are gated off; transactional mail uses the operator's own
 *   `RESEND_FROM_EMAIL` only.
 */

function envOr(name: string, fallback: string) {
  const value = process.env[name]?.trim();
  return value || fallback;
}

/** Configured Resend sender, the fallback for every hosted address below. */
function defaultFrom() {
  return process.env.RESEND_FROM_EMAIL?.trim() || "";
}

/** Public customer support / feedback address. */
export function hostedSupportEmail() {
  return envOr("HOSTED_SUPPORT_EMAIL", defaultFrom());
}

/** Primary ops contact shown in marketing and in-app contact. */
export function hostedContactEmail() {
  return envOr("HOSTED_CONTACT_EMAIL", defaultFrom());
}

/** Default From for operational (transactional) mail when Resend is configured. */
export function hostedTransactionalFrom() {
  return envOr("RESEND_FROM_EMAIL", "");
}

/** Hosted-only: contact form sender. */
export function hostedContactFormFrom() {
  return envOr("HOSTED_CONTACT_FORM_FROM", defaultFrom());
}

/** Hosted-only: contact form inbox. */
export function hostedContactFormTo() {
  return envOr("HOSTED_CONTACT_FORM_TO", hostedContactEmail());
}

/** Hosted-only: new-signup internal notification From. */
export function hostedNewSignupFrom() {
  return envOr("HOSTED_NEW_SIGNUP_FROM", defaultFrom());
}

/** Hosted-only: new-signup internal notification To. */
export function hostedNewSignupTo() {
  return envOr("HOSTED_NEW_SIGNUP_TO", hostedContactEmail());
}

/** Hosted-only: marketing welcome From. */
export function hostedWelcomeFrom() {
  return envOr("HOSTED_WELCOME_FROM", defaultFrom());
}

/** Public source repository, shown in app copy as `owner/name`. */
export function hostedGithubRepo() {
  return envOr("HOSTED_GITHUB_REPO", "");
}
