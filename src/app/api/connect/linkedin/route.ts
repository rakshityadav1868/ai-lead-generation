import { auth } from "@/lib/server/auth";
import { NextRequest, NextResponse } from "next/server";
import { createLinkedInAuthLink, isUnipileConfigured } from "@/lib/server/unipile";
import { getAppBaseUrl } from "@/lib/server/runtime-config";
import { createLinkedInConnectToken } from "@/lib/server/data";
import {
  isCallbackUrlReachable,
  type LinkedInConnectErrorCode,
} from "@/lib/linkedin-connect-errors";

export const dynamic = "force-dynamic";

/**
 * Map a failure to something the operator can act on. Unipile answers 401 for
 * both a missing and a rejected key, and every cause here is a configuration
 * problem that retrying will never clear — so the code is carried through to
 * the UI instead of collapsing into a generic "please try again".
 */
function classifyFailure(error: unknown): LinkedInConnectErrorCode {
  const status = (error as { status?: number })?.status;
  if (status === 401 || status === 403) return "credentials_rejected";
  const message = error instanceof Error ? error.message : "";
  if (/not configured/i.test(message)) return "not_configured";
  return "unknown";
}

export async function GET(request: NextRequest) {
  const { userId } = await auth();
  const appUrl = getAppBaseUrl();
  if (!userId) {
    return NextResponse.redirect(new URL("/login", appUrl));
  }

  // Existing users reconnect via flow=reconnect so Unipile returns to the
  // standalone reconnect pages instead of the new-user onboarding success step.
  const isReconnect = request.nextUrl.searchParams.get("flow") === "reconnect";
  const failureBase = isReconnect ? "/reconnect" : "/connect";
  const fail = (code: LinkedInConnectErrorCode) =>
    NextResponse.redirect(new URL(`${failureBase}?error=${code}`, appUrl));

  const notifyUrl = `${appUrl}/api/connect/callback`;

  // Preflight before sending anyone through a LinkedIn login that cannot
  // complete: Unipile delivers the result to notify_url from its own servers.
  if (!isUnipileConfigured()) {
    console.error("[connect/linkedin] Unipile is not configured (UNIPILE_DSN / UNIPILE_API_KEY).");
    return fail("not_configured");
  }
  if (!isCallbackUrlReachable(notifyUrl)) {
    console.error(
      `[connect/linkedin] APP_BASE_URL is not publicly reachable (${appUrl}); ` +
        "Unipile cannot deliver the connection callback. Use a public HTTPS URL or a tunnel.",
    );
    return fail("unreachable_callback");
  }

  try {
    const callbackToken = await createLinkedInConnectToken(userId);
    const url = await createLinkedInAuthLink({
      callbackToken,
      successRedirectUrl: `${appUrl}${isReconnect ? "/reconnect/success" : "/connect/success"}`,
      failureRedirectUrl: `${appUrl}${failureBase}?error=unknown`,
      notifyUrl,
    });

    return NextResponse.redirect(url);
  } catch (error) {
    const message = error instanceof Error ? error.message : "LinkedIn auth link failed.";
    const code = classifyFailure(error);
    console.error(`[connect/linkedin] failed to create Unipile auth link (${code}):`, message);
    return fail(code);
  }
}
