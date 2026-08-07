/**
 * Why "Connect LinkedIn" failed, in a form the UI can show the operator.
 *
 * The connect route used to funnel every failure into `?error=1` and render
 * "Connection failed. Please try again." Retrying never helps for any of the
 * causes below — they are all configuration or credential problems — so the
 * operator is left guessing, and the real reason exists only in a server log
 * they may not be watching.
 *
 * Pure module (no `server-only`): the route classifies, the client renders.
 */
export type LinkedInConnectErrorCode =
  | "not_configured"
  | "credentials_rejected"
  | "unreachable_callback"
  | "unknown";

const MESSAGES: Record<LinkedInConnectErrorCode, string> = {
  not_configured:
    "LinkedIn connection isn't configured on this server. Set UNIPILE_DSN and UNIPILE_API_KEY, then restart.",
  credentials_rejected:
    "The Unipile API rejected this server's credentials. The key may have been rotated, revoked, or the subscription may have lapsed — check the Unipile dashboard and update UNIPILE_API_KEY.",
  unreachable_callback:
    "APP_BASE_URL points at localhost, which Unipile's servers can't reach to deliver the connection callback. Use a public HTTPS URL (a tunnel works for local development).",
  unknown: "Connection failed. Please try again.",
};

export function isLinkedInConnectErrorCode(
  value: string | undefined,
): value is LinkedInConnectErrorCode {
  return Boolean(value && value in MESSAGES);
}

export function linkedInConnectErrorMessage(value: string | undefined): string {
  return isLinkedInConnectErrorCode(value) ? MESSAGES[value] : MESSAGES.unknown;
}

/**
 * Unipile must POST the connection result to `notify_url` from its own servers.
 * A loopback or unresolvable-from-the-internet host silently breaks that leg:
 * the browser can finish the hosted login and still leave the account unsaved,
 * which looks like a hang rather than a misconfiguration. Checked up front so
 * the operator is told before they walk through a LinkedIn login for nothing.
 */
export function isCallbackUrlReachable(url: string): boolean {
  let parsed: URL;
  try {
    parsed = new URL(url);
  } catch {
    return false;
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") return false;
  const host = parsed.hostname.toLowerCase();
  if (host === "localhost" || host.endsWith(".localhost")) return false;
  if (host === "127.0.0.1" || host === "::1" || host === "[::1]") return false;
  if (host === "0.0.0.0") return false;
  // Private ranges are routable on a LAN but not from Unipile's network.
  if (/^10\./.test(host)) return false;
  if (/^192\.168\./.test(host)) return false;
  if (/^172\.(1[6-9]|2\d|3[01])\./.test(host)) return false;
  // A bare hostname with no dot cannot resolve publicly.
  if (!host.includes(".")) return false;
  return true;
}
