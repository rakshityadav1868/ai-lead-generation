import Link from "next/link";
import { getAgents } from "@/lib/api/agents";
import { getDashboardKpis } from "@/lib/api/dashboard";
import { getAnalyticsData } from "@/lib/api/analytics";
import { Card, PageHeader } from "@/components/ui";

export const dynamic = "force-dynamic";

export const metadata = { title: "Analytics — Scout" };

function BarList({
  title,
  items,
}: {
  title: string;
  items: { label: string; count: number }[];
}) {
  const max = Math.max(...items.map((i) => i.count));
  return (
    <Card className="p-6">
      <h2 className="text-[15px] font-semibold text-ink">{title}</h2>
      <ul className="mt-5 space-y-3.5">
        {items.map((item) => (
          <li key={item.label}>
            <div className="mb-1 flex items-baseline justify-between gap-3 text-[13px]">
              <span className="font-medium text-ink-soft">{item.label}</span>
              <span className="text-mist">{item.count}</span>
            </div>
            <div className="h-2 rounded-full bg-paper">
              <div
                className="h-full rounded-full bg-leaf-400"
                style={{ width: `${(item.count / max) * 100}%` }}
              />
            </div>
          </li>
        ))}
      </ul>
    </Card>
  );
}

export default async function AnalyticsPage() {
  const agents = await getAgents();
  const workspaceKpis = await getDashboardKpis();
  const analytics = await getAnalyticsData();

  const rates = [
    {
      label: "Qualification rate",
      value: `${analytics.qualificationRate}%`,
      note: "of discovered companies matched your ICP",
    },
    {
      label: "Reply rate",
      value: `${analytics.replyRate}%`,
      note: "of approved outreach got a response",
    },
    {
      label: "Meeting rate",
      value: `${analytics.meetingRate}%`,
      note: "of replies converted to a booked meeting",
    },
  ];

  const totals = [
    { label: "Companies discovered", value: workspaceKpis.companiesDiscovered },
    { label: "People found", value: workspaceKpis.decisionMakers },
    { label: "Qualified contacts", value: workspaceKpis.qualifiedContacts },
    { label: "Replies received", value: workspaceKpis.replies },
  ];

  const ranked = [...agents].sort((a, b) => b.stats.replies - a.stats.replies);

  return (
    <div className="space-y-8">
      <PageHeader
        title="Analytics"
        subtitle="How your agents are performing across the whole workspace, all time."
      />

      <dl className="grid grid-cols-2 gap-3 xl:grid-cols-4">
        {totals.map((t) => (
          <Card key={t.label} className="px-4 py-4">
            <dt className="text-[12px] text-mist">{t.label}</dt>
            <dd className="mt-1.5 text-[24px] font-semibold tracking-tight text-ink">
              {t.value.toLocaleString()}
            </dd>
          </Card>
        ))}
      </dl>

      <dl className="grid gap-3 sm:grid-cols-3">
        {rates.map((r) => (
          <Card key={r.label} className="px-5 py-5">
            <dt className="text-[13px] font-medium text-ink-soft">{r.label}</dt>
            <dd className="mt-1.5">
              <span className="text-[30px] font-semibold tracking-tight text-ink">
                {r.value}
              </span>
              <p className="mt-1 text-[12px] leading-snug text-mist">{r.note}</p>
            </dd>
          </Card>
        ))}
      </dl>

      <div className="grid gap-6 lg:grid-cols-2">
        <BarList title="Top buying signals" items={analytics.topSignals} />
        <BarList title="Top industries" items={analytics.topIndustries} />
      </div>

      <section aria-labelledby="agent-performance">
        <h2 id="agent-performance" className="mb-3 text-[15px] font-semibold text-ink">
          Agent performance
        </h2>
        <Card>
          <div className="overflow-x-auto">
            <table className="w-full min-w-130 text-left text-[13px]">
              <thead>
                <tr className="border-b border-ink/6 text-[11px] tracking-[0.06em] text-mist uppercase">
                  <th scope="col" className="px-5 py-3 font-semibold">Agent</th>
                  <th scope="col" className="px-4 py-3 text-right font-semibold">Companies</th>
                  <th scope="col" className="px-4 py-3 text-right font-semibold">Qualified</th>
                  <th scope="col" className="px-4 py-3 text-right font-semibold">Contacted</th>
                  <th scope="col" className="px-4 py-3 text-right font-semibold">Replies</th>
                  <th scope="col" className="px-5 py-3 text-right font-semibold">Meetings</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-ink/6">
                {ranked.map((a) => (
                  <tr key={a.id}>
                    <td className="px-5 py-3.5">
                      <Link
                        href={`/agents/${a.id}`}
                        className="rounded font-medium text-ink outline-none hover:text-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500"
                      >
                        {a.name}
                      </Link>
                      <span className="ml-2 text-[11px] text-mist">{a.status}</span>
                    </td>
                    <td className="px-4 py-3.5 text-right tabular-nums text-ink-soft">
                      {a.stats.companies}
                    </td>
                    <td className="px-4 py-3.5 text-right tabular-nums text-ink-soft">
                      {a.stats.qualified}
                    </td>
                    <td className="px-4 py-3.5 text-right tabular-nums text-ink-soft">
                      {a.stats.contacted}
                    </td>
                    <td className="px-4 py-3.5 text-right font-semibold tabular-nums text-ink">
                      {a.stats.replies}
                    </td>
                    <td className="px-5 py-3.5 text-right tabular-nums text-ink-soft">
                      {a.stats.meetings}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </section>
    </div>
  );
}
