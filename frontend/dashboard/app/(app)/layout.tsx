import { redirect } from "next/navigation";
import { Sidebar } from "@/components/Sidebar";
import { AgentStatusWidget } from "@/components/AgentStatusWidget";
import { LeadSearchBanner } from "@/components/LeadSearchBanner";
import { getActiveLeadSearch } from "@/lib/api/agents";
import { getSidebarPulse } from "@/lib/api/dashboard";
import { getConversations } from "@/lib/api/inbox";
import { getSessionUser } from "@/lib/auth/user";
import { getActiveDiscoveryJob } from "@/lib/onboarding/actions";
import { getOnboardingContext, setOnboardingStep } from "@/lib/onboarding/state";

// Authenticated shell for every dashboard route. Middleware already guards
// these paths; this is defense in depth for direct rendering.
export default async function AppLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const user = await getSessionUser();
  if (!user) redirect("/");

  const onboarding = await getOnboardingContext();

  if (onboarding && !onboarding.completed) {
    const step = onboarding.currentStep;

    if (step === "done") {
      // Already complete — fall through to dashboard.
    } else if ((step as string) === "discovery") {
      // Legacy mid-wizard discovery removed — send to launch.
      await setOnboardingStep(onboarding.dbUserId, "launch");
      redirect("/onboarding/launch");
    } else {
      // Early steps — user still needs to finish onboarding wizard.
      redirect("/onboarding");
    }
  }

  const pulse = await getSidebarPulse();
  const conversations = await getConversations();
  const unreadCount = conversations.filter((c) => c.unread).length;

  // App-wide discovery progress widget: rendered from the shell (not any single
  // page) so it stays pinned top-right across every route until the running
  // discovery job — company finding → people finding → qualification → persist —
  // finishes, at which point the lookup returns null and it disappears.
  const activeDiscoveryJob = await getActiveDiscoveryJob();
  // Continuous intent lead search (voyagerwatcher -batch every ~14h): small
  // top toast while the batch is running; disappears when the batch finishes.
  const leadSearch = await getActiveLeadSearch();

  return (
    <>
      <Sidebar pulse={pulse} unreadCount={unreadCount} user={user} />
      {activeDiscoveryJob && <AgentStatusWidget jobId={activeDiscoveryJob.id} />}
      <LeadSearchBanner initial={leadSearch} />
      <main className="min-h-screen px-4 pt-20 pb-16 sm:px-6 lg:ml-60 lg:px-10 lg:pt-10">
        <div className="mx-auto w-full max-w-6xl">{children}</div>
      </main>
    </>
  );
}
