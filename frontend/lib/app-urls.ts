/**
 * Base URL of the Scout app (auth, dashboard, onboarding).
 * Landing site is separate; CTAs hand off here.
 */
export function appBaseUrl(): string {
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
