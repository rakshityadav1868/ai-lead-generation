import { redirect } from "next/navigation";
import { Sidebar } from "@/components/Sidebar";
import { getSidebarPulse } from "@/lib/api/dashboard";
import { getConversations } from "@/lib/api/inbox";
import { getSessionUser } from "@/lib/auth/user";
import { getOnboardingContext } from "@/lib/onboarding/state";

// Authenticated shell for every dashboard route. Middleware already guards
// these paths; this is defense in depth for direct rendering.
export default async function AppLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const user = await getSessionUser();
  if (!user) redirect("/");

  // New accounts finish onboarding before they see the dashboard.
  const onboarding = await getOnboardingContext();
  if (onboarding && !onboarding.completed && onboarding.currentStep !== "done") {
    redirect("/onboarding");
  }

  const pulse = await getSidebarPulse();
  const conversations = await getConversations();
  const unreadCount = conversations.filter((c) => c.unread).length;

  return (
    <>
      <Sidebar pulse={pulse} unreadCount={unreadCount} user={user} />
      <main className="min-h-screen px-4 pt-20 pb-16 sm:px-6 lg:ml-60 lg:px-10 lg:pt-10">
        <div className="mx-auto w-full max-w-6xl">{children}</div>
      </main>
    </>
  );
}
