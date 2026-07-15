"use client";

// Change / reconnect the workspace LinkedIn account (email + optional li_at).
// Used on Settings and Agent → Settings. Updates onboarding_states so
// voyagerwatcher + outreach use this session after restart/refresh.

import { useEffect, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Linkedin, ChevronDown, Check, Unplug } from "lucide-react";
import {
  disconnectLinkedInAccount,
  getLinkedInSenderStatus,
  updateLinkedInAccount,
  type LinkedInSenderStatus,
} from "@/lib/onboarding/actions";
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
  const [email, setEmail] = useState(initial?.email ?? "");
  const [liAt, setLiAt] = useState("");
  const [error, setError] = useState("");
  const [okMsg, setOkMsg] = useState("");
  const [pending, startTransition] = useTransition();
  // After a successful save, ignore stale `initial` props until they catch up
  // (router.refresh can re-send the old agent.settings email for one render).
  const localOverrideRef = useRef(false);

  const applyStatus = (s: LinkedInSenderStatus) => {
    setStatus(s);
    setEmail(s.email || "");
  };

  useEffect(() => {
    if (localOverrideRef.current) {
      // Parent still has old email — don't clobber what we just saved.
      if (initial && initial.email === status.email) {
        localOverrideRef.current = false;
      }
      return;
    }
    if (initial) {
      applyStatus(initial);
      return;
    }
    let cancelled = false;
    (async () => {
      try {
        const s = await getLinkedInSenderStatus();
        if (!cancelled) applyStatus(s);
      } catch {
        /* ignore */
      }
    })();
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only re-sync when server initial changes
  }, [initial?.email, initial?.connected, initial?.cookieHint]);

  const refreshFromServer = async () => {
    try {
      const s = await getLinkedInSenderStatus();
      applyStatus(s);
      localOverrideRef.current = true;
    } catch {
      /* keep local */
    }
  };

  const save = () => {
    setError("");
    setOkMsg("");
    startTransition(async () => {
      const res = await updateLinkedInAccount({
        email: email.trim(),
        liAt: liAt.trim() || undefined,
      });
      if (!res.ok) {
        setError(res.error || "Could not update LinkedIn account.");
        return;
      }
      setLiAt("");
      const nextEmail = res.email || email.trim();
      localOverrideRef.current = true;
      setStatus({
        connected: true,
        email: nextEmail,
        cookieHint: liAt.trim() ? "•••• updated" : status.cookieHint || "•••• saved",
      });
      setEmail(nextEmail);
      setOkMsg(
        liAt.trim()
          ? "LinkedIn account updated. Restart voyagerwatcher so discovery uses the new cookie."
          : "Email label updated.",
      );
      setOpen(false);
      // Pull canonical row from DB (source of truth), then refresh RSC tree.
      await refreshFromServer();
      router.refresh();
    });
  };

  const disconnect = () => {
    setError("");
    setOkMsg("");
    if (!confirm("Disconnect LinkedIn? Intent discovery will stop until you connect again.")) {
      return;
    }
    startTransition(async () => {
      const res = await disconnectLinkedInAccount();
      if (!res.ok) {
        setError(res.error || "Could not disconnect.");
        return;
      }
      localOverrideRef.current = true;
      setStatus({ connected: false, email: "", cookieHint: "" });
      setEmail("");
      setLiAt("");
      setOkMsg("LinkedIn disconnected.");
      setOpen(false);
      router.refresh();
    });
  };

  const displayEmail = status.email || (status.connected ? "Connected (no email label)" : "Not connected");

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
          <p className="truncate text-[12px] text-ink-soft">{displayEmail}</p>
          {status.connected && status.cookieHint && (
            <p className="mt-0.5 font-mono text-[10px] text-mist">cookie {status.cookieHint}</p>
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
            // Prefill form with current label when opening.
            setEmail(status.email || "");
          }}
          className="inline-flex min-h-9 items-center gap-1 rounded-full border border-ink/10 bg-white px-3 text-[12px] font-medium text-ink outline-none hover:border-ink/25 focus-visible:ring-2 focus-visible:ring-leaf-500"
        >
          {status.connected ? "Change account" : "Connect"}
          <ChevronDown className={cn("size-3.5 transition-transform", open && "rotate-180")} />
        </button>
      </div>

      {open && (
        <div className="space-y-3 border-t border-ink/6 bg-paper/40 px-5 py-4">
          <p className="text-[12px] leading-relaxed text-ink-soft">
            Update the <strong className="font-medium text-ink">email label</strong> anytime.
            Paste a new <code className="text-ink">li_at</code> only when switching accounts or
            refreshing the session. After a cookie change, restart{" "}
            <code className="text-ink-soft">voyagerwatcher</code>.
          </p>
          <div>
            <label className="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-mist">
              LinkedIn email
            </label>
            <input
              type="email"
              autoComplete="off"
              placeholder="you@company.com"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              className="w-full rounded-xl border border-ink/10 bg-white px-3 py-2 text-[13px] text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
            />
          </div>
          <div>
            <label className="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-mist">
              li_at cookie {status.connected ? "(optional if only changing email)" : "(required)"}
            </label>
            <input
              type="password"
              autoComplete="off"
              placeholder={status.connected ? "Leave blank to keep current cookie" : "AQED…"}
              value={liAt}
              onChange={(e) => setLiAt(e.target.value)}
              className="w-full rounded-xl border border-ink/10 bg-white px-3 py-2 font-mono text-[12px] text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
            />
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
              onClick={save}
              className="inline-flex min-h-9 items-center rounded-full bg-leaf-600 px-4 text-[12px] font-semibold text-white outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 disabled:opacity-50"
            >
              {pending ? "Saving…" : status.connected ? "Save changes" : "Connect LinkedIn"}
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
