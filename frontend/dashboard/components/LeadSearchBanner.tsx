"use client";

// LeadSearchBanner — calm top toast while the agent is listening for intent
// signals. Copy avoids "this is taking too long"; matches stream in 1-by-1.

import { useCallback, useEffect, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { Radio } from "lucide-react";
import {
  getActiveLeadSearch,
  type LeadSearchStatus,
} from "@/lib/api/agents";

export function LeadSearchBanner({
  initial,
}: {
  initial: LeadSearchStatus;
}) {
  const router = useRouter();
  const [status, setStatus] = useState<LeadSearchStatus>(initial);
  const wasSearching = useRef(initial.searching);
  const intervalRef = useRef<ReturnType<typeof setInterval> | null>(null);

  const poll = useCallback(async () => {
    try {
      const next = await getActiveLeadSearch();
      setStatus(next);
      // When a run finishes, refresh so Contacts / agent stats update.
      if (wasSearching.current && !next.searching) {
        router.refresh();
      }
      wasSearching.current = next.searching;
    } catch {
      // ignore transient poll errors
    }
  }, [router]);

  useEffect(() => {
    setStatus(initial);
    wasSearching.current = initial.searching;
  }, [initial.searching, initial.agentName]);

  useEffect(() => {
    // Always poll lightly so a batch started after page load still shows the toast.
    intervalRef.current = setInterval(poll, 4000);
    return () => {
      if (intervalRef.current) clearInterval(intervalRef.current);
    };
  }, [poll]);

  if (!status.searching) return null;

  const name = (status.agentName || "").trim();
  const label = name
    ? `${name} is watching for intent signals`
    : "Watching for intent signals";

  return (
    <div
      className="lead-search-banner fixed top-4 left-1/2 z-50 -translate-x-1/2"
      role="status"
      aria-live="polite"
    >
      <style>{`
        @keyframes leadSearchIn {
          from { opacity: 0; transform: translate(-50%, -8px); }
          to   { opacity: 1; transform: translate(-50%, 0); }
        }
        @keyframes leadSearchPulse {
          0%, 100% { opacity: 1; }
          50%      { opacity: 0.55; }
        }
        .lead-search-banner {
          animation: leadSearchIn 0.28s ease-out both;
        }
        .lead-search-dot {
          animation: leadSearchPulse 1.4s ease-in-out infinite;
        }
      `}</style>
      <div
        className="flex max-w-[min(92vw,420px)] items-center gap-2 rounded-full border px-3.5 py-1.5 shadow-lg backdrop-blur-md"
        style={{
          background: "rgba(15, 31, 20, 0.92)",
          borderColor: "rgba(74, 222, 128, 0.28)",
          boxShadow: "0 8px 28px rgba(0,0,0,0.28)",
        }}
      >
        <span
          className="lead-search-dot flex size-5 shrink-0 items-center justify-center rounded-full"
          style={{
            background: "rgba(74, 222, 128, 0.15)",
            border: "1px solid rgba(74, 222, 128, 0.4)",
          }}
        >
          <Radio className="size-3 text-green-400" />
        </span>
        <span className="min-w-0 truncate text-[12.5px] font-medium tracking-wide text-white/90">
          {label}
        </span>
        <span className="hidden text-[11px] text-white/55 sm:inline">
          · matches appear one by one
        </span>
      </div>
    </div>
  );
}
