/**
 * Support identity for the in-app contact screen.
 *
 * Every address and social handle is operator-supplied: this repo ships no
 * hardcoded accounts, so a fresh install shows the contact form and hides the
 * channels nobody has configured yet.
 */

function env(name: string) {
  return process.env[name]?.trim() || "";
}

/** Public customer support / feedback address. */
export function supportEmail() {
  return env("NEXT_PUBLIC_SUPPORT_EMAIL") || env("HOSTED_SUPPORT_EMAIL");
}

/** Primary ops contact shown on the in-app contact screen. */
export function contactEmail() {
  return env("NEXT_PUBLIC_CONTACT_EMAIL") || env("HOSTED_CONTACT_EMAIL") || supportEmail();
}

/** Profile URL for each optional social channel, empty when unconfigured. */
export function contactLinkedInUrl() {
  return env("NEXT_PUBLIC_CONTACT_LINKEDIN_URL");
}

export function contactXUrl() {
  return env("NEXT_PUBLIC_CONTACT_X_URL");
}

export function contactTelegramUrl() {
  return env("NEXT_PUBLIC_CONTACT_TELEGRAM_URL");
}

export function contactWhopUrl() {
  return env("NEXT_PUBLIC_CONTACT_WHOP_URL");
}

/** Last path segment of a profile URL, used as the card's subtitle. */
export function handleFromUrl(url: string) {
  const trimmed = url.replace(/\/+$/, "");
  const segment = trimmed.slice(trimmed.lastIndexOf("/") + 1);
  return segment ? `@${segment}` : url;
}
