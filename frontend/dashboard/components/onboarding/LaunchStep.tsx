"use client";

// Step 4 - Agent launch. Starts discovery in the background and goes straight
// to the agent workspace (no progress checklist on this page).

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Rocket, Loader2 } from "lucide-react";
import { completeOnboarding, startAgentLaunch } from "@/lib/onboarding/actions";
import {
  ErrorNote,
  FieldLabel,
  StepCard,
  StepHeading,
  TextField,
} from "./primitives";

export function LaunchStep({
  campaignName,
  icpSummary,
}: {
  campaignName: string;
  /** Snapshot of hardened ICP so the user sees what discovery will use. */
  icpSummary?: {
    job_titles: string[];
    industries: string[];
    regions: string[];
    company_sizes: string[];
    employee_min?: number;
    employee_max?: number;
    job_change_max_days?: number;
    buying_signals: string[];
  } | null;
}) {
  const router = useRouter();
  const [agentName, setAgentName] = useState(`${campaignName} Agent`);
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();

  const launch = () => {
    setError("");
    startTransition(async () => {
      const res = await startAgentLaunch(agentName);
      if (res.error) {
        setError(res.error);
        return;
      }
      await completeOnboarding();
      // Discovery continues in the background; land on the agent immediately.
      if (res.agentId) {
        router.push(`/agents/${res.agentId}`);
      } else {
        router.push("/agents");
      }
      router.refresh();
    });
  };

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 4 of 4"
        title={
          <>
            Ready for <em className="serif-accent">liftoff</em>
          </>
        }
        lede="No LinkedIn cookie needed. Launch starts discovery in the background and opens your agent right away. Nothing sends without your approval."
      />

      <div className="space-y-5">
        {icpSummary ? (
          <StepCard>
            <p className="text-[13px] font-medium text-ink">
              ICP discovery will use (optimized)
            </p>
            <dl className="mt-3 space-y-2 text-[13px] text-ink-soft">
              <div>
                <span className="font-medium text-ink">Titles: </span>
                {(icpSummary.job_titles ?? []).slice(0, 4).join(", ") || "-"}
              </div>
              <div>
                <span className="font-medium text-ink">Industries: </span>
                {(icpSummary.industries ?? []).slice(0, 3).join(", ") || "-"}
              </div>
              <div>
                <span className="font-medium text-ink">Regions: </span>
                {(icpSummary.regions ?? []).slice(0, 2).join(", ") || "-"}
              </div>
              <div>
                <span className="font-medium text-ink">Size: </span>
                {(icpSummary.company_sizes ?? []).join(", ") || "-"}
                {icpSummary.employee_min || icpSummary.employee_max
                  ? ` · ${icpSummary.employee_min ?? "?"}-${icpSummary.employee_max ?? "?"} employees`
                  : ""}
              </div>
              <div>
                <span className="font-medium text-ink">Discovery: </span>
                People search (no LinkedIn crawler)
              </div>
              <div>
                <span className="font-medium text-ink">LinkedIn: </span>
                Invites + messages only (connect later in Agent Settings)
              </div>
            </dl>
          </StepCard>
        ) : null}

        <StepCard className="space-y-5">
          <div>
            <FieldLabel htmlFor="agent-name">Agent name</FieldLabel>
            <TextField
              id="agent-name"
              value={agentName}
              onChange={(e) => setAgentName(e.target.value)}
            />
          </div>
          <ul className="space-y-1.5 text-[13.5px] text-ink-soft">
            <li>
              · <strong className="font-medium text-ink">Discovery</strong> runs
              in the background after launch
            </li>
            <li>· Contacts store LinkedIn profile URLs</li>
            <li>· Up to ~50 leads per discovery run</li>
            <li>· Nothing sends without your approval</li>
          </ul>
          <ErrorNote message={error} />
          <div className="flex justify-end">
            <button
              type="button"
              onClick={launch}
              disabled={pending || !agentName.trim()}
              className="group inline-flex h-12 items-center justify-center gap-2.5 rounded-xl bg-leaf-700 px-7 text-[15px] font-medium text-white transition-colors outline-none hover:bg-leaf-600 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2 disabled:opacity-60"
            >
              {pending ? (
                <Loader2 className="size-4.5 animate-spin" aria-hidden />
              ) : (
                <Rocket className="size-4.5" aria-hidden />
              )}
              {pending ? "Launching…" : "Launch my agent"}
            </button>
          </div>
        </StepCard>
      </div>
    </div>
  );
}
