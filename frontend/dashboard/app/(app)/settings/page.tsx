import { redirect } from "next/navigation";
import { getWorkspaceSettings } from "@/lib/api/dashboard";
import { getLinkedInInviteSettings } from "@/lib/onboarding/actions";
import { Linkedin, LogOut, Mail } from "lucide-react";
import { Card, PageHeader } from "@/components/ui";
import { LinkedInInviteLimit } from "@/components/LinkedInInviteLimit";
import { getSessionUser } from "@/lib/auth/user";
import { signOut } from "@/lib/auth/actions";

export const dynamic = "force-dynamic";

export const metadata = { title: "Settings — Scout" };

function Field({
  id,
  label,
  defaultValue,
  type = "text",
}: {
  id: string;
  label: string;
  defaultValue: string;
  type?: string;
}) {
  return (
    <div className="grid gap-1.5 px-5 py-4 sm:grid-cols-[180px_1fr] sm:items-center sm:gap-4">
      <label htmlFor={id} className="text-[13px] font-medium text-ink-soft">
        {label}
      </label>
      <input
        id={id}
        type={type}
        defaultValue={defaultValue}
        className="min-h-11 w-full rounded-xl border border-ink/10 bg-cream/60 px-3.5 text-[13px] text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
      />
    </div>
  );
}

export default async function SettingsPage() {
  const user = await getSessionUser();
  if (!user) redirect("/");
  const settings = await getWorkspaceSettings();
  const inviteSettings = await getLinkedInInviteSettings();

  return (
    <div className="space-y-8">
      <PageHeader
        title="Settings"
        subtitle="Workspace, connected accounts, and how your agents run."
      />

      <div className="max-w-2xl space-y-6">
        <section aria-labelledby="account-settings">
          <h2 id="account-settings" className="mb-3 text-[15px] font-semibold text-ink">
            Account
          </h2>
          <Card>
            <div className="flex flex-wrap items-center gap-4 px-5 py-4">
              {user.avatarUrl ? (
                // eslint-disable-next-line @next/next/no-img-element -- remote avatar hosts vary (Google), keep it simple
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

        <section aria-labelledby="workspace-settings">
          <h2 id="workspace-settings" className="mb-3 text-[15px] font-semibold text-ink">
            Workspace
          </h2>
          <Card className="divide-y divide-ink/6">
            <Field id="ws-name" label="Workspace name" defaultValue={settings.workspaceName} />
            <Field id="ws-user" label="Your name" defaultValue={settings.userName} />
            <Field id="ws-email" label="Email" type="email" defaultValue={settings.email} />
            <Field id="ws-website" label="Company website" defaultValue={settings.website} />
          </Card>
        </section>

        <section aria-labelledby="connections">
          <h2 id="connections" className="mb-3 text-[15px] font-semibold text-ink">
            Connected accounts
          </h2>
          <Card className="divide-y divide-ink/6">
            <div className="flex items-center gap-3 px-5 py-4">
              <span className="flex size-9 items-center justify-center rounded-xl bg-paper text-ink-soft" aria-hidden>
                <Mail className="size-4" />
              </span>
              <div className="flex-1">
                <p className="text-[13px] font-medium text-ink">Email — {settings.email}</p>
                <p className="text-[12px] text-leaf-700">Connected · sending healthy</p>
              </div>
              <button
                type="button"
                className="rounded-full border border-ink/10 bg-white px-3.5 py-1.5 text-[12px] font-medium text-ink outline-none hover:border-ink/25 focus-visible:ring-2 focus-visible:ring-leaf-500"
              >
                Manage
              </button>
            </div>
            <div className="flex items-center gap-3 px-5 py-4">
              <span className="flex size-9 items-center justify-center rounded-xl bg-paper text-ink-soft" aria-hidden>
                <Linkedin className="size-4" />
              </span>
              <div className="flex-1">
                <p className="text-[13px] font-medium text-ink">LinkedIn — {settings.email}</p>
                {settings.isLinkedinConnected ? (
                  <p className="text-[12px] text-leaf-700">Connected · ready to scan</p>
                ) : (
                  <p className="text-[12px] text-amber-600">Session expired · outreach paused</p>
                )}
              </div>
              <button
                type="button"
                className="rounded-full bg-leaf-600 px-3.5 py-1.5 text-[12px] font-medium text-white outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2"
              >
                {settings.isLinkedinConnected ? "Reconnect" : "Connect"}
              </button>
            </div>
          </Card>
        </section>

        <section aria-labelledby="linkedin-outreach">
          <h2 id="linkedin-outreach" className="mb-3 text-[15px] font-semibold text-ink">
            LinkedIn outreach
          </h2>
          <Card className="divide-y divide-ink/6">
            <LinkedInInviteLimit
              initialLimit={inviteSettings.limit}
              usedThisWeek={inviteSettings.usedThisWeek}
            />
          </Card>
        </section>

        <section aria-labelledby="ai-settings">
          <h2 id="ai-settings" className="mb-3 text-[15px] font-semibold text-ink">
            AI
          </h2>
          <Card className="divide-y divide-ink/6">
            <div className="grid gap-1.5 px-5 py-4 sm:grid-cols-[180px_1fr] sm:items-center sm:gap-4">
              <label htmlFor="ai-provider" className="text-[13px] font-medium text-ink-soft">
                LLM provider
              </label>
              <select
                id="ai-provider"
                defaultValue={settings.llmProvider}
                className="min-h-11 w-full rounded-xl border border-ink/10 bg-cream/60 px-3.5 text-[13px] text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
              >
                <option value="claude">Claude (Anthropic)</option>
                <option value="openai">GPT (OpenAI)</option>
                <option value="gemini">Gemini (Google)</option>
              </select>
            </div>
            <div className="grid gap-1.5 px-5 py-4 sm:grid-cols-[180px_1fr] sm:items-start sm:gap-4">
              <label htmlFor="ai-tone" className="pt-2 text-[13px] font-medium text-ink-soft">
                Outreach tone
              </label>
              <textarea
                id="ai-tone"
                rows={2}
                defaultValue={settings.tone}
                className="w-full rounded-xl border border-ink/10 bg-cream/60 px-3.5 py-2.5 text-[13px] leading-relaxed text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
              />
            </div>
          </Card>
        </section>

        <button
          type="button"
          className="inline-flex min-h-11 items-center rounded-full bg-leaf-600 px-6 text-[14px] font-medium text-white transition-colors outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2"
        >
          Save settings
        </button>
      </div>
    </div>
  );
}
