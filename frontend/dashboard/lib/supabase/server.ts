// Server Supabase client - for Server Components, Server Actions, and
// Route Handlers. Sessions live in httpOnly cookies managed by @supabase/ssr.

import { cookies } from "next/headers";
import { createServerClient } from "@supabase/ssr";
import { getSupabaseEnv } from "./config";

export async function createClient() {
  const { url, anonKey } = getSupabaseEnv();
  const cookieStore = await cookies();

  return createServerClient(url, anonKey, {
    cookies: {
      getAll() {
        return cookieStore.getAll();
      },
      setAll(cookiesToSet) {
        try {
          cookiesToSet.forEach(({ name, value, options }) =>
            cookieStore.set(name, value, options)
          );
        } catch {
          // Called from a Server Component - safe to ignore because the
          // middleware refreshes sessions before rendering.
        }
      },
    },
  });
}
