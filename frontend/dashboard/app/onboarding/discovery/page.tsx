import { redirect } from "next/navigation";
import { getOnboardingContext, setOnboardingStep } from "@/lib/onboarding/state";

// Discovery step removed from the wizard (docs/new_arc.md). Anyone hitting the
// old URL is forwarded to launch.
export default async function DiscoveryPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (!ctx.completed) {
    await setOnboardingStep(ctx.dbUserId, "launch");
  }
  redirect("/onboarding/launch");
}
