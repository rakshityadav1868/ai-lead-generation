"use client";

import { useEffect, useState, useTransition } from "react";
import { Search } from "lucide-react";
import { setLeadsSourcing } from "@/lib/api/agents";
import { cn } from "@/lib/cn";

// Compact "Leads sourcing" switch used on the agent list card. The card itself
// is a <Link>, so every interaction here stops propagation + prevents default so
// toggling never navigates to the agent detail page.
export function LeadsSourcingToggle({
  agentId,
  enabled,
  running,
  className,
}: {
  agentId: string;
  enabled: boolean;
  running: boolean;
  className?: string;
}) {
  const [on, setOn] = useState(enabled);
  const [pending, startTransition] = useTransition();

  useEffect(() => setOn(enabled), [enabled]);

  const toggle = (e: React.MouseEvent | React.KeyboardEvent) => {
    e.preventDefault();
    e.stopPropagation();
    if (!running || pending) return;
    const next = !on;
    setOn(next); // optimistic
    startTransition(async () => {
      const res = await setLeadsSourcing(agentId, next);
      if (!res.ok) setOn(!next); // revert on failure
    });
  };

  const active = on && running;

  return (
    <div
      className={cn(
        "flex items-center gap-2.5 rounded-xl border border-ink/8 bg-paper/60 px-3 py-2.5",
        className,
      )}
    >
      <span className="flex size-7 shrink-0 items-center justify-center rounded-lg bg-amber-50 text-amber-600">
        <Search className="size-3.5" />
      </span>
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-1.5">
          <p className="text-[12.5px] font-semibold text-ink">Leads sourcing</p>
          {active && (
            <span className="rounded-full bg-leaf-100 px-1.5 py-px text-[9px] font-bold uppercase tracking-wide text-leaf-700">
              Active
            </span>
          )}
        </div>
        <p className="truncate text-[11px] text-mist">
          {running ? "Auto-discovers new leads every 14h" : "Resumes when agent is running"}
        </p>
      </div>
      {/* role=switch on a span (not a <button>) so it stays valid HTML inside the
          card's <a> wrapper and never triggers a hydration warning. */}
      <span
        role="switch"
        tabIndex={running ? 0 : -1}
        aria-checked={on}
        aria-disabled={pending || !running}
        aria-label="Toggle lead sourcing"
        onClick={toggle}
        onKeyDown={(e) => (e.key === "Enter" || e.key === " ") && toggle(e)}
        className={cn(
          "relative h-5 w-9 shrink-0 cursor-pointer rounded-full transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500",
          active ? "bg-leaf-600" : "bg-ink/15",
          (pending || !running) && "cursor-not-allowed opacity-50",
        )}
      >
        <span
          className={cn(
            "absolute top-0.5 size-4 rounded-full bg-white shadow transition-all",
            active ? "left-[18px]" : "left-0.5",
          )}
        />
      </span>
    </div>
  );
}
