// Onboarding state — the database is the source of truth for where a user is
// in the wizard. Server-side only.

import { getSql } from "@/lib/db/client";
import { getSessionUser, type SessionUser } from "@/lib/auth/user";

export const STEPS = [
  "business",
  "goals",
  "icp",
  "plan",
  "linkedin",
  "discovery",
  "launch",
] as const;
export type Step = (typeof STEPS)[number] | "done";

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
};

// Ensures a users row exists for the authenticated account and returns the
// onboarding pointer, creating it on first visit.
export async function getOnboardingContext(): Promise<OnboardingContext | null> {
  const user = await getSessionUser();
  if (!user) return null;

  const sql = getSql();
  const [dbUser] = await sql<{ id: string }[]>`
    insert into users (id, email, name)
    values (${user.id}, ${user.email}, ${user.name})
    on conflict (email) do update set name = coalesce(nullif(excluded.name, ''), users.name)
    returning id`;

  const [state] = await sql<
    {
      current_step: string;
      business_profile_id: string | null;
      campaign_id: string | null;
      completed_at: string | null;
      linkedin_email: string | null;
    }[]
  >`
    insert into onboarding_states (user_id)
    values (${dbUser.id})
    on conflict (user_id) do update set user_id = excluded.user_id
    returning current_step, business_profile_id, campaign_id, completed_at, linkedin_email`;

  return {
    user,
    dbUserId: dbUser.id,
    currentStep: (state.current_step as Step) ?? "business",
    businessProfileId: state.business_profile_id,
    campaignId: state.campaign_id,
    completed: state.completed_at !== null,
    linkedinEmail: state.linkedin_email ?? "",
  };
}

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
  const idx = STEPS.indexOf(step as (typeof STEPS)[number]);
  return idx === -1 ? STEPS.length : idx;
}
