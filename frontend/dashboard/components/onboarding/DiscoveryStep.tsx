"use client";

// Step 6 - Discovery. Runs in two passes:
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
      router.push("/onboarding/launch");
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
      // 1. Kick off the full discovery run in the background (we do not await its completion on screen!)
      const discRes = await startFullDiscovery();
      if (discRes.error || !discRes.job_id) {
        setError(discRes.error ?? "Could not start full discovery in background.");
        return;
      }

      await finishDiscoveryStep();
      const res = await startAgentLaunch(agentName);
      if (res.error) {
        setError(res.error);
        return;
      }
      // Mark onboarding complete and jump straight to the dashboard.
      // The discovery job continues running in the background - the dashboard
      // shows a live floating widget with real-time progress.
      await completeOnboarding();
      router.push(`/dashboard?agent_job=${discRes.job_id}`);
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
          onRetry={() => router.push("/onboarding/icp")}
        />
      ) : null}

      {/* ── Preview review ─────────────────────────────────────────────────── */}
      {!launchJobId && phase === "preview-review" ? (
        hasResults && review ? (
          <div className="space-y-5">
            <div className="flex items-center gap-2 rounded-2xl border border-leaf-200 bg-leaf-50 px-5 py-4 text-[13.5px] text-leaf-900">
              <Sparkles className="size-4 shrink-0 text-leaf-600" aria-hidden />
              <p>
                A quick sample from your top searches - {review.opportunities.length}{" "}
                qualified {review.opportunities.length === 1 ? "lead" : "leads"} with
                their best contact. Launch the agent to run the full discovery and start outreach.
              </p>
            </div>

            <LeadList opportunities={review.opportunities} />

            <div className="flex justify-end">
              <NextButton
                label="Launch agent"
                pending={pending}
                onClick={launch}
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
                  - reject anything that isn&rsquo;t a fit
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
import { Briefcase, MapPin, Linkedin } from "lucide-react";

function FireScore({ confidence }: { confidence: number }) {
  const filled = confidence >= 80 ? 3 : confidence >= 55 ? 2 : 1;
  return (
    <span className="inline-flex items-center gap-0.5" aria-label={`Priority: ${filled} of 3`}>
      {[1, 2, 3].map((i) => (
        <span
          key={i}
          className={cn(
            "text-[15px] leading-none select-none",
            i <= filled ? "opacity-100" : "opacity-20"
          )}
        >
          🔥
        </span>
      ))}
    </span>
  );
}

function LeadList({
  opportunities,
  onDecide,
}: {
  opportunities: DiscoveryReview["opportunities"];
  onDecide?: (companyId: string, accept: boolean) => void;
}) {
  return (
    <div className="overflow-x-auto rounded-2xl border border-ink/8 bg-white">
      <table className="w-full min-w-[900px] border-collapse text-[13px]">
        <thead>
          <tr className="border-b border-ink/8">
            {["CONTACT", "SIGNAL", "SCORE", "EMAIL", "OUTREACH STEP", "SOURCE", ""].map(
              (h) => (
                <th
                  key={h}
                  className="px-4 py-3 text-left text-[11px] font-semibold tracking-[0.08em] text-mist first:pl-5 last:pr-4"
                >
                  {h}
                </th>
              )
            )}
          </tr>
        </thead>
        <tbody className="divide-y divide-ink/6">
          {opportunities.map((opp) => {
            const rejected = opp.status === "not_a_fit";
            const initials = (opp.best_contact || opp.name)
              .split(" ")
              .map((n) => n[0])
              .join("")
              .toUpperCase()
              .slice(0, 2);

            const score = opp.overall_score ?? 85;

            // Generate clean URL if not starts with http
            const rawLinkedin = opp.best_contact_linkedin ?? "";
            const linkedinUrl = rawLinkedin.startsWith("http")
              ? rawLinkedin
              : rawLinkedin
              ? `https://www.linkedin.com/in/${rawLinkedin.replace(/^.*\/in\//, "")}`
              : "";

            return (
              <tr
                key={opp.company_id}
                className={cn(
                  "group hover:bg-paper/60 transition-colors",
                  rejected && "opacity-45 bg-ink/5"
                )}
              >
                {/* CONTACT */}
                <td className="px-4 py-3 pl-5">
                  <div className="flex items-center gap-3 min-w-[180px] max-w-[220px]">
                    <span className="flex size-9 shrink-0 items-center justify-center rounded-full text-[12px] font-semibold bg-leaf-100 text-leaf-700">
                      {initials}
                    </span>
                    <div className="min-w-0">
                      <div className="flex items-center gap-1.5">
                        <p className="truncate font-semibold text-ink leading-tight">
                          {opp.best_contact || "Unnamed Contact"}
                        </p>
                        {linkedinUrl ? (
                          <a
                            href={linkedinUrl}
                            target="_blank"
                            rel="noopener noreferrer"
                            aria-label={`${opp.best_contact} on LinkedIn`}
                            className="shrink-0 text-[#0077B5] hover:opacity-75"
                          >
                            <Linkedin className="size-3.5" fill="currentColor" strokeWidth={0} />
                          </a>
                        ) : null}
                      </div>
                      <p className="truncate text-[12px] text-ink-soft leading-tight mt-0.5">
                        {opp.best_contact_title || "Decision Maker"}
                      </p>
                      <p className="truncate text-[11px] text-mist leading-tight mt-0.5 flex items-center gap-1">
                        <span className="inline-block size-1.5 rounded-full bg-mist/50" />
                        {opp.name}
                      </p>
                    </div>
                  </div>
                </td>

                {/* SIGNAL */}
                <td className="px-4 py-3 max-w-[200px]">
                  <p className="text-[12px] font-medium text-ink leading-snug line-clamp-2">
                    {opp.signal}
                  </p>
                </td>

                {/* SCORE */}
                <td className="px-4 py-3">
                  <FireScore confidence={score} />
                </td>

                {/* EMAIL */}
                <td className="px-4 py-3">
                  <span className="inline-flex items-center rounded-lg border border-amber-200 bg-amber-50 px-2.5 py-1 text-[11.5px] font-medium text-amber-700">
                    Enrich
                  </span>
                </td>

                {/* OUTREACH STEP */}
                <td className="px-4 py-3">
                  <span className="text-[12px] text-ink-soft">-</span>
                </td>

                {/* SOURCE */}
                <td className="px-4 py-3 max-w-[160px]">
                  <p className="truncate text-[12px] font-medium text-leaf-700">
                    {opp.best_contact_title || "ICP Match"}
                  </p>
                </td>

                {/* ACTIONS */}
                <td className="px-4 py-3 pr-4">
                  {onDecide ? (
                    <div className="flex items-center justify-end">
                      <button
                        type="button"
                        onClick={() => onDecide(opp.company_id, rejected)}
                        className={cn(
                          "inline-flex items-center gap-1 rounded-lg px-2.5 py-1.5 text-[12px] font-semibold border transition-all outline-none",
                          rejected
                            ? "border-leaf-600 bg-leaf-50 text-leaf-700 hover:bg-leaf-100"
                            : "border-ink/10 text-mist hover:text-ink hover:bg-ink/5"
                        )}
                      >
                        {rejected ? (
                          <>
                            <Check className="size-3.5" />
                            Accept
                          </>
                        ) : (
                          <>
                            <X className="size-3.5" />
                            Reject
                          </>
                        )}
                      </button>
                    </div>
                  ) : null}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
