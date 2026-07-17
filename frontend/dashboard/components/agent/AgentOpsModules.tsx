"use client";

// Two live modules on the agent page (not placeholders):
//  1) Lead discovery - next ~50-lead run every 14h (real next_run_at from DB)
//  2) LinkedIn auto-outreach - connect + top-10 invites / messages (10/10 caps)

import { useCallback, useEffect, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import {
  Clock,
  Linkedin,
  Loader2,
  Radio,
  RefreshCw,
  Shield,
  Zap,
} from "lucide-react";
import {
  enableAutoOutreach,
  getAgentOpsStatus,
  scheduleDiscoveryNow,
  type AgentOpsStatus,
} from "@/lib/api/agents";
import {
  startLinkedInConnect,
  type LinkedInSenderStatus,
} from "@/lib/onboarding/actions";
import { cn } from "@/lib/cn";

function formatCountdown(ms: number): string {
  if (ms <= 0) return "due now";
  const totalSec = Math.floor(ms / 1000);
  const h = Math.floor(totalSec / 3600);
  const m = Math.floor((totalSec % 3600) / 60);
  const s = totalSec % 60;
  if (h > 48) {
    const d = Math.floor(h / 24);
    return `${d}d ${h % 24}h`;
  }
  if (h > 0) return `${h}h ${m}m`;
  if (m > 0) return `${m}m ${s}s`;
  return `${s}s`;
}

function formatWhen(iso: string | null): string {
  if (!iso) return "-";
  try {
    return new Intl.DateTimeFormat(undefined, {
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
    }).format(new Date(iso));
  } catch {
    return iso;
  }
}

export function AgentOpsModules({
  agentId,
  initialLinkedIn,
}: {
  agentId: string;
  initialLinkedIn?: LinkedInSenderStatus;
}) {
  const router = useRouter();
  const [ops, setOps] = useState<AgentOpsStatus | null>(null);
  const [now, setNow] = useState(() => Date.now());
  const [err, setErr] = useState("");
  const [pending, startTransition] = useTransition();

  const refresh = useCallback(async () => {
    try {
      const s = await getAgentOpsStatus(agentId);
      setOps(s);
    } catch {
      /* ignore */
    }
  }, [agentId]);

  useEffect(() => {
    void refresh();
    const poll = setInterval(() => void refresh(), 30_000);
    return () => clearInterval(poll);
  }, [refresh]);

  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);

  const nextMs =
    ops?.nextRunAt != null ? new Date(ops.nextRunAt).getTime() - now : null;
  const inviteMs =
    ops?.nextInviteWindowAt != null
      ? new Date(ops.nextInviteWindowAt).getTime() - now
      : null;

  const runDiscovery = () => {
    setErr("");
    startTransition(async () => {
      const res = await scheduleDiscoveryNow(agentId);
      if (!res.ok) {
        setErr(res.error || "Could not schedule discovery.");
        return;
      }
      await refresh();
      router.refresh();
    });
  };

  const connectLinkedIn = () => {
    setErr("");
    startTransition(async () => {
      let timezone = "";
      try {
        timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || "";
      } catch {
        /* ignore */
      }
      const res = await startLinkedInConnect({
        successPath: `/agents/${agentId}?linkedin=connected`,
        failurePath: `/agents/${agentId}?linkedin=failed`,
        timezone,
      });
      if (!res.ok || !res.url) {
        setErr(res.error || "Could not start LinkedIn connect.");
        return;
      }
      window.location.href = res.url;
    });
  };

  const toggleOutreach = (enabled: boolean) => {
    setErr("");
    startTransition(async () => {
      const res = await enableAutoOutreach(agentId, enabled);
      if (!res.ok) {
        setErr(res.error || "Could not update auto-outreach.");
        return;
      }
      await refresh();
      router.refresh();
    });
  };

  const liConnected = ops?.linkedinConnected ?? initialLinkedIn?.connected ?? false;
  const autoOn = !!(ops?.autoInvite && ops?.autoMessage && !ops?.dryRun);

  return (
    <div className="space-y-3">
      <div className="grid gap-3 lg:grid-cols-2">
        {/* ── Module 1: Lead discovery every 14h · ~50 leads ── */}
        <div className="rounded-2xl border border-ink/8 bg-white p-4 shadow-sm sm:p-5">
          <div className="flex items-start gap-3">
            <span className="flex size-10 shrink-0 items-center justify-center rounded-xl bg-leaf-50 text-leaf-700">
              <Radio className="size-5" />
            </span>
            <div className="min-w-0 flex-1">
              <p className="text-[13px] font-semibold text-ink">Lead discovery · every 14 hours</p>
              <p className="mt-0.5 text-[12px] leading-snug text-mist">
                Up to <strong className="font-medium text-ink">{ops?.batchTarget ?? 50} leads</strong> per
                run - job change ≤150d + Matches your ICP. No LinkedIn for discovery.
              </p>
            </div>
          </div>

          <div className="mt-4 grid grid-cols-2 gap-2 sm:grid-cols-3">
            <Stat
              label="Next run"
              value={
                !ops?.leadsSourcingEnabled || !ops?.agentRunning
                  ? "Paused"
                  : nextMs == null
                    ? "Scheduling…"
                    : formatCountdown(nextMs)
              }
              accent={nextMs != null && nextMs <= 0 ? "leaf" : "default"}
            />
            <Stat
              label="Last run"
              value={ops?.lastRunAt ? formatWhen(ops.lastRunAt) : "Not yet"}
            />
            <Stat
              label="In Contacts"
              value={String(ops?.contactsCount ?? "-")}
            />
          </div>

          <div className="mt-3 flex flex-wrap items-center gap-2">
            <span
              className={cn(
                "inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-[11px] font-semibold",
                ops?.leadsSourcingEnabled && ops?.agentRunning
                  ? "bg-leaf-50 text-leaf-800"
                  : "bg-amber-50 text-amber-800",
              )}
            >
              <Clock className="size-3" />
              {ops?.leadsSourcingEnabled && ops?.agentRunning
                ? `Cadence ${ops.intervalHours}h · live`
                : "Sourcing off"}
            </span>
            
          </div>
        </div>

        {/* ── Module 2: LinkedIn auto-outreach ── */}
        <div className="rounded-2xl border border-ink/8 bg-white p-4 shadow-sm sm:p-5">
          <div className="flex items-start gap-3">
            <span
              className={cn(
                "flex size-10 shrink-0 items-center justify-center rounded-xl",
                liConnected ? "bg-[#0A66C2]/10 text-[#0A66C2]" : "bg-paper text-mist",
              )}
            >
              <Linkedin className="size-5" fill={liConnected ? "currentColor" : "none"} />
            </span>
            <div className="min-w-0 flex-1">
              <p className="text-[13px] font-semibold text-ink">Auto outreach · LinkedIn</p>
              <p className="mt-0.5 text-[12px] leading-snug text-mist">
                Connect LinkedIn → top <strong className="font-medium text-ink">10</strong> leads get
                connection requests; approved messages send on accept. Caps:{" "}
                <strong className="font-medium text-ink">10 invites / 10 messages</strong> per 24h per
                account.
              </p>
            </div>
          </div>

          <div className="mt-4 grid grid-cols-2 gap-2 sm:grid-cols-3">
            <Stat
              label="LinkedIn"
              value={liConnected ? "Connected" : "Not connected"}
              accent={liConnected ? "leaf" : "amber"}
            />
            <Stat
              label="Invites (24h)"
              value={`${ops?.invitesUsed24h ?? 0}/${ops?.inviteCap ?? 10}`}
            />
            <Stat
              label="Messages (24h)"
              value={`${ops?.messagesUsed24h ?? 0}/${ops?.messageCap ?? 10}`}
            />
          </div>

          {(ops?.queueDepth ?? 0) > 0 || inviteMs != null ? (
            <p className="mt-2 text-[11px] text-mist">
              Queue: {ops?.queueDepth ?? 0} · Next invite window:{" "}
              {inviteMs == null ? "-" : inviteMs <= 0 ? "due" : formatCountdown(inviteMs)}
            </p>
          ) : null}

          <div className="mt-3 flex flex-wrap items-center gap-2">
            {!liConnected ? (
              <button
                type="button"
                disabled={pending}
                onClick={connectLinkedIn}
                className="inline-flex min-h-8 items-center gap-1.5 rounded-full bg-[#0A66C2] px-3.5 text-[12px] font-semibold text-white outline-none hover:bg-[#004182] disabled:opacity-50"
              >
                {pending ? <Loader2 className="size-3.5 animate-spin" /> : <Linkedin className="size-3.5" />}
                Connect LinkedIn
              </button>
            ) : (
              <button
                type="button"
                disabled={pending}
                onClick={() => toggleOutreach(!autoOn)}
                className={cn(
                  "inline-flex min-h-8 items-center gap-1.5 rounded-full px-3.5 text-[12px] font-semibold outline-none disabled:opacity-50",
                  autoOn
                    ? "border border-ink/10 bg-white text-ink hover:border-ink/25"
                    : "bg-leaf-600 text-white hover:bg-leaf-700",
                )}
              >
                {pending ? (
                  <Loader2 className="size-3.5 animate-spin" />
                ) : (
                  <Zap className="size-3.5" />
                )}
                {autoOn ? "Pause auto-outreach" : "Enable auto-outreach"}
              </button>
            )}
            <span
              className={cn(
                "inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-[11px] font-semibold",
                autoOn ? "bg-leaf-50 text-leaf-800" : "bg-ink/5 text-mist",
              )}
            >
              <Shield className="size-3" />
              {autoOn ? "Live · 10/10 caps" : liConnected ? "Connected · outreach off" : "Needs LinkedIn"}
            </span>
          </div>
        </div>
      </div>

      {err ? (
        <p className="text-[12px] font-medium text-amber-800" role="alert">
          {err}
        </p>
      ) : null}
    </div>
  );
}

function Stat({
  label,
  value,
  accent = "default",
}: {
  label: string;
  value: string;
  accent?: "default" | "leaf" | "amber";
}) {
  return (
    <div className="rounded-xl border border-ink/6 bg-cream/40 px-3 py-2">
      <p className="text-[10px] font-semibold uppercase tracking-wide text-mist">{label}</p>
      <p
        className={cn(
          "mt-0.5 text-[13px] font-semibold tabular-nums",
          accent === "leaf" && "text-leaf-700",
          accent === "amber" && "text-amber-700",
          accent === "default" && "text-ink",
        )}
      >
        {value}
      </p>
    </div>
  );
}
