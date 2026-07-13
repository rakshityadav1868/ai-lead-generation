import { redirect } from "next/navigation";
import { LinkedinStep } from "@/components/onboarding/LinkedinStep";
import { getOnboardingContext } from "@/lib/onboarding/state";
import { getSql } from "@/lib/db/client";

export default async function LinkedinPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (!ctx.campaignId) redirect("/onboarding/goals");

  const sql = getSql();
  const [row] = await sql<{ linkedin_li_at: string | null }[]>`
    select linkedin_li_at from onboarding_states where user_id = ${ctx.dbUserId}`;

  return <LinkedinStep initialConnected={Boolean(row?.linkedin_li_at)} />;
}
