"use client";

// Agent Settings - Connect LinkedIn only.
// Unipile stays on the platform (our API key). The user never creates a Unipile
// account; Hosted Auth opens a LinkedIn login and we store account_id server-side.

import { useEffect, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Linkedin, ChevronDown, Check, Unplug, Shield } from "lucide-react";
import {
  disconnectLinkedInAccount,
  getLinkedInSenderStatus,
  startLinkedInConnect,
  type LinkedInSenderStatus,
} from "@/lib/onboarding/actions";
import {
  MAX_DAILY_INVITES,
  MAX_DAILY_MESSAGES,
  MAX_WEEKLY_INVITES,
} from "@/lib/onboarding/constants";
import { cn } from "@/lib/cn";

export function LinkedInSenderSettings({
  initial,
  compact = false,
}: {
  initial?: LinkedInSenderStatus;
  /** Tighter layout for Agent Settings card row */
  compact?: boolean;
}) {
  const router = useRouter();
  const [status, setStatus] = useState<LinkedInSenderStatus>(
    initial ?? { connected: false, email: "", cookieHint: "" },
  );
  const [open, setOpen] = useState(false);
  const [error, setError] = useState("");
  const [okMsg, setOkMsg] = useState("");
  const [pending, startTransition] = useTransition();
  const localOverrideRef = useRef(false);

  useEffect(() => {
    if (localOverrideRef.current) {
      if (
        initial &&
        initial.connected === status.connected &&
        (initial.email || "") === (status.email || "")
      ) {
        localOverrideRef.current = false;
      }
      return;
    }
    if (initial) {
      setStatus(initial);
      return;
    }
    let cancelled = false;
    (async () => {
      try {
        const s = await getLinkedInSenderStatus();
        if (!cancelled) setStatus(s);
      } catch {
        /* ignore */
      }
    })();
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initial?.email, initial?.connected, initial?.cookieHint, initial?.viaUnipile]);

  const connect = () => {
    setError("");
    setOkMsg("");
    startTransition(async () => {
      // Per-user locale from THIS browser - never a global Asia/Kolkata default.
      let timezone = "";
      try {
        timezone = Intl.DateTimeFormat().resolvedOptions().timeZone || "";
      } catch {
        timezone = "";
      }
      const res = await startLinkedInConnect({
        successPath: compact ? "/agents?linkedin=connected" : "/settings?linkedin=connected",
        failurePath: compact ? "/agents?linkedin=failed" : "/settings?linkedin=failed",
        timezone,
      });
      if (!res.ok || !res.url) {
        setError(res.error || "Could not start LinkedIn connect.");
        return;
      }
      // Full redirect to Hosted Auth (not iframe - captcha/OAuth need top window).
      // User authenticates from their own network; Unipile pins a proxy near them.
      window.location.href = res.url;
    });
  };

  const disconnect = () => {
    setError("");
    setOkMsg("");
    if (
      !confirm(
        "Disconnect LinkedIn? Automated invites and messages will stop until you connect again.",
      )
    ) {
      return;
    }
    startTransition(async () => {
      const res = await disconnectLinkedInAccount();
      if (!res.ok) {
        setError(res.error || "Could not disconnect.");
        return;
      }
      localOverrideRef.current = true;
      setStatus({ connected: false, email: "", cookieHint: "", viaUnipile: false });
      setOkMsg("LinkedIn disconnected.");
      setOpen(false);
      router.refresh();
    });
  };

  const displayLabel = status.connected
    ? status.email || "LinkedIn connected"
    : "Not connected";

  return (
    <div className={cn(!compact && "space-y-0")}>
      <div className="flex flex-wrap items-center gap-3 px-5 py-4">
        <span
          className={cn(
            "flex size-10 items-center justify-center rounded-xl",
            status.connected ? "bg-[#0A66C2]/10 text-[#0A66C2]" : "bg-paper text-mist",
          )}
        >
          <Linkedin className="size-5" fill={status.connected ? "currentColor" : "none"} />
        </span>
        <div className="min-w-0 flex-1">
          <p className="text-[13px] font-semibold text-ink">
            {compact ? "LinkedIn sender" : "LinkedIn"}
          </p>
          <p className="truncate text-[12px] text-ink-soft">{displayLabel}</p>
          {status.connected && (
            <p className="mt-0.5 text-[10px] text-mist">
              {status.viaUnipile !== false
                ? "Connected securely · change anytime"
                : "Legacy session · reconnect recommended"}
              {status.cookieHint ? ` · ${status.cookieHint}` : ""}
            </p>
          )}
        </div>
        <span
          className={cn(
            "rounded-full px-2.5 py-1 text-[11px] font-semibold",
            status.connected ? "bg-leaf-50 text-leaf-800" : "bg-amber-50 text-amber-800",
          )}
        >
          {status.connected ? "Connected" : "Disconnected"}
        </span>
        <button
          type="button"
          onClick={() => {
            setOpen((v) => !v);
            setError("");
            setOkMsg("");
          }}
          className="inline-flex min-h-9 items-center gap-1 rounded-full border border-ink/10 bg-white px-3 text-[12px] font-medium text-ink outline-none hover:border-ink/25 focus-visible:ring-2 focus-visible:ring-leaf-500"
        >
          {status.connected ? "Change account" : "Connect"}
          <ChevronDown className={cn("size-3.5 transition-transform", open && "rotate-180")} />
        </button>
      </div>

      {open && (
        <div
          className="space-y-3 border-t border-ink/6 bg-paper/40 px-5 py-4"
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              e.stopPropagation();
            }
          }}
        >
          <p className="text-[12px] leading-relaxed text-ink-soft">
            Connect <strong className="font-medium text-ink">your LinkedIn</strong> so the agent
            can send invites and messages as you. You only log into LinkedIn - no third-party
            dashboards, no API keys, no cookies to copy.
          </p>
          <div className="flex items-start gap-2 rounded-xl border border-leaf-200/80 bg-leaf-50/60 px-3 py-2.5">
            <Shield className="mt-0.5 size-3.5 shrink-0 text-leaf-700" />
            <p className="text-[11px] leading-relaxed text-leaf-900">
              Safe caps: ≤{MAX_DAILY_INVITES} invites/day, ≤{MAX_DAILY_MESSAGES} messages/day, ≤
              {MAX_WEEKLY_INVITES}/week · human-like delays · work hours in{" "}
              <strong className="font-semibold">your</strong> timezone · send path uses a proxy
              near you (not one shared office IP). Automation can still risk restrictions.
            </p>
          </div>
          {error && (
            <p className="text-[12px] font-medium text-amber-800" role="alert">
              {error}
            </p>
          )}
          {okMsg && (
            <p className="flex items-start gap-1.5 text-[12px] font-medium text-leaf-800">
              <Check className="mt-0.5 size-3.5 shrink-0" />
              {okMsg}
            </p>
          )}
          <div className="flex flex-wrap items-center gap-2 pt-1">
            <button
              type="button"
              disabled={pending}
              onClick={connect}
              className="inline-flex min-h-9 items-center rounded-full bg-[#0A66C2] px-4 text-[12px] font-semibold text-white outline-none hover:bg-[#004182] focus-visible:ring-2 focus-visible:ring-leaf-500 disabled:opacity-50"
            >
              {pending
                ? "Opening LinkedIn…"
                : status.connected
                  ? "Change LinkedIn account"
                  : "Connect LinkedIn"}
            </button>
            {status.connected && (
              <button
                type="button"
                disabled={pending}
                onClick={disconnect}
                className="inline-flex min-h-9 items-center gap-1.5 rounded-full border border-ink/10 bg-white px-3 text-[12px] font-medium text-mist outline-none hover:border-ink/20 hover:text-ink disabled:opacity-50"
              >
                <Unplug className="size-3.5" />
                Disconnect
              </button>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
