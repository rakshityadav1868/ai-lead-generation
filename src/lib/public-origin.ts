/**
 * The public origin of this deployment, in one place.
 *
 * Every URL the outside world sees — OAuth-style callbacks, provider webhooks,
 * canonical/OG metadata, API examples — has to agree on this. Previously each
 * caller did its own `process.env.X || "http://localhost:3000"`, which meant a
 * deployment that forgot one variable didn't fail: it silently published
 * localhost URLs. Unipile then couldn't deliver connection callbacks, and
 * crawlers saw localhost canonicals.
 *
 * Resolution order:
 *   1. APP_BASE_URL / NEXT_PUBLIC_APP_URL / NEXT_PUBLIC_SITE_URL — explicit wins
 *   2. Vercel's own deployment URL, so a Vercel deploy works with nothing set
 *   3. localhost, development only
 *
 * Pure and env-injectable so it can be unit-tested without touching the process.
 */

const DEV_FALLBACK = "http://localhost:3000";

function clean(value: string | undefined) {
  return value?.trim().replace(/\/$/, "") || "";
}

/** Vercel exposes bare hostnames (no scheme); they are always HTTPS. */
function fromVercel(env: NodeJS.ProcessEnv) {
  // Stable production domain first: VERCEL_URL is the per-deployment host, so
  // using it for webhooks would point providers at a deployment that later
  // gets superseded.
  const host = clean(env.VERCEL_PROJECT_PRODUCTION_URL) || clean(env.VERCEL_URL);
  return host ? `https://${host.replace(/^https?:\/\//, "")}` : "";
}

export function resolvePublicOrigin(env: NodeJS.ProcessEnv = process.env): string {
  const explicit =
    clean(env.APP_BASE_URL) || clean(env.NEXT_PUBLIC_APP_URL) || clean(env.NEXT_PUBLIC_SITE_URL);
  if (explicit) return explicit;

  const vercel = fromVercel(env);
  if (vercel) return vercel;

  return DEV_FALLBACK;
}

/**
 * Client-bundle version. Only NEXT_PUBLIC_* variables exist in the browser, and
 * the bundler can only inline them when they appear as literal
 * `process.env.NEXT_PUBLIC_X` expressions — a dynamic lookup through an env
 * object compiles to undefined. So this is written out longhand on purpose;
 * do not "simplify" it to call resolvePublicOrigin().
 *
 * Used by client components that display this deployment's own URLs (the API
 * keys screen shows MCP/REST endpoints the user copies), where falling back to
 * localhost would hand them a dead address.
 */
export function resolvePublicOriginForClient(): string {
  return (
    clean(process.env.NEXT_PUBLIC_SITE_URL) ||
    clean(process.env.NEXT_PUBLIC_APP_URL) ||
    // Vercel exposes this one to the browser when the project opts in.
    (clean(process.env.NEXT_PUBLIC_VERCEL_PROJECT_PRODUCTION_URL)
      ? `https://${clean(process.env.NEXT_PUBLIC_VERCEL_PROJECT_PRODUCTION_URL)}`
      : "") ||
    DEV_FALLBACK
  );
}

/**
 * True when the resolved origin is only reachable from the machine that runs
 * the server. Callers that hand a URL to a third party should refuse rather
 * than publish it.
 */
export function isLoopbackOrigin(origin: string): boolean {
  try {
    const host = new URL(origin).hostname.toLowerCase();
    return (
      host === "localhost" ||
      host.endsWith(".localhost") ||
      host === "127.0.0.1" ||
      host === "::1" ||
      host === "[::1]" ||
      host === "0.0.0.0"
    );
  } catch {
    return false;
  }
}

/**
 * Same resolution, but refuses to hand back a localhost origin in production.
 * A production deployment publishing localhost is always a misconfiguration,
 * and failing loudly at the point of use beats emitting a dead URL.
 */
export function requirePublicOrigin(env: NodeJS.ProcessEnv = process.env): string {
  const origin = resolvePublicOrigin(env);
  if (env.NODE_ENV === "production" && isLoopbackOrigin(origin)) {
    throw new Error(
      "[config] No public origin is configured. Set APP_BASE_URL (or NEXT_PUBLIC_SITE_URL) " +
        "to this deployment's public HTTPS URL.",
    );
  }
  return origin;
}
