import { redirect } from "next/navigation";
import { GoalsStep } from "@/components/onboarding/GoalsStep";
import { getLatestJob } from "@/lib/onboarding/actions";
import { getOnboardingContext } from "@/lib/onboarding/state";
import { getSql } from "@/lib/db/client";

export default async function GoalsPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (!ctx.businessProfileId) redirect("/onboarding/business");

  // Resume: an existing campaign restores the saved answers; a completed
  // suggestion job provides the AI pre-fill without re-running it.
  let savedAnswers: Record<string, unknown> | null = null;
  if (ctx.campaignId) {
    const sql = getSql();
    const [row] = await sql<{ qualification_preferences: Record<string, unknown> }[]>`
      select qualification_preferences from campaigns where id = ${ctx.campaignId}`;
    savedAnswers = row?.qualification_preferences ?? null;
  }

  const suggestJob = savedAnswers ? null : await getLatestJob("campaign_suggest");
  const strategyJob = await getLatestJob("campaign_strategy");

  return (
    <GoalsStep
      savedAnswers={savedAnswers}
      resumeSuggestJob={
        suggestJob && suggestJob.status !== "error" ? suggestJob : null
      }
      resumeStrategyJob={
        strategyJob && (strategyJob.status === "queued" || strategyJob.status === "running")
          ? strategyJob
          : null
      }
    />
  );
}
