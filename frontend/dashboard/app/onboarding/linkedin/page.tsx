import { redirect } from "next/navigation";
import { LinkedinStep } from "@/components/onboarding/LinkedinStep";
import { getLinkedinCookieDraft } from "@/lib/onboarding/actions";
import { getOnboardingContext } from "@/lib/onboarding/state";

export default async function LinkedinPage() {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");
  if (!ctx.campaignId) redirect("/onboarding/goals");

  const { cookie, useMock } = await getLinkedinCookieDraft();

  return <LinkedinStep initialCookie={cookie} initialUseMock={useMock} />;
}
