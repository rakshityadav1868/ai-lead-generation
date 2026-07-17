import { redirect } from "next/navigation";
import { getOnboardingContext, setOnboardingStep } from "@/lib/onboarding/state";

// Plan review step removed - search plan is auto-built from ICP.
// Keep this route so old bookmarks / DB pointers still work.
export default async function PlanPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (ctx.currentStep === "plan") {
    await setOnboardingStep(ctx.dbUserId, "launch");
  }
  redirect("/onboarding/launch");
}
