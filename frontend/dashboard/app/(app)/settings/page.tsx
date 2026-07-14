import { redirect } from "next/navigation";
import { getWorkspaceSettings } from "@/lib/api/dashboard";
import { getLinkedInInviteSettings } from "@/lib/onboarding/actions";
import { Linkedin, LogOut, Mail } from "lucide-react";
import { Card, PageHeader } from "@/components/ui";
import { LinkedInInviteLimit } from "@/components/LinkedInInviteLimit";
import { WorkspaceCompanySettings } from "@/components/WorkspaceCompanySettings";
import { getSessionUser } from "@/lib/auth/user";
import { signOut } from "@/lib/auth/actions";

export const dynamic = "force-dynamic";

export const metadata = { title: "Settings — Scout" };

export default async function SettingsPage() {
  const user = await getSessionUser();
  if (!user) redirect("/");
  const settings = await getWorkspaceSettings();
  const inviteSettings = await getLinkedInInviteSettings();

  return (
    <div className="space-y-8">
      <PageHeader
        title="Settings"
        subtitle="Company defaults for AI messages — separate from each agent’s senders and outreach settings."
      />

      <div className="mx-auto max-w-2xl space-y-10">
        {/* Account strip */}
        <section aria-labelledby="account-settings">
          <h2 id="account-settings" className="mb-3 text-[15px] font-semibold text-ink">
            Account
          </h2>
          <Card>
            <div className="flex flex-wrap items-center gap-4 px-5 py-4">
              {user.avatarUrl ? (
                // eslint-disable-next-line @next/next/no-img-element
                <img
                  src={user.avatarUrl}
                  alt=""
                  referrerPolicy="no-referrer"
                  className="size-11 rounded-full border border-ink/8 object-cover"
                />
              ) : (
                <span
                  aria-hidden
                  className="flex size-11 items-center justify-center rounded-full bg-leaf-100 text-[13px] font-semibold text-leaf-700"
                >
                  {user.initials}
                </span>
              )}
              <div className="min-w-0 flex-1">
                <p className="truncate text-[14px] font-medium text-ink">{user.name}</p>
                <p className="truncate text-[13px] text-ink-soft">{user.email}</p>
              </div>
              <form action={signOut}>
                <button
                  type="submit"
                  className="inline-flex min-h-10 items-center gap-2 rounded-full border border-ink/10 bg-white px-4 text-[13px] font-medium text-ink transition-colors outline-none hover:border-ink/25 hover:bg-cream focus-visible:ring-2 focus-visible:ring-leaf-500"
                >
                  <LogOut className="size-3.5" aria-hidden />
                  Log out
                </button>
              </form>
            </div>
          </Card>
        </section>

        {/* Company Information + Preferences (workspace defaults) */}
        <WorkspaceCompanySettings initial={settings.company} />

        {/* Connected accounts — identity for the workspace */}
        <section aria-labelledby="connections">
          <h2 id="connections" className="mb-3 text-[15px] font-semibold text-ink">
            Connected accounts
          </h2>
          <p className="mb-3 text-[12px] text-mist">
            Workspace identity. Per-agent LinkedIn / Google senders are under{" "}
            <span className="font-medium text-ink-soft">Agent → Settings</span>.
          </p>
          <Card className="divide-y divide-ink/6">
            <div className="flex items-center gap-3 px-5 py-4">
              <span
                className="flex size-9 items-center justify-center rounded-xl bg-paper text-ink-soft"
                aria-hidden
              >
                <Mail className="size-4" />
              </span>
              <div className="flex-1">
                <p className="text-[13px] font-medium text-ink">Email — {user.email}</p>
                <p className="text-[12px] text-leaf-700">Connected · account email</p>
              </div>
            </div>
            <div className="flex items-center gap-3 px-5 py-4">
              <span
                className="flex size-9 items-center justify-center rounded-xl bg-paper text-ink-soft"
                aria-hidden
              >
                <Linkedin className="size-4" />
              </span>
              <div className="flex-1">
                <p className="text-[13px] font-medium text-ink">
                  LinkedIn{settings.linkedinEmail ? ` — ${settings.linkedinEmail}` : ""}
                </p>
                {settings.isLinkedinConnected ? (
                  <p className="text-[12px] text-leaf-700">Connected · user outreach identity</p>
                ) : (
                  <p className="text-[12px] text-amber-600">Not connected · connect in onboarding</p>
                )}
              </div>
            </div>
          </Card>
        </section>

        <section aria-labelledby="linkedin-outreach">
          <h2 id="linkedin-outreach" className="mb-3 text-[15px] font-semibold text-ink">
            LinkedIn outreach limits
          </h2>
          <Card className="divide-y divide-ink/6">
            <LinkedInInviteLimit
              initialLimit={inviteSettings.limit}
              usedThisWeek={inviteSettings.usedThisWeek}
            />
          </Card>
        </section>
      </div>
    </div>
  );
}
