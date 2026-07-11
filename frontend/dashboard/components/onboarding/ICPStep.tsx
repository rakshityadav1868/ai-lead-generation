"use client";

// Step 3 — AI ICP generation. The backend generates the full ideal customer
// profile first; the user reviews and edits; saving persists and immediately
// triggers the Lead Planner.

import { useEffect, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import {
  getICPDraft,
  saveICP,
  startICPGeneration,
  type ICPDraft,
  type JobView,
} from "@/lib/onboarding/actions";
import { JobProgress } from "./JobProgress";
import {
  ErrorNote,
  NextButton,
  StepCard,
  StepHeading,
  TagEditor,
} from "./primitives";

export function ICPStep({
  initialICP,
  resumeJob,
}: {
  initialICP: ICPDraft | null;
  resumeJob: JobView | null;
}) {
  const router = useRouter();
  const [icp, setICP] = useState<ICPDraft | null>(initialICP);
  const [jobId, setJobId] = useState<string | null>(resumeJob?.id ?? null);
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();
  const startedOnce = useRef(false);

  const generating = !icp;

  // Backend generates first — never ask the user to build the ICP by hand.
  useEffect(() => {
    if (icp || jobId || startedOnce.current) return;
    startedOnce.current = true;
    startTransition(async () => {
      const res = await startICPGeneration();
      if (res.error || !res.job_id) {
        setError(res.error ?? "Could not start ICP generation.");
        return;
      }
      setJobId(res.job_id);
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [icp, jobId]);

  const onGenerated = () => {
    startTransition(async () => {
      const draft = await getICPDraft();
      if (!draft) {
        setError("ICP generation finished but nothing was saved.");
        return;
      }
      setICP(draft);
      setJobId(null);
    });
  };

  const next = () => {
    if (!icp) return;
    setError("");
    startTransition(async () => {
      const res = await saveICP(icp);
      if (res.error) {
        setError(res.error);
        return;
      }
      router.push("/onboarding/plan");
    });
  };

  const set = <K extends keyof ICPDraft>(key: K, value: ICPDraft[K]) =>
    setICP((p) => (p ? { ...p, [key]: value } : p));

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 3 of 7"
        title={
          <>
            Your <em className="serif-accent">ideal customer</em>, drafted by AI
          </>
        }
        lede="Scout generated this profile from your business and campaign strategy. Edit anything — it drives who your agent hunts for."
      />

      {generating && jobId ? (
        <JobProgress
          jobId={jobId}
          title="Building your ICP…"
          initial={resumeJob}
          onDone={onGenerated}
          onRetry={() => {
            setJobId(null);
            startedOnce.current = false;
          }}
        />
      ) : null}

      {generating && !jobId ? (
        <StepCard>
          <ErrorNote message={error} />
          {!error ? (
            <p className="text-[14px] text-ink-soft">Starting ICP generation…</p>
          ) : null}
        </StepCard>
      ) : null}

      {icp ? (
        <div className="space-y-5">
          {icp.buyer_personas.length > 0 ? (
            <div className="grid gap-4 sm:grid-cols-2">
              {icp.buyer_personas.slice(0, 2).map((persona, i) => (
                <StepCard key={`${persona.title}-${i}`} className="p-5 sm:p-5">
                  <p className="text-[11px] font-semibold tracking-[0.12em] text-mist uppercase">
                    {i === 0 ? "Primary persona" : "Secondary persona"}
                  </p>
                  <p className="mt-1.5 text-[16px] font-medium text-ink">
                    {persona.title}
                  </p>
                  <p className="mt-0.5 text-[13px] text-ink-soft">
                    {[persona.seniority, persona.department].filter(Boolean).join(" · ")}
                  </p>
                  {persona.why ? (
                    <p className="mt-2 text-[13px] leading-relaxed text-mist">
                      {persona.why}
                    </p>
                  ) : null}
                </StepCard>
              ))}
            </div>
          ) : null}

          <StepCard className="space-y-6">
            <TagEditor
              label="Job titles"
              values={icp.job_titles}
              onChange={(v) => set("job_titles", v)}
            />
            <TagEditor
              label="Industries"
              values={icp.industries}
              onChange={(v) => set("industries", v)}
            />
            <div className="grid gap-6 sm:grid-cols-2">
              <TagEditor
                label="Company sizes"
                values={icp.company_sizes}
                onChange={(v) => set("company_sizes", v)}
              />
              <TagEditor
                label="Company types"
                values={icp.company_types}
                onChange={(v) => set("company_types", v)}
              />
            </div>
            <TagEditor
              label="Regions"
              values={icp.regions}
              onChange={(v) => set("regions", v)}
            />
          </StepCard>

          <StepCard className="space-y-6">
            <TagEditor
              label="Buying signals"
              values={icp.buying_signals}
              onChange={(v) => set("buying_signals", v)}
            />
            <TagEditor
              label="Keywords"
              values={icp.keywords}
              onChange={(v) => set("keywords", v)}
            />
            <div className="grid gap-6 sm:grid-cols-2">
              <TagEditor
                label="Exclusions"
                values={icp.exclusions}
                onChange={(v) => set("exclusions", v)}
              />
              <TagEditor
                label="Competitors (never contact)"
                values={icp.competitors}
                onChange={(v) => set("competitors", v)}
              />
            </div>
          </StepCard>

          <ErrorNote message={error} />
          <div className="flex justify-end">
            <NextButton
              label="Save ICP & plan my search"
              pending={pending}
              onClick={next}
            />
          </div>
        </div>
      ) : null}
    </div>
  );
}
