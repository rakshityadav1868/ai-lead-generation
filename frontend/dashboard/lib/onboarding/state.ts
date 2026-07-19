// Onboarding state - the database is the source of truth for where a user is
// in the wizard. Server-side only.

import { cache } from "react";
import { getSql } from "@/lib/db/client";
import { getSessionUser, type SessionUser } from "@/lib/auth/user";

// Onboarding: no LinkedIn cookie step, no separate plan review (plan is
// auto-built from ICP). Cookie connect lives only in Settings.
export const STEPS = [
  "business",
  "goals",
  "icp",
  "launch",
] as const;
export type Step = (typeof STEPS)[number] | "done" | "linkedin" | "discovery" | "plan";

export type OnboardingContext = {
  user: SessionUser;
  /** users.id row (may differ from auth uid when the email pre-existed) */
  dbUserId: string;
  currentStep: Step;
  businessProfileId: string | null;
  campaignId: string | null;
  completed: boolean;
  /** LinkedIn email stored in DB (empty string when not yet connected) */
  linkedinEmail: string;
  /** True when a non-empty li_at session cookie is stored for discovery/outreach */
  linkedinConnected: boolean;
};

/**
 * Ensure a `users` row for this session.
 *
 * Postgres has UNIQUE on both `id` (PK) and `email`. A single
 * `ON CONFLICT (email)` upsert throws users_pkey when the auth UUID already
 * exists with a different email (or the reverse leaves an email collision).
 * Resolve by id first, then email, then insert - keeping the existing row id
 * when email matches a prior account (auth uid may differ).
 */
async function ensureDbUser(user: SessionUser): Promise<string> {
  const sql = getSql();
  const email = (user.email ?? "").trim().toLowerCase();
  const name = user.name ?? "";

  // 1) Already linked by auth id
  const [byId] = await sql<{ id: string; email: string }[]>`
    select id, email from users where id = ${user.id}::uuid`;
  if (byId) {
    // Refresh name; only move email if it won't collide with another row.
    await sql`
      update users set
        name = coalesce(nullif(${name}, ''), name),
        email = case
          when ${email} = '' then email
          when ${email} = lower(email) then email
          when exists (
            select 1 from users u
            where lower(u.email) = ${email} and u.id <> users.id
          ) then email
          else ${email}
        end
      where id = ${byId.id}::uuid`;
    return byId.id;
  }

  // 2) Same email, different auth id - reuse the row (stable dbUserId)
  if (email) {
    const [byEmail] = await sql<{ id: string }[]>`
      select id from users where lower(email) = ${email} limit 1`;
    if (byEmail) {
      await sql`
        update users set
          name = coalesce(nullif(${name}, ''), name)
        where id = ${byEmail.id}::uuid`;
      return byEmail.id;
    }
  }

  // 3) Fresh user
  try {
    const [created] = await sql<{ id: string }[]>`
      insert into users (id, email, name)
      values (
        ${user.id}::uuid,
        ${email || `${user.id}@unknown.local`},
        ${name}
      )
      returning id`;
    return created.id;
  } catch (err) {
    // Race: concurrent request created the row - re-resolve.
    const [again] = await sql<{ id: string }[]>`
      select id from users
      where id = ${user.id}::uuid
         or (${email} <> '' and lower(email) = ${email})
      limit 1`;
    if (again) return again.id;
    throw err;
  }
}

// Ensures a users row exists for the authenticated account and returns the
// onboarding pointer, creating it on first visit.
// Request-scoped cache: layout + every API used to re-run ensureDbUser + upsert.
export const getOnboardingContext = cache(async (): Promise<OnboardingContext | null> => {
  const user = await getSessionUser();
  if (!user) return null;

  const sql = getSql();
  const dbUserId = await ensureDbUser(user);

  const [state] = await sql<
    {
      current_step: string;
      business_profile_id: string | null;
      campaign_id: string | null;
      completed_at: string | null;
      linkedin_email: string | null;
      linkedin_li_at: string | null;
      unipile_account_id: string | null;
    }[]
  >`
    insert into onboarding_states (user_id)
    values (${dbUserId}::uuid)
    on conflict (user_id) do update set user_id = excluded.user_id
    returning current_step, business_profile_id, campaign_id, completed_at,
              linkedin_email, linkedin_li_at, unipile_account_id`;

  const liAt = (state.linkedin_li_at ?? "").trim();
  const unipile = (state.unipile_account_id ?? "").trim();
  // Connected = Hosted Auth (preferred) or legacy cookie path.
  const linkedinConnected = unipile.length > 0 || liAt.length > 0;
  return {
    user,
    dbUserId,
    currentStep: (state.current_step as Step) ?? "business",
    businessProfileId: state.business_profile_id,
    campaignId: state.campaign_id,
    completed: state.completed_at !== null,
    linkedinEmail: state.linkedin_email ?? "",
    linkedinConnected,
  };
});

// Advances the pointer, optionally attaching the profile/campaign created by
// the step that just finished.
export async function setOnboardingStep(
  dbUserId: string,
  step: Step,
  refs?: { businessProfileId?: string; campaignId?: string }
): Promise<void> {
  const sql = getSql();
  await sql`
    update onboarding_states set
      current_step = ${step},
      business_profile_id = coalesce(${refs?.businessProfileId ?? null}, business_profile_id),
      campaign_id = coalesce(${refs?.campaignId ?? null}, campaign_id),
      completed_at = case when ${step} = 'done' then now() else completed_at end
    where user_id = ${dbUserId}`;
}

export function stepIndex(step: Step): number {
  // Legacy steps that were removed from the wizard rail.
  if (step === "linkedin" || step === "discovery" || step === "plan") {
    return STEPS.indexOf("launch");
  }
  const idx = STEPS.indexOf(step as (typeof STEPS)[number]);
  return idx === -1 ? STEPS.length : idx;
}
