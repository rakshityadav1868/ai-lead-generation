import { redirect } from "next/navigation";
import { Sidebar } from "@/components/Sidebar";
import { LeadSearchBanner } from "@/components/LeadSearchBanner";
import { getActiveLeadSearch } from "@/lib/api/agents";
import { getSidebarPulse } from "@/lib/api/dashboard";
import { getSessionUser } from "@/lib/auth/user";
import { getOnboardingContext, setOnboardingStep } from "@/lib/onboarding/state";
import { getSql } from "@/lib/db/client";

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
      // Already complete - fall through to dashboard.
    } else if ((step as string) === "discovery") {
      // Legacy mid-wizard discovery removed - send to launch.
      await setOnboardingStep(onboarding.dbUserId, "launch");
      redirect("/onboarding/launch");
    } else {
      // Early steps - user still needs to finish onboarding wizard.
      redirect("/onboarding");
    }
  }

  // Parallel shell data — never load full processGtmData just for unread badge.
  const [pulse, unreadCount, leadSearch] = await Promise.all([
    getSidebarPulse(),
    countUnreadConversations(onboarding?.campaignId),
    getActiveLeadSearch(),
  ]);

  return (
    <>
      <Sidebar pulse={pulse} unreadCount={unreadCount} user={user} />
      <LeadSearchBanner initial={leadSearch} />
      <main className="min-h-screen px-4 pt-20 pb-16 sm:px-6 lg:ml-60 lg:px-10 lg:pt-10">
        <div className="mx-auto w-full max-w-6xl">{children}</div>
      </main>
    </>
  );
}

/** Cheap badge count — layout used to call getConversations() → full GTM load. */
async function countUnreadConversations(campaignId: string | null | undefined): Promise<number> {
  if (!campaignId) return 0;
  try {
    const sql = getSql();
    // Matches buildGtmData: unread when conversation status is "replied".
    const [row] = await sql<{ n: number }[]>`
      select count(*)::int as n
      from conversations
      where campaign_id = ${campaignId}::uuid
        and coalesce(status, '') = 'replied'`;
    return row?.n ?? 0;
  } catch {
    return 0;
  }
}
