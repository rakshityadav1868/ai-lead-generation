"use client";

// AgentStatusWidget — floating top-right pill shown after agent launch.
// Polls the agent job every 3s and shows live stage, query count, and
// contacts found. Auto-dismisses when the job finishes or errors.

import { useEffect, useRef, useState, useCallback } from "react";
import { useRouter } from "next/navigation";
import { Bot, X, Zap, Users, Search, CheckCircle2, AlertCircle, Square } from "lucide-react";
import { getJob, cancelJob, type JobView } from "@/lib/onboarding/actions";

type WidgetStatus = "running" | "done" | "error" | "dismissed";

export function AgentStatusWidget({ jobId }: { jobId: string }) {
  const router = useRouter();
  const [job, setJob] = useState<JobView | null>(null);
  const [status, setStatus] = useState<WidgetStatus>("running");
  const [contactCount, setContactCount] = useState(0);
  const [stopping, setStopping] = useState(false);
  const intervalRef = useRef<ReturnType<typeof setInterval> | null>(null);

  const handleStop = async () => {
    setStopping(true);
    try {
      const res = await cancelJob(jobId);
      if (res.ok) {
        setStatus("error");
        if (intervalRef.current) clearInterval(intervalRef.current);
        // Refresh page to sync any partial leads
        router.refresh();
      }
    } catch {
      // Ignore
    } finally {
      setStopping(false);
    }
  };

  const poll = useCallback(async () => {
    try {
      const j = await getJob(jobId);
      if (!j) return;
      setJob(j);

      // Try to extract contact/company counts from the result blob
      if (j.result) {
        const count =
          (j.result as Record<string, unknown>)["contacts"] ??
          (j.result as Record<string, unknown>)["qualified"] ??
          0;
        if (typeof count === "number") setContactCount(count);
      }

      if (j.status === "done") {
        setStatus("done");
        if (intervalRef.current) clearInterval(intervalRef.current);
        // Refresh to surface the new contacts, then dismiss the widget so it
        // disappears once discovery (companies → people → qualification) is done.
        setTimeout(() => router.refresh(), 3000);
        setTimeout(() => setStatus("dismissed"), 5000);
      } else if (j.status === "error") {
        setStatus("error");
        if (intervalRef.current) clearInterval(intervalRef.current);
      }
    } catch {
      // Silently ignore poll errors
    }
  }, [jobId, router]);

  useEffect(() => {
    poll();
    intervalRef.current = setInterval(poll, 3000);
    return () => {
      if (intervalRef.current) clearInterval(intervalRef.current);
    };
  }, [poll]);

  if (status === "dismissed") return null;

  const isRunning = status === "running";
  const isDone = status === "done";
  const isError = status === "error";

  const currentStage = job?.stage_label || job?.stage || "Starting…";
  const stages = job?.stages ?? [];
  const doneStages = stages.filter((s) => s.status === "done").length;
  const totalStages = stages.length || 5;
  const pct = Math.round((doneStages / totalStages) * 100);

  return (
    <div
      className="agent-widget fixed top-4 right-4 z-50 w-[320px] rounded-2xl shadow-2xl border overflow-hidden"
      style={{
        background: "linear-gradient(135deg, #0f1f14 0%, #1a3322 100%)",
        borderColor: "rgba(74, 222, 128, 0.2)",
        animation: "slideInRight 0.35s cubic-bezier(0.34, 1.56, 0.64, 1)",
      }}
    >
      <style>{`
        @keyframes slideInRight {
          from { opacity: 0; transform: translateX(24px) scale(0.95); }
          to   { opacity: 1; transform: translateX(0) scale(1); }
        }
        @keyframes pulse-glow {
          0%, 100% { box-shadow: 0 0 0 0 rgba(74, 222, 128, 0.4); }
          50%       { box-shadow: 0 0 0 6px rgba(74, 222, 128, 0); }
        }
        .agent-dot { animation: pulse-glow 2s ease-in-out infinite; }
        @keyframes shimmer {
          0%   { background-position: -200% center; }
          100% { background-position: 200% center; }
        }
        .progress-bar {
          background: linear-gradient(90deg, #16a34a 0%, #4ade80 50%, #16a34a 100%);
          background-size: 200% auto;
          animation: shimmer 2s linear infinite;
        }
      `}</style>

      {/* Header */}
      <div className="flex items-center justify-between px-4 pt-4 pb-3">
        <div className="flex items-center gap-2.5">
          <div
            className="agent-dot flex size-8 items-center justify-center rounded-full"
            style={{ background: "rgba(74, 222, 128, 0.15)", border: "1px solid rgba(74, 222, 128, 0.4)" }}
          >
            {isDone ? (
              <CheckCircle2 className="size-4 text-green-400" />
            ) : isError ? (
              <AlertCircle className="size-4 text-red-400" />
            ) : (
              <Bot className="size-4 text-green-400" />
            )}
          </div>
          <div>
            <p className="text-[13px] font-semibold text-white leading-tight">
              {isDone ? "Discovery complete ✓" : isError ? "Discovery error" : "Discovering leads"}
            </p>
            <p className="text-[11px] text-green-400/70 leading-tight mt-0.5">
              {isDone ? "New companies & contacts ready" : isError ? "Check activity feed" : "Finding companies & decision makers…"}
            </p>
          </div>
        </div>
        <button
          onClick={() => setStatus("dismissed")}
          className="flex size-6 items-center justify-center rounded-full text-white/30 hover:text-white/70 transition-colors outline-none"
        >
          <X className="size-3.5" />
        </button>
      </div>

      {/* Progress bar */}
      {(isRunning || isDone) && (
        <div className="px-4 pb-3">
          <div className="h-1 rounded-full overflow-hidden" style={{ background: "rgba(255,255,255,0.08)" }}>
            <div
              className={`h-full rounded-full transition-all duration-700 ${isDone ? "bg-green-400" : "progress-bar"}`}
              style={{ width: `${isDone ? 100 : Math.max(pct, 8)}%` }}
            />
          </div>
        </div>
      )}

      {/* Current stage */}
      {isRunning && job && (
        <div className="flex flex-col gap-2 mx-4 mb-3">
          <div
            className="rounded-xl px-3 py-2.5 flex items-center gap-2"
            style={{ background: "rgba(255,255,255,0.05)", border: "1px solid rgba(255,255,255,0.07)" }}
          >
            <Zap className="size-3.5 shrink-0 text-green-400" />
            <p className="text-[12px] text-white/80 leading-snug truncate">{currentStage}</p>
          </div>
          <button
            onClick={handleStop}
            disabled={stopping}
            className="w-full flex items-center justify-center gap-1.5 py-1.5 rounded-lg border border-red-500/25 bg-red-950/20 text-red-400 hover:bg-red-900/35 active:bg-red-900/45 text-[11.5px] font-semibold tracking-wide transition-colors outline-none cursor-pointer disabled:opacity-50"
          >
            <Square className="size-2.5 fill-red-400 text-red-400" />
            {stopping ? "Stopping..." : "Stop Agent"}
          </button>
        </div>
      )}

      {/* Stage checklist */}
      {stages.length > 0 && (
        <div className="px-4 pb-3 space-y-1">
          {stages.map((s) => (
            <div key={s.key} className="flex items-center gap-2">
              <div
                className="size-1.5 rounded-full shrink-0"
                style={{
                  background:
                    s.status === "done"
                      ? "#4ade80"
                      : s.status === "running"
                      ? "#facc15"
                      : "rgba(255,255,255,0.2)",
                  boxShadow: s.status === "running" ? "0 0 6px #facc15" : "none",
                }}
              />
              <span
                className="text-[11.5px] leading-tight"
                style={{
                  color:
                    s.status === "done"
                      ? "rgba(74,222,128,0.9)"
                      : s.status === "running"
                      ? "rgba(255,255,255,0.9)"
                      : "rgba(255,255,255,0.35)",
                }}
              >
                {s.label}
              </span>
            </div>
          ))}
        </div>
      )}

      {/* Stats row */}
      <div
        className="flex items-center justify-between px-4 py-3"
        style={{ borderTop: "1px solid rgba(255,255,255,0.07)" }}
      >
        <div className="flex items-center gap-1.5 text-[11px] text-white/50">
          <Search className="size-3" />
          <span>Scanning plan queries</span>
        </div>
        {contactCount > 0 && (
          <div className="flex items-center gap-1 text-[11px] font-medium text-green-400">
            <Users className="size-3" />
            <span>{contactCount} contacts</span>
          </div>
        )}
      </div>
    </div>
  );
}
