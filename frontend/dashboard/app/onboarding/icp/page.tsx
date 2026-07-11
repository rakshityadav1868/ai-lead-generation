import { redirect } from "next/navigation";
import { ICPStep } from "@/components/onboarding/ICPStep";
import { getICPDraft, getLatestJob } from "@/lib/onboarding/actions";
import { getOnboardingContext } from "@/lib/onboarding/state";

export default async function ICPPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (!ctx.campaignId) redirect("/onboarding/goals");

  const icp = await getICPDraft();
  const runningJob = icp ? null : await getLatestJob("icp_generate");

  return (
    <ICPStep
      initialICP={icp}
      resumeJob={
        runningJob && (runningJob.status === "queued" || runningJob.status === "running")
          ? runningJob
          : null
      }
    />
  );
}
