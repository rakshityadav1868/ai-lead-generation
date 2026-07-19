// Read-only helper for the current authenticated user, normalized for the UI.

import { cache } from "react";
import { createClient } from "@/lib/supabase/server";
import { isSupabaseConfigured } from "@/lib/supabase/config";

export type SessionUser = {
  id: string;
  name: string;
  email: string;
  avatarUrl: string | null;
  initials: string;
};

// Request-scoped: layout + every processGtmData / page used to re-hit Supabase Auth.
export const getSessionUser = cache(async (): Promise<SessionUser | null> => {
  if (!isSupabaseConfigured()) return null;

  const supabase = await createClient();
  const {
    data: { user },
  } = await supabase.auth.getUser();
  if (!user) return null;

  const meta = user.user_metadata ?? {};
  const email = user.email ?? "";
  const name: string =
    meta.full_name || meta.name || (email ? email.split("@")[0] : "Account");
  const avatarUrl: string | null = meta.avatar_url || meta.picture || null;
  const initials = name
    .split(/\s+/)
    .map((part: string) => part[0])
    .filter(Boolean)
    .slice(0, 2)
    .join("")
    .toUpperCase();

  return { id: user.id, name, email, avatarUrl, initials: initials || "?" };
});
