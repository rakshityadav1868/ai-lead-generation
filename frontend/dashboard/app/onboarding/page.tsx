import { redirect } from "next/navigation";
import { getOnboardingContext, setOnboardingStep, type Step } from "@/lib/onboarding/state";

// Resolver — lands every authenticated user on the step the database says
// they're on. Completed users go straight to the dashboard.
//
// Legacy pointer: users stuck on removed "discovery" step are advanced to launch.
export default async function OnboardingIndex() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (ctx.completed || ctx.currentStep === "done") redirect("/dashboard");

  // DB may still hold the removed step name from older sessions.
  const raw = ctx.currentStep as string;
  if (raw === "discovery") {
    await setOnboardingStep(ctx.dbUserId, "launch");
    redirect("/onboarding/launch");
  }

  redirect(`/onboarding/${ctx.currentStep as Step}`);
}
