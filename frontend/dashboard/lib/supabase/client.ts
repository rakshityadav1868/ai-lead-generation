// Browser Supabase client — for use inside Client Components only.
// Auth mutations (sign in / sign out) go through server actions in
// lib/auth/actions.ts; this client exists for client-side session reads.

import { createBrowserClient } from "@supabase/ssr";
import { getSupabaseEnv } from "./config";

export function createClient() {
  const { url, anonKey } = getSupabaseEnv();
  return createBrowserClient(url, anonKey);
}
