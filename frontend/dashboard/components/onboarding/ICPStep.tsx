"use client";

// Step 3 - AI ICP generation. The backend generates the full ideal customer
// profile first; the user reviews and edits; saving builds the search plan
// from ICP and advances to Launch (no separate Plan step).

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

  // Backend generates first - never ask the user to build the ICP by hand.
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
      router.push("/onboarding/launch");
    });
  };

  const set = <K extends keyof ICPDraft>(key: K, value: ICPDraft[K]) =>
    setICP((p) => (p ? { ...p, [key]: value } : p));

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 3 of 4"
        title={
          <>
            Your <em className="serif-accent">ideal customer</em>, drafted by AI
          </>
        }
        lede="Not just titles — need triggers and end markets decide who actually buys. Competitors are excluded. Edit anything before saving."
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

          <StepCard className="space-y-6">
            <TagEditor
              label="Need triggers (required) — company must do this to buy"
              placeholder="e.g. trains or hosts own models on GPUs"
              values={icp.need_triggers ?? []}
              onChange={(v) => set("need_triggers", v)}
            />
            <TagEditor
              label="End markets (required) — who they sell to / business model"
              placeholder="e.g. AI labs training foundation models"
              values={icp.end_markets ?? []}
              onChange={(v) => set("end_markets", v)}
            />
            <TagEditor
              label="Competitors (same category — never leads)"
              placeholder="e.g. brand name or LinkedIn company URL"
              values={icp.competitors ?? []}
              onChange={(v) => set("competitors", v)}
            />
          </StepCard>

          <StepCard className="space-y-6">
            <TagEditor
              label="Job titles (for search — not sufficient alone)"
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
              label="Regions (concrete countries - not Global alone)"
              values={icp.regions}
              onChange={(v) => set("regions", v)}
            />
          </StepCard>

          <StepCard className="space-y-6">
            <p className="text-[13px] leading-relaxed text-mist">
              The fields above decide which <em>companies</em> qualify. These
              decide which <em>people</em> we go find on LinkedIn, so they are
              deliberately wider — the company rules above are what filter.
            </p>
            <TagEditor
              label="Buyer job titles (search list — keep this wide)"
              placeholder="e.g. Head of Growth"
              values={icp.buyer_titles ?? []}
              onChange={(v) => set("buyer_titles", v)}
            />
            <TagEditor
              label="Buyer personas"
              placeholder="e.g. VP Sales who owns the pipeline number"
              values={icp.target_buyers ?? []}
              onChange={(v) => set("target_buyers", v)}
            />
            <TagEditor
              label="Pain points, in the buyer's own words"
              placeholder="e.g. our pipeline dried up"
              values={icp.pain_points ?? []}
              onChange={(v) => set("pain_points", v)}
            />
            <TagEditor
              label="People-search phrases (1-3 words each)"
              placeholder="e.g. demand gen"
              values={icp.search_keywords ?? []}
              onChange={(v) => set("search_keywords", v)}
            />
          </StepCard>

          <StepCard className="space-y-6">
            <TagEditor
              label="Pain-point phrases buyers post"
              placeholder="e.g. can't find enough leads"
              values={icp.keywords}
              onChange={(v) => set("keywords", v)}
            />
            <TagEditor
              label="Exclusions"
              values={icp.exclusions}
              onChange={(v) => set("exclusions", v)}
            />
          </StepCard>

          <ErrorNote message={error} />
          <div className="flex justify-end">
            <NextButton
              label="Save ICP & continue to launch"
              pending={pending}
              onClick={next}
            />
          </div>
        </div>
      ) : null}
    </div>
  );
}
