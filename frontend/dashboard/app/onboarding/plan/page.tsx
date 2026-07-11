import { redirect } from "next/navigation";
import { PlanStep } from "@/components/onboarding/PlanStep";
import { getLatestJob, getPlanDraft } from "@/lib/onboarding/actions";
import { getOnboardingContext } from "@/lib/onboarding/state";

export default async function PlanPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (!ctx.campaignId) redirect("/onboarding/goals");

  // The planner job was triggered when the ICP was saved — resume it if it is
  // still running, otherwise show the stored plan for review.
  const job = await getLatestJob("plan_generate");
  const plan =
    job && (job.status === "queued" || job.status === "running")
      ? null
      : await getPlanDraft();

  return (
    <PlanStep
      initialPlan={plan}
      resumeJob={
        job && (job.status === "queued" || job.status === "running") ? job : null
      }
    />
  );
}
