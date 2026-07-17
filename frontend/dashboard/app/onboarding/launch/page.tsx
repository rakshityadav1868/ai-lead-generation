import { redirect } from "next/navigation";
import { LaunchStep } from "@/components/onboarding/LaunchStep";
import { getICPDraft, getLatestJob } from "@/lib/onboarding/actions";
import { getOnboardingContext, setOnboardingStep } from "@/lib/onboarding/state";
import { getSql } from "@/lib/db/client";

export default async function LaunchPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (!ctx.campaignId) redirect("/onboarding/goals");

  // If launch already finished (or user refreshed mid-job), skip the wizard
  // progress UI and open the agent workspace.
  const job = await getLatestJob("agent_launch");
  if (job && (job.status === "queued" || job.status === "running" || job.status === "done")) {
    if (!ctx.completed && ctx.currentStep !== "done") {
      await setOnboardingStep(ctx.dbUserId, "done");
    }
    const sql = getSql();
    const [agent] = await sql<{ id: string }[]>`
      select id from agents where campaign_id = ${ctx.campaignId} limit 1`;
    if (agent?.id) redirect(`/agents/${agent.id}`);
    redirect("/agents");
  }

  const sql = getSql();
  const [campaign] = await sql<{ name: string }[]>`
    select name from campaigns where id = ${ctx.campaignId}`;
  const icp = await getICPDraft();

  return (
    <LaunchStep
      campaignName={campaign?.name ?? "GTM Agent"}
      icpSummary={
        icp
          ? {
              job_titles: icp.job_titles ?? [],
              industries: icp.industries ?? [],
              regions: icp.regions ?? [],
              company_sizes: icp.company_sizes ?? [],
              employee_min: icp.employee_min,
              employee_max: icp.employee_max,
              job_change_max_days: icp.job_change_max_days ?? 150,
              buying_signals: icp.buying_signals ?? [],
            }
          : null
      }
    />
  );
}
