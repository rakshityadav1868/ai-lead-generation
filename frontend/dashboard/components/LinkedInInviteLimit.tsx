"use client";

// Weekly LinkedIn invitation cap control. The value can only be lowered — the
// server action (and DB CHECK) reject anything above 150, the point past which
// LinkedIn starts flagging accounts. Shows how much of the rolling-7-day budget
// is already spent.

import { useState, useTransition } from "react";
import { saveLinkedInInviteLimit } from "@/lib/onboarding/actions";
import { MAX_WEEKLY_INVITES } from "@/lib/onboarding/constants";

export function LinkedInInviteLimit({
  initialLimit,
  usedThisWeek,
}: {
  initialLimit: number;
  usedThisWeek: number;
}) {
  const [value, setValue] = useState(String(initialLimit));
  const [saved, setSaved] = useState(initialLimit);
  const [error, setError] = useState("");
  const [ok, setOk] = useState(false);
  const [pending, startTransition] = useTransition();

  const save = () => {
    setError("");
    setOk(false);
    const n = Number(value);
    if (!Number.isInteger(n)) {
      setError("Enter a whole number.");
      return;
    }
    if (n > MAX_WEEKLY_INVITES) {
      setError(`LinkedIn caps safe sending at ${MAX_WEEKLY_INVITES} per week.`);
      return;
    }
    startTransition(async () => {
      const res = await saveLinkedInInviteLimit(n);
      if (!res.ok) {
        setError(res.error ?? "Could not save.");
        return;
      }
      setSaved(n);
      setOk(true);
    });
  };

  return (
    <div className="grid gap-1.5 px-5 py-4 sm:grid-cols-[180px_1fr] sm:items-start sm:gap-4">
      <label htmlFor="li-invite-limit" className="pt-2 text-[13px] font-medium text-ink-soft">
        Max invitations / week
      </label>
      <div className="space-y-2">
        <div className="flex items-center gap-3">
          <input
            id="li-invite-limit"
            type="number"
            min={1}
            max={MAX_WEEKLY_INVITES}
            value={value}
            onChange={(e) => {
              setValue(e.target.value);
              setOk(false);
              setError("");
            }}
            className="h-11 w-28 rounded-xl border border-ink/10 bg-cream/60 px-3.5 text-[13px] text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
          />
          <button
            type="button"
            onClick={save}
            disabled={pending || value === String(saved)}
            className="inline-flex h-11 items-center rounded-full bg-leaf-600 px-5 text-[13px] font-medium text-white transition-colors outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2 disabled:opacity-50"
          >
            {pending ? "Saving…" : "Save"}
          </button>
        </div>
        <p className="text-[12px] text-mist">
          <span className="tabular-nums">{usedThisWeek}</span> of{" "}
          <span className="tabular-nums">{saved}</span> used in the last 7 days. LinkedIn
          bans accounts that exceed ~{MAX_WEEKLY_INVITES}/week, so this can&rsquo;t be set higher.
        </p>
        {error ? <p className="text-[12px] font-medium text-red-600">{error}</p> : null}
        {ok ? <p className="text-[12px] font-medium text-leaf-700">Saved.</p> : null}
      </div>
    </div>
  );
}
