// Middleware Supabase client — refreshes the auth session on every request
// and reports the current user so middleware.ts can enforce route access.

import { createServerClient } from "@supabase/ssr";
import { NextResponse, type NextRequest } from "next/server";
import type { User } from "@supabase/supabase-js";
import { getSupabaseEnv, isSupabaseConfigured } from "./config";

export async function updateSession(
  request: NextRequest
): Promise<{ user: User | null; response: NextResponse }> {
  if (!isSupabaseConfigured()) {
    // Without env vars nobody can authenticate, so protected routes stay
    // locked (middleware.ts redirects when user is null).
    return { user: null, response: NextResponse.next({ request }) };
  }

  let response = NextResponse.next({ request });
  const { url, anonKey } = getSupabaseEnv();

  const supabase = createServerClient(url, anonKey, {
    cookies: {
      getAll() {
        return request.cookies.getAll();
      },
      setAll(cookiesToSet) {
        cookiesToSet.forEach(({ name, value }) =>
          request.cookies.set(name, value)
        );
        response = NextResponse.next({ request });
        cookiesToSet.forEach(({ name, value, options }) =>
          response.cookies.set(name, value, options)
        );
      },
    },
  });

  // getUser() validates the JWT against Supabase — do not trust getSession()
  // in middleware.
  const {
    data: { user },
  } = await supabase.auth.getUser();

  return { user, response };
}
