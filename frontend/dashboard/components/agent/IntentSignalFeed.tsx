"use client";

// Polls ICP-matched linkedin_signals for the agent campaign, ordered by
// priority (competitor engagement → hiring/job-change/pain → funding).

import { useCallback, useEffect, useState, useTransition } from "react";
import { Radar } from "lucide-react";
import {
  getAgentIntentSignals,
  type IntentSignal,
} from "@/lib/api/agents";
import { cn } from "@/lib/cn";

const KIND_LABEL: Record<string, string> = {
  competitor_engagement: "Competitor post engagement (comments)",
  hiring: "Hiring signal",
  job_change: "Job change",
  pain_post: "Public pain post",
  funding: "Funding / news",
};

export function IntentSignalFeed({
  agentId,
  initial,
}: {
  agentId: string;
  initial?: IntentSignal[];
}) {
  const [signals, setSignals] = useState<IntentSignal[]>(initial ?? []);
  const [pending, startTransition] = useTransition();
  const [scanned, setScanned] = useState(false);

  const refresh = useCallback(() => {
    startTransition(async () => {
      try {
        const next = await getAgentIntentSignals(agentId);
        setSignals(next);
      } catch {
        // Table may not exist until migrations run — keep empty feed.
      } finally {
        setScanned(true);
      }
    });
  }, [agentId]);

  useEffect(() => {
    refresh();
    const t = setInterval(refresh, 5000);
    return () => clearInterval(t);
  }, [refresh]);

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <h3 className="text-[14px] font-semibold text-ink">Live intent signals</h3>
        <span className="text-[12px] text-mist">
          {pending ? "Refreshing…" : scanned ? "Polling every 5s" : "Loading…"}
        </span>
      </div>

      {signals.length === 0 ? (
        <div className="flex items-start gap-3 rounded-2xl border border-dashed border-ink/15 bg-white px-4 py-5">
          <Radar className="mt-0.5 size-5 text-leaf-700" />
          <div>
            <p className="text-[14px] font-medium text-ink">Agent is scanning LinkedIn…</p>
            <p className="mt-1 text-[13px] text-ink-soft">
              ICP-matched leads from competitor engagement, hiring, job changes,
              and pain posts will show here as the Watcher finds them.
            </p>
          </div>
        </div>
      ) : (
        <ul className="space-y-2">
          {signals.map((s) => (
            <li
              key={s.id}
              className="rounded-xl border border-ink/8 bg-white px-4 py-3 shadow-soft"
            >
              <div className="flex flex-wrap items-center gap-2">
                <span
                  className={cn(
                    "rounded-full px-2 py-0.5 text-[11px] font-semibold uppercase tracking-wide",
                    s.priority === 1 && "bg-leaf-500/15 text-leaf-800",
                    s.priority === 2 && "bg-amber-500/15 text-amber-900",
                    s.priority >= 3 && "bg-ink/5 text-mist"
                  )}
                >
                  {KIND_LABEL[s.signalKind] ?? s.signalKind}
                </span>
                <span className="text-[12px] text-mist">
                  {s.observedAt ? new Date(s.observedAt).toLocaleString() : ""}
                </span>
              </div>
              <p className="mt-1.5 text-[14px] font-medium text-ink">
                {s.personName || "Unknown"}
                {s.personTitle ? (
                  <span className="font-normal text-ink-soft"> · {s.personTitle}</span>
                ) : null}
              </p>
              {(s.companyName || s.companyDomain) && (
                <p className="text-[13px] text-ink-soft">
                  {s.companyName}
                  {s.companyDomain ? ` (${s.companyDomain})` : ""}
                </p>
              )}
              {s.textSnippet ? (
                <p className="mt-1 line-clamp-2 text-[13px] text-mist">{s.textSnippet}</p>
              ) : null}
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
