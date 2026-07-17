import { redirect } from "next/navigation";
import { getOnboardingContext, setOnboardingStep } from "@/lib/onboarding/state";

// LinkedIn cookie step removed - discovery does not need the user's li_at.
// Anyone on this URL (bookmark / old session) is advanced to launch.
export default async function LinkedInPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (ctx.campaignId) {
    await setOnboardingStep(ctx.dbUserId, "launch");
  }
  redirect("/onboarding/launch");
}
