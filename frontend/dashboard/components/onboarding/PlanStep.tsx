"use client";

// Step 4 — Lead Planner. The backend planner already started when the ICP was
// saved; this shows its live progress, then the editable plan. Saving triggers
// Discovery immediately.

import { useEffect, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import {
  getPlanDraft,
  savePlan,
  type JobView,
  type PlanDraft,
} from "@/lib/onboarding/actions";
import { JobProgress } from "./JobProgress";
import {
  ErrorNote,
  NextButton,
  StepCard,
  StepHeading,
  TagEditor,
} from "./primitives";

export function PlanStep({
  initialPlan,
  resumeJob,
}: {
  initialPlan: PlanDraft | null;
  resumeJob: JobView | null;
}) {
  const router = useRouter();
  const [plan, setPlan] = useState<PlanDraft | null>(initialPlan);
  const [jobId, setJobId] = useState<string | null>(resumeJob?.id ?? null);
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();
  const missingPlan = useRef(false);

  // No plan and no running job → the user likely skipped the ICP save; send
  // them back rather than fabricating a plan.
  useEffect(() => {
    if (!plan && !jobId && !missingPlan.current) {
      missingPlan.current = true;
      setError("No lead search plan found yet. Save your ICP to generate one.");
    }
  }, [plan, jobId]);

  const onPlanned = () => {
    startTransition(async () => {
      const draft = await getPlanDraft();
      if (!draft) {
        setError("Planning finished but no plan was stored.");
        setJobId(null);
        return;
      }
      setPlan(draft);
      setJobId(null);
    });
  };

  const next = () => {
    if (!plan) return;
    setError("");
    startTransition(async () => {
      const res = await savePlan(plan.id, {
        target_industries: plan.target_industries,
        search_regions: plan.search_regions,
        target_company_sizes: plan.target_company_sizes,
        roles: plan.roles,
        signals: plan.signals,
        competitors: plan.competitors,
        negative_filters: plan.negative_filters,
        exclusions: plan.exclusions,
      });
      if (res.error) {
        setError(res.error);
        return;
      }
      router.push("/onboarding/linkedin");
    });
  };

  const set = <K extends keyof PlanDraft>(key: K, value: PlanDraft[K]) =>
    setPlan((p) => (p ? { ...p, [key]: value } : p));

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 4 of 7"
        title={
          <>
            The <em className="serif-accent">search plan</em> your agent will run
          </>
        }
        lede="Built from your ICP: where to look, which signals to weigh, and what to skip. Approving it starts discovery."
      />

      {jobId ? (
        <JobProgress
          jobId={jobId}
          title="Planning your lead search…"
          initial={resumeJob}
          onDone={onPlanned}
          onRetry={() => router.push("/onboarding/icp")}
        />
      ) : null}

      {!jobId && !plan ? (
        <StepCard className="space-y-4">
          <ErrorNote message={error} />
          <NextButton
            label="Back to ICP"
            onClick={() => router.push("/onboarding/icp")}
          />
        </StepCard>
      ) : null}

      {plan ? (
        <div className="space-y-5">
          {plan.strategy ? (
            <p className="rounded-2xl border border-leaf-200 bg-leaf-50 px-5 py-4 text-[14px] leading-relaxed text-leaf-900">
              {plan.strategy}
            </p>
          ) : null}

          <StepCard className="space-y-6">
            <TagEditor
              label="Industries"
              values={plan.target_industries}
              onChange={(v) => set("target_industries", v)}
            />
            <TagEditor
              label="Locations"
              values={plan.search_regions}
              onChange={(v) => set("search_regions", v)}
            />
            <div className="grid gap-6 sm:grid-cols-2">
              <TagEditor
                label="Company sizes"
                values={plan.target_company_sizes}
                onChange={(v) => set("target_company_sizes", v)}
              />
              <TagEditor
                label="Titles"
                values={plan.roles}
                onChange={(v) => set("roles", v)}
              />
            </div>
            <TagEditor
              label="Buying signals"
              values={plan.signals}
              onChange={(v) => set("signals", v)}
            />
          </StepCard>

          <StepCard className="space-y-6">
            <TagEditor
              label="Competitors (excluded)"
              values={plan.competitors}
              onChange={(v) => set("competitors", v)}
            />
            <div className="grid gap-6 sm:grid-cols-2">
              <TagEditor
                label="Negative filters"
                values={plan.negative_filters}
                onChange={(v) => set("negative_filters", v)}
              />
              <TagEditor
                label="Excluded industries"
                values={plan.exclusions}
                onChange={(v) => set("exclusions", v)}
              />
            </div>
          </StepCard>

          {plan.queries.length > 0 ? (
            <StepCard>
              <p className="text-[13px] font-medium text-ink">
                Search queries the agent will run{" "}
                <span className="font-normal text-mist">
                  ({plan.queries.length} · budget {plan.max_companies} companies)
                </span>
              </p>
              <ul className="mt-3 space-y-1.5">
                {plan.queries.slice(0, 8).map((q, i) => (
                  <li
                    key={`${q.query}-${i}`}
                    className="truncate font-mono text-[12.5px] text-ink-soft"
                  >
                    <span className="mr-2 rounded bg-paper px-1.5 py-0.5 text-[11px] text-mist">
                      {q.source ?? "search"}
                    </span>
                    {q.query}
                  </li>
                ))}
                {plan.queries.length > 8 ? (
                  <li className="text-[12.5px] text-mist">
                    … and {plan.queries.length - 8} more
                  </li>
                ) : null}
              </ul>
            </StepCard>
          ) : null}

          <ErrorNote message={error} />
          <div className="flex justify-end">
            <NextButton
              label="Approve plan & start discovery"
              pending={pending}
              onClick={next}
            />
          </div>
        </div>
      ) : null}
    </div>
  );
}
