import { redirect } from "next/navigation";
import { getOnboardingContext, setOnboardingStep } from "@/lib/onboarding/state";

const STEPS_WITH_LEADS = new Set(["discovery", "launch"]);

// Resolver — lands every authenticated user on the step the database says
// they're on. Completed users go straight to the dashboard.
export default async function OnboardingIndex() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (ctx.completed || ctx.currentStep === "done") redirect("/dashboard");

  if (STEPS_WITH_LEADS.has(ctx.currentStep)) {
    await setOnboardingStep(ctx.dbUserId, "done");
    redirect("/dashboard?resume=1");
  }

  redirect(`/onboarding/${ctx.currentStep}`);
}
