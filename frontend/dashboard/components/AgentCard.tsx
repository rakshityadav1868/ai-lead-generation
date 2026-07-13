import Link from "next/link";
import { ArrowUpRight, CircleAlert } from "lucide-react";
import type { Agent } from "@/lib/data";
import { cn } from "@/lib/cn";
import { LeadsSourcingToggle } from "@/components/LeadsSourcingToggle";

export function AgentCard({ agent }: { agent: Agent }) {
  const running = agent.status === "Running";
  return (
    <Link
      href={`/agents/${agent.id}`}
      className="group block rounded-2xl border border-ink/8 bg-white p-5 shadow-soft transition-shadow outline-none hover:shadow-lift focus-visible:ring-2 focus-visible:ring-leaf-500"
    >
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <p className="flex items-center gap-2 text-[15px] font-semibold text-ink">
            {agent.name}
            <ArrowUpRight className="size-3.5 text-mist opacity-0 transition-opacity group-hover:opacity-100" />
          </p>
          <p className="mt-1 line-clamp-1 text-[13px] text-mist">{agent.icp}</p>
        </div>
        <span
          className={cn(
            "inline-flex shrink-0 items-center gap-1.5 rounded-full border px-2.5 py-0.5 text-[11px] font-medium",
            running
              ? "border-leaf-200 bg-leaf-50 text-leaf-700"
              : "border-ink/10 bg-paper text-mist",
          )}
        >
          <span
            className={cn(
              "size-1.5 rounded-full",
              running ? "pulse-dot bg-leaf-500" : "bg-mist/60",
            )}
            aria-hidden
          />
          {agent.status}
        </span>
      </div>

      <dl className="mt-4 grid grid-cols-3 gap-3 border-t border-ink/6 pt-4">
        <div>
          <dt className="text-[11px] text-mist">Companies today</dt>
          <dd className="mt-0.5 text-[17px] font-semibold tracking-tight text-ink">
            {agent.companiesToday}
          </dd>
        </div>
        <div>
          <dt className="text-[11px] text-mist">Qualified</dt>
          <dd className="mt-0.5 text-[17px] font-semibold tracking-tight text-ink">
            {agent.qualifiedContacts}
          </dd>
        </div>
        <div>
          <dt className="text-[11px] text-mist">Last activity</dt>
          <dd className="mt-0.5 text-[13px] font-medium text-ink-soft">
            {agent.lastActivity}
          </dd>
        </div>
      </dl>

      {!agent.healthy && agent.healthNote && (
        <p className="mt-3 flex items-center gap-1.5 rounded-lg bg-amber-50 px-2.5 py-1.5 text-[12px] font-medium text-amber-600">
          <CircleAlert className="size-3.5" strokeWidth={2.2} />
          {agent.healthNote}
        </p>
      )}

      <LeadsSourcingToggle
        agentId={agent.id}
        enabled={agent.leadsSourcingEnabled}
        running={running}
        className="mt-4"
      />
    </Link>
  );
}
