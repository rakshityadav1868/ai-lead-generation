import { redirect } from "next/navigation";
import { getOnboardingContext } from "@/lib/onboarding/state";

// Resolver — lands every authenticated user on the step the database says
// they're on. Completed users go straight to the dashboard.
export default async function OnboardingIndex() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (ctx.completed || ctx.currentStep === "done") redirect("/dashboard");
  redirect(`/onboarding/${ctx.currentStep}`);
}
