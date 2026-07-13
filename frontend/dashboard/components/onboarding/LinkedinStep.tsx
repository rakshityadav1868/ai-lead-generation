"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { enableOutreachAndPreview } from "@/lib/onboarding/actions";
import { ErrorNote, NextButton, StepCard, StepHeading } from "./primitives";
import { Radar, Send } from "lucide-react";

export function LinkedinStep() {
  const router = useRouter();
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();

  const start = () => {
    setError("");
    startTransition(async () => {
      const res = await enableOutreachAndPreview();
      if (res.error) {
        setError(res.error);
        return;
      }
      router.push("/onboarding/discovery");
    });
  };

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 5 of 7"
        title={
          <>
            Sourcing &amp; <em className="serif-accent text-leaf-700">outreach</em>
          </>
        }
        lede="Leads are sourced from real-time buying signals via data APIs — no LinkedIn login required. Outreach is sent as paced connection invites."
      />

      <StepCard className="space-y-5">
        <div className="flex items-start gap-3 border-b border-ink/5 pb-5">
          <div className="mt-0.5 flex size-10 shrink-0 items-center justify-center rounded-xl bg-leaf-500/10 text-leaf-700">
            <Radar className="size-5" />
          </div>
          <div>
            <p className="text-[14px] font-semibold text-ink">
              How we find leads
            </p>
            <p className="mt-1 text-[13px] leading-relaxed text-ink-soft">
              We watch five real-time intent signals — competitor post
              engagement, job changes, funding, hiring, and public pain posts —
              and surface people who match your ICP right now. Sourcing runs
              against data-provider APIs, so no LinkedIn account is used to
              discover leads.
            </p>
          </div>
        </div>

        <div className="flex items-start gap-3">
          <div className="mt-0.5 flex size-10 shrink-0 items-center justify-center rounded-xl bg-leaf-500/10 text-leaf-700">
            <Send className="size-5" />
          </div>
          <div>
            <p className="text-[14px] font-semibold text-ink">
              How outreach is sent
            </p>
            <p className="mt-1 text-[13px] leading-relaxed text-ink-soft">
              Connection invites go out at a deliberately slow, capped pace to
              stay within LinkedIn&apos;s limits. You approve which contacts to
              reach before anything is sent.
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
          disabled={pending}
        >
          Back to plan
        </button>
        <NextButton
          label="Start finding leads"
          pending={pending}
          onClick={start}
        />
      </div>
    </div>
  );
}
