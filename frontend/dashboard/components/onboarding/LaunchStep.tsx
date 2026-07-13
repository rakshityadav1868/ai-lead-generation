"use client";

// Step 6 — Agent launch. Creates the agent, prepares the outreach queue and
// generates first drafts on the backend, then hands over to the dashboard.

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Rocket } from "lucide-react";
import {
  completeOnboarding,
  startAgentLaunch,
  type JobView,
} from "@/lib/onboarding/actions";
import { JobProgress } from "./JobProgress";
import {
  ErrorNote,
  FieldLabel,
  StepCard,
  StepHeading,
  TextField,
} from "./primitives";

export function LaunchStep({
  campaignName,
  summary,
  resumeJob,
}: {
  campaignName: string;
  summary: { companies: number; people: number; qualified: number; hot_leads: number } | null;
  resumeJob: JobView | null;
}) {
  const router = useRouter();
  const [agentName, setAgentName] = useState(`${campaignName} Agent`);
  const [jobId, setJobId] = useState<string | null>(resumeJob?.id ?? null);
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();

  const launch = () => {
    setError("");
    startTransition(async () => {
      const res = await startAgentLaunch(agentName);
      if (res.error || !res.job_id) {
        setError(res.error ?? "Could not start the launch.");
        return;
      }
      setJobId(res.job_id);
    });
  };

  const onLaunched = () => {
    startTransition(async () => {
      await completeOnboarding();
      // Agent list is the live signal surface post-launch.
      router.push("/agents");
    });
  };

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 6 of 6"
        title={
          <>
            Ready for <em className="serif-accent">liftoff</em>
          </>
        }
        lede="Launch registers intent-signal watch jobs and starts your agent. Leads appear live on the Agent page as the Watcher finds ICP matches — no mid-wizard preview."
      />

      {jobId ? (
        <JobProgress
          jobId={jobId}
          title="Preparing your AI agent…"
          initial={resumeJob}
          onDone={onLaunched}
          onRetry={() => setJobId(null)}
        />
      ) : (
        <div className="space-y-5">
          {summary ? (
            <StepCard>
              <p className="text-[13px] font-medium text-ink">
                What your agent starts with
              </p>
              <dl className="mt-3 grid grid-cols-2 gap-x-6 gap-y-2 sm:grid-cols-4">
                {[
                  { label: "Companies", value: summary.companies },
                  { label: "People", value: summary.people },
                  { label: "Qualified", value: summary.qualified },
                  { label: "Hot leads", value: summary.hot_leads },
                ].map((s) => (
                  <div key={s.label}>
                    <dt className="text-[12px] text-mist">{s.label}</dt>
                    <dd className="font-display text-[22px] font-medium text-ink tabular-nums">
                      {s.value}
                    </dd>
                  </div>
                ))}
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
              <li>· Registers Watcher jobs (competitors, pain keywords, hiring)</li>
              <li>· Creates your agent and opens the live signal feed</li>
              <li>· Shows ICP-matched leads as they arrive — nothing sends without approval</li>
            </ul>
            <ErrorNote message={error} />
            <div className="flex justify-end">
              <button
                type="button"
                onClick={launch}
                disabled={pending || !agentName.trim()}
                className="group inline-flex h-12 items-center justify-center gap-2.5 rounded-xl bg-leaf-700 px-7 text-[15px] font-medium text-white transition-colors outline-none hover:bg-leaf-600 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2 disabled:opacity-60"
              >
                <Rocket className="size-4.5" aria-hidden />
                Launch my agent
              </button>
            </div>
          </StepCard>
        </div>
      )}
    </div>
  );
}
