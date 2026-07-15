import { redirect } from "next/navigation";
import { BusinessStep } from "@/components/onboarding/BusinessStep";
import { getBusinessProfileDraft, getLatestJob } from "@/lib/onboarding/actions";
import { getOnboardingContext } from "@/lib/onboarding/state";

export default async function BusinessPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");

  // Resume: a saved profile (from a previous visit) pre-populates the editor;
  // a still-running analysis job resumes its progress view.
  const profile = ctx.businessProfileId
    ? await getBusinessProfileDraft(ctx.businessProfileId)
    : null;
  const runningJob = profile ? null : await getLatestJob("business_analysis");

  return (
    <BusinessStep
      initialProfile={profile}
      resumeJob={
        runningJob && (runningJob.status === "queued" || runningJob.status === "running")
          ? runningJob
          : null
      }
    />
  );
}
