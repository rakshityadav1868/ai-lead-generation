/**
 * Base URL of the Scout app (auth, dashboard, onboarding).
 * Landing site is separate; CTAs hand off here.
 */
export function appBaseUrl(): string {
  // Every value here must be NEXT_PUBLIC_: these URLs are rendered into CTAs in
  // the browser, and the bundler only inlines literal process.env.NEXT_PUBLIC_*
  // references. The localhost fallback is for local development only — set
  // NEXT_PUBLIC_DASHBOARD_URL on the deployed landing site or every "Get
  // started" button sends visitors to their own machine.
  const raw =
    process.env.NEXT_PUBLIC_DASHBOARD_URL ||
    process.env.NEXT_PUBLIC_APP_URL ||
    "http://localhost:3001";
  return raw.replace(/\/$/, "");
}

export function loginUrl(next?: string): string {
  const base = `${appBaseUrl()}/login`;
  if (!next) return base;
  return `${base}?next=${encodeURIComponent(next)}`;
}

export function signupUrl(website?: string): string {
  const base = `${appBaseUrl()}/signup`;
  if (!website?.trim()) return base;
  return `${base}?website=${encodeURIComponent(website.trim())}`;
}
