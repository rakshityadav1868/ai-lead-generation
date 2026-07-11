import { redirect } from "next/navigation";
import { LaunchStep } from "@/components/onboarding/LaunchStep";
import { getDiscoveryReview, getLatestJob } from "@/lib/onboarding/actions";
import { getOnboardingContext } from "@/lib/onboarding/state";
import { getSql } from "@/lib/db/client";

export default async function LaunchPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (!ctx.campaignId) redirect("/onboarding/goals");

  const sql = getSql();
  const [campaign] = await sql<{ name: string }[]>`
    select name from campaigns where id = ${ctx.campaignId}`;
  const review = await getDiscoveryReview();
  const job = await getLatestJob("agent_launch");

  return (
    <LaunchStep
      campaignName={campaign?.name ?? "GTM Agent"}
      summary={review?.summary ?? null}
      resumeJob={
        job && (job.status === "queued" || job.status === "running") ? job : null
      }
    />
  );
}
