import { redirect } from "next/navigation";
import { DiscoveryStep } from "@/components/onboarding/DiscoveryStep";
import {
  getCampaignName,
  getDiscoveryReview,
  getLatestJob,
} from "@/lib/onboarding/actions";
import { getOnboardingContext } from "@/lib/onboarding/state";

export default async function DiscoveryPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (!ctx.campaignId) redirect("/onboarding/goals");

  // The flow runs in two passes. The LinkedIn step kicks off a fast PREVIEW
  // (a few real, qualified leads). The user reviews them, then starts the FULL
  // run. Resolve which pass we're in from the two job kinds.
  const [previewJob, fullJob, campaignName] = await Promise.all([
    getLatestJob("discovery_preview"),
    getLatestJob("discovery"),
    getCampaignName(),
  ]);

  const isRunning = (j: typeof previewJob) =>
    j != null && (j.status === "queued" || j.status === "running");

  let phase: "preview-running" | "preview-review" | "full-running" | "results";
  let resumeJob = null;
  let review = null;
  let jobFailed = "";

  if (isRunning(fullJob)) {
    phase = "full-running";
    resumeJob = fullJob;
  } else if (fullJob?.status === "done") {
    phase = "results";
    review = await getDiscoveryReview(4);
  } else if (isRunning(previewJob)) {
    phase = "preview-running";
    resumeJob = previewJob;
  } else if (previewJob?.status === "done") {
    phase = "preview-review";
    review = await getDiscoveryReview(4);
  } else {
    // No pass finished cleanly — surface whichever error we have, else prompt
    // the user back to the plan.
    phase = "preview-review";
    jobFailed =
      (fullJob?.status === "error" ? fullJob.error : "") ||
      (previewJob?.status === "error" ? previewJob.error : "");
    review = null;
  }

  return (
    <DiscoveryStep
      phase={phase}
      resumeJob={resumeJob}
      initialReview={review}
      jobFailed={jobFailed}
      campaignName={campaignName}
    />
  );
}
