import { redirect } from "next/navigation";
import { Sidebar } from "@/components/Sidebar";
import { AgentStatusWidget } from "@/components/AgentStatusWidget";
import { getSidebarPulse } from "@/lib/api/dashboard";
import { getConversations } from "@/lib/api/inbox";
import { getSessionUser } from "@/lib/auth/user";
import { getActiveDiscoveryJob } from "@/lib/onboarding/actions";
import { getOnboardingContext, setOnboardingStep } from "@/lib/onboarding/state";

// Steps at which the user already has leads in the DB.
// If they sign out here and sign back in, skip the remaining wizard
// and land them straight on the dashboard so they see their leads.
const STEPS_WITH_LEADS = new Set(["discovery", "launch"]);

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
    } else if (STEPS_WITH_LEADS.has(step)) {
      // User has leads already (discovery preview ran). Auto-complete
      // onboarding so they never see the wizard again, then land on
      // the dashboard with a ?resume=1 flag so it can restart
      // the remaining discovery queries automatically.
      await setOnboardingStep(onboarding.dbUserId, "done");
      redirect("/dashboard?resume=1");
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

  return (
    <>
      <Sidebar pulse={pulse} unreadCount={unreadCount} user={user} />
      {activeDiscoveryJob && <AgentStatusWidget jobId={activeDiscoveryJob.id} />}
      <main className="min-h-screen px-4 pt-20 pb-16 sm:px-6 lg:ml-60 lg:px-10 lg:pt-10">
        <div className="mx-auto w-full max-w-6xl">{children}</div>
      </main>
    </>
  );
}
