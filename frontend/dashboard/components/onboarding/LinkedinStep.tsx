"use client";

// Step 5 — connect exactly one LinkedIn account (user session cookie).
// Owner backup accounts live in server .env only and never appear here.
// Advances to launch; does NOT start a discovery preview job.

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { connectLinkedInAccount } from "@/lib/onboarding/actions";
import {
  ErrorNote,
  FieldLabel,
  NextButton,
  StepCard,
  StepHeading,
  TextField,
} from "./primitives";
import { Link2, Shield } from "lucide-react";

export function LinkedinStep({ initialConnected }: { initialConnected?: boolean }) {
  const router = useRouter();
  const [error, setError] = useState("");
  const [liAt, setLiAt] = useState("");
  const [email, setEmail] = useState("");
  const [pending, startTransition] = useTransition();

  const start = () => {
    setError("");
    startTransition(async () => {
      const res = await connectLinkedInAccount({
        liAt: liAt.trim(),
        email: email.trim(),
      });
      if (res.error) {
        setError(res.error);
        return;
      }
      router.push("/onboarding/launch");
    });
  };

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 5 of 6"
        title={
          <>
            Connect <em className="serif-accent text-leaf-700">one</em> LinkedIn
            account
          </>
        }
        lede="Your account joins a small paced worker pool (with our private backups) that watches intent signals 24/7. We never ask for more than one of yours."
      />

      <StepCard className="space-y-5">
        <div className="flex items-start gap-3 border-b border-ink/5 pb-5">
          <div className="mt-0.5 flex size-10 shrink-0 items-center justify-center rounded-xl bg-leaf-500/10 text-leaf-700">
            <Link2 className="size-5" />
          </div>
          <div className="flex-1 space-y-3">
            <p className="text-[14px] font-semibold text-ink">Session cookie (li_at)</p>
            <p className="text-[13px] leading-relaxed text-ink-soft">
              From a browser where you are logged into LinkedIn: DevTools →
              Application → Cookies → copy the <code className="text-ink">li_at</code>{" "}
              value. This is the only account you connect.
            </p>
            <div>
              <FieldLabel>li_at cookie</FieldLabel>
              <TextField
                type="password"
                autoComplete="off"
                placeholder={initialConnected ? "•••• already saved — paste to replace" : "AQED…"}
                value={liAt}
                onChange={(e) => setLiAt(e.target.value)}
              />
            </div>
            <div>
              <FieldLabel>LinkedIn email (label only)</FieldLabel>
              <TextField
                type="email"
                placeholder="you@company.com"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
              />
            </div>
          </div>
        </div>

        <div className="flex items-start gap-3">
          <div className="mt-0.5 flex size-10 shrink-0 items-center justify-center rounded-xl bg-leaf-500/10 text-leaf-700">
            <Shield className="size-5" />
          </div>
          <div>
            <p className="text-[14px] font-semibold text-ink">Safety-first pacing</p>
            <p className="mt-1 text-[13px] leading-relaxed text-ink-soft">
              Each account is hard-capped (~80–100 reads/day, 8–15s gaps, burst
              limits). On any 429 or login challenge that account is pulled from
              rotation for the day.
            </p>
          </div>
        </div>
      </StepCard>

      <ErrorNote message={error} />

      <div className="flex items-center justify-between pt-2">
        <button
          type="button"
          onClick={() => router.push("/onboarding/plan")}
          className="text-[13px] font-medium text-mist outline-none hover:text-ink"
        >
          Back
        </button>
        <NextButton
          label={initialConnected && !liAt ? "Continue with saved account" : "Save & continue to launch"}
          pending={pending}
          onClick={start}
        />
      </div>
    </div>
  );
}
