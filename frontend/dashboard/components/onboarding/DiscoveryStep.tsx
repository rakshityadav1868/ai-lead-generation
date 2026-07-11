"use client";

// Step 6 — Discovery. Runs in two passes:
//   1. A fast PREVIEW (kicked off on the LinkedIn step) surfaces a few real,
//      fully qualified leads so the user can eyeball the agent's output.
//   2. On "Run full discovery" the whole plan executes; the top leads are shown
//      with accept/reject, then the agent launches from here.

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Check, X, Rocket, Sparkles } from "lucide-react";
import {
  completeOnboarding,
  finishDiscoveryStep,
  getDiscoveryReview,
  setCompanyDecision,
  startAgentLaunch,
  startFullDiscovery,
  startPreviewDiscovery,
  goBackToPlan,
  type DiscoveryReview,
  type JobView,
} from "@/lib/onboarding/actions";
import { JobProgress } from "./JobProgress";
import { cn } from "@/lib/cn";
import { ErrorNote, NextButton, StepCard, StepHeading } from "./primitives";

type Phase = "preview-running" | "preview-review" | "full-running" | "results";

export function DiscoveryStep({
  phase: initialPhase,
  resumeJob,
  initialReview,
  jobFailed,
  campaignName,
}: {
  phase: Phase;
  resumeJob: JobView | null;
  initialReview: DiscoveryReview | null;
  jobFailed: string;
  campaignName: string;
}) {
  const router = useRouter();
  const [phase, setPhase] = useState<Phase>(initialPhase);
  const [review, setReview] = useState<DiscoveryReview | null>(initialReview);
  const [jobId, setJobId] = useState<string | null>(resumeJob?.id ?? null);
  const [launchJobId, setLaunchJobId] = useState<string | null>(null);
  const [agentName] = useState(`${campaignName} Agent`);
  const [error, setError] = useState(jobFailed);
  const [pending, startTransition] = useTransition();
  
  const handleBackToPlan = () => {
    startTransition(async () => {
      await goBackToPlan();
      router.push("/onboarding/plan");
    });
  };

  const loadReview = (next: Phase) =>
    startTransition(async () => {
      const r = await getDiscoveryReview(4);
      setReview(r);
      setJobId(null);
      setPhase(next);
    });

  // ── Retry the preview after a failure ───────────────────────────────────────
  const retryPreview = () => {
    setError("");
    startTransition(async () => {
      const res = await startPreviewDiscovery();
      if (res.error || !res.job_id) {
        setError(res.error ?? "Could not start discovery.");
        return;
      }
      setJobId(res.job_id);
      setReview(null);
      setPhase("preview-running");
    });
  };

  // ── Preview → full ─────────────────────────────────────────────────────────
  const runFull = () => {
    setError("");
    startTransition(async () => {
      const res = await startFullDiscovery();
      if (res.error || !res.job_id) {
        setError(res.error ?? "Could not start discovery.");
        return;
      }
      setJobId(res.job_id);
      setPhase("full-running");
    });
  };

  // ── Accept / reject (final results only) ─────────────────────────────────────
  const decide = (companyId: string, accept: boolean) => {
    setReview((r) =>
      r
        ? {
            ...r,
            opportunities: r.opportunities.map((o) =>
              o.company_id === companyId
                ? { ...o, status: accept ? "qualified" : "not_a_fit" }
                : o
            ),
          }
        : r
    );
    startTransition(async () => {
      await setCompanyDecision(companyId, accept);
    });
  };

  // ── Launch ───────────────────────────────────────────────────────────────────
  const launch = () => {
    setError("");
    startTransition(async () => {
      await finishDiscoveryStep();
      const res = await startAgentLaunch(agentName);
      if (res.error || !res.job_id) {
        setError(res.error ?? "Could not launch the agent.");
        return;
      }
      // Mark onboarding complete and jump straight to the dashboard.
      // The agent job continues running in the background — the dashboard
      // shows a live floating widget with real-time progress.
      await completeOnboarding();
      router.push(`/dashboard?agent_job=${res.job_id}`);
    });
  };

  // onLaunched is no longer used (redirect happens inside launch()) but kept
  // as a safety fallback in case JobProgress fires it.
  const onLaunched = () => router.push("/dashboard");

  const hasResults =
    review && (review.summary.companies > 0 || review.opportunities.length > 0);

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 6 of 7"
        title={
          phase === "results" || phase === "full-running" ? (
            <>
              Your agent is <em className="serif-accent">out hunting</em>
            </>
          ) : (
            <>
              A <em className="serif-accent">first look</em> at your leads
            </>
          )
        }
        lede={
          phase === "results" || phase === "full-running"
            ? "The full plan is running. Companies, decision makers and qualification scores land in your database as they're found."
            : "We ran your top searches to surface a few real, fully qualified leads. Like what you see? Run the full discovery."
        }
      />

      {/* ── Launching (inline) ─────────────────────────────────────────────── */}
      {launchJobId ? (
        <JobProgress
          jobId={launchJobId}
          title="Preparing your AI agent…"
          onDone={onLaunched}
          onRetry={() => setLaunchJobId(null)}
        />
      ) : null}

      {/* ── Preview / full running ─────────────────────────────────────────── */}
      {!launchJobId && (phase === "preview-running" || phase === "full-running") && jobId ? (
        <JobProgress
          jobId={jobId}
          title={
            phase === "preview-running"
              ? "Finding a few leads to preview…"
              : "Discovering leads…"
          }
          initial={jobId === resumeJob?.id ? resumeJob : null}
          onDone={() => loadReview(phase === "preview-running" ? "preview-review" : "results")}
          onRetry={() => router.push("/onboarding/plan")}
        />
      ) : null}

      {/* ── Preview review ─────────────────────────────────────────────────── */}
      {!launchJobId && phase === "preview-review" ? (
        hasResults && review ? (
          <div className="space-y-5">
            <div className="flex items-center gap-2 rounded-2xl border border-leaf-200 bg-leaf-50 px-5 py-4 text-[13.5px] text-leaf-900">
              <Sparkles className="size-4 shrink-0 text-leaf-600" aria-hidden />
              <p>
                A quick sample from your top searches — {review.opportunities.length}{" "}
                qualified {review.opportunities.length === 1 ? "lead" : "leads"} with
                their best contact. Run the full discovery to find everyone.
              </p>
            </div>

            <LeadList opportunities={review.opportunities} />

            <div className="flex justify-end">
              <NextButton
                label="Launch agent"
                pending={pending}
                onClick={runFull}
              />
            </div>
          </div>
        ) : (
          <StepCard className="space-y-4">
            <ErrorNote
              message={
                error ||
                "No preview leads yet. Approve your search plan and connect LinkedIn to start."
              }
            />
            <div className="flex flex-wrap gap-3">
              <NextButton
                label="Try discovery again"
                pending={pending}
                onClick={retryPreview}
              />
              <button
                type="button"
                onClick={handleBackToPlan}
                className="inline-flex h-11 items-center rounded-xl px-4 text-[13.5px] font-medium text-mist outline-none hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
              >
                Back to the plan
              </button>
            </div>
          </StepCard>
        )
      ) : null}

      {/* ── Final results + launch ─────────────────────────────────────────── */}
      {!launchJobId && phase === "results" ? (
        hasResults && review ? (
          <div className="space-y-5">
            <div className="grid grid-cols-2 gap-4 sm:grid-cols-4">
              {[
                { label: "Companies found", value: review.summary.companies },
                { label: "People found", value: review.summary.people },
                { label: "Qualified leads", value: review.summary.qualified },
                { label: "Hot leads", value: review.summary.hot_leads },
              ].map((stat) => (
                <StepCard key={stat.label} className="p-4 sm:p-5">
                  <p className="font-display text-[28px] font-medium tracking-[-0.02em] text-ink tabular-nums">
                    {stat.value}
                  </p>
                  <p className="mt-0.5 text-[12.5px] text-mist">{stat.label}</p>
                </StepCard>
              ))}
            </div>

            <StepCard className="p-0 sm:p-0">
              <p className="border-b border-ink/8 px-5 py-4 text-[13px] font-medium text-ink">
                Your top {review.opportunities.length} leads{" "}
                <span className="font-normal text-mist">
                  — reject anything that isn&rsquo;t a fit
                </span>
              </p>
              <LeadList
                opportunities={review.opportunities}
                onDecide={decide}
              />
            </StepCard>

            <ErrorNote message={error} />
            <div className="flex justify-end">
              <button
                type="button"
                onClick={launch}
                disabled={pending}
                className="group inline-flex h-12 items-center justify-center gap-2.5 rounded-xl bg-leaf-700 px-7 text-[15px] font-medium text-white transition-colors outline-none hover:bg-leaf-600 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2 disabled:opacity-60"
              >
                <Rocket className="size-4.5" aria-hidden />
                Launch agent
              </button>
            </div>
          </div>
        ) : (
          <StepCard className="space-y-4">
            <ErrorNote
              message={error || "No discovery results yet."}
            />
            <NextButton
              label="Back to the plan"
              onClick={handleBackToPlan}
            />
          </StepCard>
        )
      ) : null}
    </div>
  );
}

// Shared lead renderer. With onDecide it shows accept/reject controls; without,
// it's the read-only preview.
function LeadList({
  opportunities,
  onDecide,
}: {
  opportunities: DiscoveryReview["opportunities"];
  onDecide?: (companyId: string, accept: boolean) => void;
}) {
  return (
    <ul className={cn(onDecide ? "divide-y divide-ink/6" : "space-y-3")}>
      {opportunities.map((opp) => {
        const rejected = opp.status === "not_a_fit";
        return (
          <li
            key={opp.company_id}
            className={cn(
              "flex items-start gap-4 transition-opacity",
              onDecide ? "px-5 py-4" : "rounded-2xl border border-ink/8 bg-white px-5 py-4",
              rejected && "opacity-45"
            )}
          >
            <div className="min-w-0 flex-1">
              <div className="flex flex-wrap items-center gap-2">
                <p className="text-[15px] font-semibold text-ink">
                  {opp.best_contact || opp.name}
                </p>
                <span
                  className={cn(
                    "rounded-md border px-1.5 py-0.5 text-[11px] font-medium",
                    opp.decision.toUpperCase() === "HOT_LEAD"
                      ? "border-amber-100 bg-amber-50 text-amber-600"
                      : "border-leaf-200 bg-leaf-50 text-leaf-700"
                  )}
                >
                  {opp.decision.toUpperCase() === "HOT_LEAD" ? "Hot lead" : "Qualified"}
                </span>
                {opp.overall_score !== null ? (
                  <span className="text-[12px] text-mist tabular-nums">
                    {opp.overall_score}/100
                  </span>
                ) : null}
              </div>
              {opp.best_contact ? (
                <p className="mt-0.5 text-[13px] font-medium text-ink-soft">
                  {[opp.best_contact_title, opp.name].filter(Boolean).join(" · ")}
                </p>
              ) : null}
              <p className="mt-0.5 text-[12.5px] text-mist">
                {[opp.industry, opp.employee_count].filter(Boolean).join(" · ")}
              </p>
              {opp.reasoning ? (
                <p className="mt-1.5 line-clamp-2 text-[13px] leading-relaxed text-ink-soft">
                  {opp.reasoning}
                </p>
              ) : null}
            </div>
            {onDecide ? (
              <div className="flex shrink-0 gap-1.5">
                <button
                  type="button"
                  onClick={() => onDecide(opp.company_id, true)}
                  aria-label={`Accept ${opp.name}`}
                  aria-pressed={!rejected}
                  className={cn(
                    "flex size-8 items-center justify-center rounded-lg border outline-none focus-visible:ring-2 focus-visible:ring-leaf-500",
                    !rejected
                      ? "border-leaf-600 bg-leaf-600 text-white"
                      : "border-ink/10 text-mist hover:text-leaf-700"
                  )}
                >
                  <Check className="size-4" aria-hidden />
                </button>
                <button
                  type="button"
                  onClick={() => onDecide(opp.company_id, false)}
                  aria-label={`Reject ${opp.name}`}
                  aria-pressed={rejected}
                  className={cn(
                    "flex size-8 items-center justify-center rounded-lg border outline-none focus-visible:ring-2 focus-visible:ring-leaf-500",
                    rejected
                      ? "border-ink bg-ink text-white"
                      : "border-ink/10 text-mist hover:text-ink"
                  )}
                >
                  <X className="size-4" aria-hidden />
                </button>
              </div>
            ) : null}
          </li>
        );
      })}
    </ul>
  );
}
