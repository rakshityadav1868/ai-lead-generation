import Link from "next/link";
import { Plus, Sparkles } from "lucide-react";
import {
  getDashboardKpis,
  getRunningAgents,
  getRecentQualifiedContacts,
  getRecentActivities,
  getWorkspaceSettings,
} from "@/lib/api/dashboard";
import { AgentCard } from "@/components/AgentCard";
import { ActivityFeed } from "@/components/ActivityFeed";
import { AgentStatusWidget } from "@/components/AgentStatusWidget";
import { ResumeDiscoveryTrigger } from "@/components/ResumeDiscoveryTrigger";
import {
  Avatar,
  Card,
  FitBadge,
  PageHeader,
  StatusBadge,
} from "@/components/ui";

export default async function DashboardPage({
  searchParams,
}: {
  searchParams: Promise<{ website?: string; agent_job?: string; resume?: string }>;
}) {
  const { website, agent_job: agentJob, resume } = await searchParams;
  const isResume = resume === "1";
  
  // Fetch dynamic data from API layer
  const workspaceKpis = await getDashboardKpis();
  const runningAgents = await getRunningAgents();
  const recentContacts = await getRecentQualifiedContacts();
  const activities = await getRecentActivities();
  const settings = await getWorkspaceSettings();

  const kpis = [
    { label: "Active agents", value: workspaceKpis.activeAgents },
    { label: "Companies discovered", value: workspaceKpis.companiesDiscovered },
    { label: "Decision makers found", value: workspaceKpis.decisionMakers },
    { label: "Qualified contacts", value: workspaceKpis.qualifiedContacts },
    { label: "Outreach drafts ready", value: workspaceKpis.draftsReady },
    { label: "Replies received", value: workspaceKpis.replies },
  ];

  return (
    <div className="space-y-8">
      {/* Floating live agent widget — injected by "Launch agent" redirect */}
      {agentJob && <AgentStatusWidget jobId={agentJob} />}

      {/* Auto-resume trigger — fires when user signs back in after mid-discovery sign-out */}
      {isResume && <ResumeDiscoveryTrigger />}

      {/* Welcome-back banner shown on resume */}
      {isResume && (
        <div
          className="flex items-start gap-3 rounded-2xl border px-5 py-4"
          style={{
            background: "linear-gradient(135deg, #f0fdf4 0%, #dcfce7 100%)",
            borderColor: "#bbf7d0",
          }}
        >
          <Sparkles className="mt-0.5 size-5 shrink-0 text-green-600" />
          <div>
            <p className="text-[14px] font-semibold text-green-900">
              Welcome back — picking up where you left off
            </p>
            <p className="mt-0.5 text-[13px] text-green-700">
              Your leads from the preview are below. Scout is running the
              remaining search queries in the background — new contacts will
              appear as they're found.
            </p>
          </div>
        </div>
      )}
      <PageHeader
        title={
          <>
            Good morning, <span className="serif-accent">{settings.userName.split(" ")[0]}</span>
          </>
        }
        subtitle={
          website
            ? `Scout is setting up prospecting for ${website}. Here's what your agents are working on.`
            : "Your agents kept working overnight. Here's what they found."
        }
        action={
          <Link
            href="/agents"
            className="inline-flex min-h-11 items-center gap-2 rounded-full bg-leaf-600 px-5 text-[14px] font-medium text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.2)] transition-colors outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2"
          >
            <Plus className="size-4" strokeWidth={2.2} />
            New Agent
          </Link>
        }
      />

      {/* KPI cards */}
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-6">
        {kpis.map((kpi) => (
          <Card key={kpi.label} className="px-4 py-4">
            <dt className="text-[12px] leading-snug text-mist">{kpi.label}</dt>
            <dd className="mt-1.5 text-[24px] font-semibold tracking-tight text-ink">
              {kpi.value.toLocaleString()}
            </dd>
          </Card>
        ))}
      </dl>

      <div className="grid gap-6 lg:grid-cols-[1fr_320px]">
        {/* Left column */}
        <div className="min-w-0 space-y-6">
          <section aria-labelledby="running-agents">
            <h2
              id="running-agents"
              className="mb-3 text-[15px] font-semibold text-ink"
            >
              Running Agents
            </h2>
            <div className="space-y-3">
              {runningAgents.map((agent) => (
                <AgentCard key={agent.id} agent={agent} />
              ))}
            </div>
          </section>

          <section aria-labelledby="recent-contacts">
            <div className="mb-3 flex items-baseline justify-between">
              <h2
                id="recent-contacts"
                className="text-[15px] font-semibold text-ink"
              >
                Recent Qualified Contacts
              </h2>
              <Link
                href="/contacts"
                className="rounded text-[13px] font-medium text-leaf-700 outline-none hover:text-leaf-600 focus-visible:ring-2 focus-visible:ring-leaf-500"
              >
                View all
              </Link>
            </div>
            <Card>
              <ul className="divide-y divide-ink/6">
                {recentContacts.map((c) => (
                  <li
                    key={c.id}
                    className="flex items-center gap-3 px-4 py-3.5 sm:px-5"
                  >
                    <Avatar initials={c.initials} tint={c.tint} />
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-[14px] font-medium text-ink">
                        {c.name}
                      </p>
                      <p className="truncate text-[12px] text-mist">
                        {c.role} · {c.company}
                      </p>
                    </div>
                    <div className="hidden sm:block">
                      <FitBadge value={c.confidence} />
                    </div>
                    <StatusBadge status={c.status} />
                  </li>
                ))}
              </ul>
            </Card>
          </section>
        </div>

        {/* Right column — live activity */}
        <section aria-labelledby="activity-feed" className="min-w-0 lg:pt-0">
          <Card className="p-5">
            <div className="mb-5 flex items-center justify-between">
              <h2
                id="activity-feed"
                className="text-[15px] font-semibold text-ink"
              >
                Activity
              </h2>
              <span className="inline-flex items-center gap-1.5 rounded-full border border-leaf-200 bg-leaf-50 px-2.5 py-0.5 text-[11px] font-medium text-leaf-700">
                <span className="pulse-dot size-1.5 rounded-full bg-leaf-500" aria-hidden />
                Live
              </span>
            </div>
            <ActivityFeed items={activities} />
          </Card>
        </section>
      </div>
    </div>
  );
}
