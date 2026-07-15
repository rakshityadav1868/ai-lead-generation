"use client";

// Change / reconnect the workspace LinkedIn account (email + optional li_at).
// Used on Settings and Agent → Settings. Updates onboarding_states so
// voyagerwatcher + outreach use this session (cookie hot-reloads ~2 min).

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
  // After a successful save, ignore stale parent `initial` until server catches up.
  const localOverrideRef = useRef(false);
  // While the editor is open, never clobber in-progress typing from parent props.
  const editingRef = useRef(false);

  const applyStatus = (s: LinkedInSenderStatus) => {
    setStatus(s);
    // Only sync the form email when not mid-edit (opening panel sets it explicitly).
    if (!editingRef.current) {
      setEmail(s.email || "");
    }
  };

  useEffect(() => {
    // Never overwrite the open editor with a parent re-render (Agent form, refresh, etc.).
    if (editingRef.current || open) return;

    if (localOverrideRef.current) {
      // Parent still has old email — keep what we saved until RSC props match.
      if (
        initial &&
        initial.email === status.email &&
        initial.connected === status.connected
      ) {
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
        if (!cancelled && !editingRef.current) applyStatus(s);
      } catch {
        /* ignore */
      }
    })();
    return () => {
      cancelled = true;
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- sync only when server snapshot changes
  }, [initial?.email, initial?.connected, initial?.cookieHint, open]);

  const save = () => {
    setError("");
    setOkMsg("");
    const nextEmail = email.trim();
    const nextCookie = liAt.trim();
    startTransition(async () => {
      const res = await updateLinkedInAccount({
        email: nextEmail,
        liAt: nextCookie || undefined,
      });
      if (!res.ok) {
        setError(res.error || "Could not update LinkedIn account.");
        return;
      }
      // Server RETURNING is source of truth — do not re-apply stale parent props.
      const saved: LinkedInSenderStatus = {
        connected: !!res.connected,
        email: (res.email || nextEmail).trim(),
        cookieHint:
          res.cookieHint ||
          (nextCookie ? "•••• updated" : status.cookieHint || "•••• saved"),
      };
      localOverrideRef.current = true;
      editingRef.current = false;
      setStatus(saved);
      setEmail(saved.email);
      setLiAt("");
      setOkMsg(
        nextCookie
          ? "LinkedIn account updated. Discovery picks up the new cookie within ~2 minutes (hot-reload) — no restart required."
          : "Email label updated.",
      );
      setOpen(false);
      // Refresh RSC tree so agent.settings.linkedinAccount catches up.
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
      editingRef.current = false;
      setStatus({ connected: false, email: "", cookieHint: "" });
      setEmail("");
      setLiAt("");
      setOkMsg("LinkedIn disconnected.");
      setOpen(false);
      router.refresh();
    });
  };

  const displayEmail =
    status.email || (status.connected ? "Connected (no email label)" : "Not connected");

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
            setOpen((v) => {
              const next = !v;
              editingRef.current = next;
              if (next) {
                // Prefill form with current label when opening.
                setEmail(status.email || "");
                setLiAt("");
              }
              return next;
            });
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
          // Isolate from parent <form> (Agent Settings) so Enter does not submit agent prefs.
          onKeyDown={(e) => {
            if (e.key === "Enter") {
              e.preventDefault();
              e.stopPropagation();
            }
          }}
        >
          <p className="text-[12px] leading-relaxed text-ink-soft">
            Preferred model: keep <code className="text-ink">li_at</code> on{" "}
            <strong className="font-medium text-ink">your machine</strong> and run{" "}
            <code className="text-ink">go run ./cmd/localagent</code> — our server never needs your
            cookie (see <code className="text-ink">docs/local-agent-arc.md</code>). Email below is
            only a label. Optional paste here is legacy; avoid if you use the local agent.
          </p>
          <div>
            <label className="mb-1 block text-[11px] font-semibold uppercase tracking-wide text-mist">
              LinkedIn email
            </label>
            <input
              type="email"
              name="linkedin-sender-email"
              autoComplete="off"
              data-1p-ignore
              data-lpignore="true"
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
              name="linkedin-sender-li-at"
              autoComplete="new-password"
              data-1p-ignore
              data-lpignore="true"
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
