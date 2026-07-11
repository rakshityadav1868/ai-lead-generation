"use client";

// Live backend job progress. Polls the onboarding_jobs row (via server action)
// until the job finishes, rendering the real stage checklist the Go server
// writes as it works — never a fake animation.

import { useEffect, useRef, useState } from "react";
import { Check, Loader2, RotateCcw } from "lucide-react";
import { getJob, type JobView } from "@/lib/onboarding/actions";
import { cn } from "@/lib/cn";

export function JobProgress({
  jobId,
  title,
  onDone,
  onRetry,
  initial,
}: {
  jobId: string;
  title: string;
  onDone: (job: JobView) => void;
  onRetry?: () => void;
  initial?: JobView | null;
}) {
  const [job, setJob] = useState<JobView | null>(initial ?? null);
  const doneRef = useRef(false);

  useEffect(() => {
    doneRef.current = false;
    let cancelled = false;

    const tick = async () => {
      const next = await getJob(jobId);
      if (cancelled || !next) return;
      setJob(next);
      if ((next.status === "done" || next.status === "error") && !doneRef.current) {
        doneRef.current = true;
        if (next.status === "done") onDone(next);
        return;
      }
      timer = setTimeout(tick, 2000);
    };

    let timer = setTimeout(tick, 250);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [jobId]);

  const failed = job?.status === "error";

  return (
    <div className="rounded-2xl border border-ink/8 bg-white p-6 shadow-soft sm:p-8">
      <div className="flex items-center gap-3">
        {failed ? null : (
          <Loader2 className="size-5 animate-spin text-leaf-600" aria-hidden />
        )}
        <h2 className="font-display text-[19px] font-medium tracking-[-0.01em] text-ink">
          {failed ? "Something went wrong" : title}
        </h2>
      </div>

      {failed ? (
        <div className="mt-4 space-y-4">
          <p className="rounded-xl border border-[#e7c5c2] bg-[#fdf2f1] px-4 py-3 text-[13px] leading-relaxed text-[#8f2e27]">
            {job?.error || "The backend task failed."}
          </p>
          {onRetry ? (
            <button
              type="button"
              onClick={onRetry}
              className="inline-flex h-10 items-center gap-2 rounded-xl border border-ink/10 bg-white px-4 text-[13px] font-medium text-ink outline-none hover:border-ink/25 focus-visible:ring-2 focus-visible:ring-leaf-500"
            >
              <RotateCcw className="size-4" aria-hidden />
              Try again
            </button>
          ) : null}
        </div>
      ) : (
        <>
          <ol className="mt-6 space-y-3">
            {(job?.stages ?? []).map((stage) => (
              <li key={stage.key} className="flex items-center gap-3">
                <span
                  className={cn(
                    "flex size-6 shrink-0 items-center justify-center rounded-full border",
                    stage.status === "done" &&
                      "border-leaf-600 bg-leaf-600 text-white",
                    stage.status === "running" &&
                      "border-leaf-500 bg-leaf-50 text-leaf-700",
                    stage.status !== "done" &&
                      stage.status !== "running" &&
                      "border-ink/15 bg-white text-transparent"
                  )}
                  aria-hidden
                >
                  {stage.status === "done" ? (
                    <Check className="size-3.5" strokeWidth={3} />
                  ) : stage.status === "running" ? (
                    <span className="pulse-dot size-2 rounded-full bg-leaf-600" />
                  ) : null}
                </span>
                <span
                  className={cn(
                    "text-[14px]",
                    stage.status === "running"
                      ? "font-medium text-ink"
                      : stage.status === "done"
                        ? "text-ink-soft"
                        : "text-mist"
                  )}
                >
                  {stage.label}
                </span>
              </li>
            ))}
          </ol>

          {job?.stage_label ? (
            <p
              role="status"
              className="mt-6 border-t border-ink/8 pt-4 text-[13px] text-mist"
            >
              {job.stage_label}
            </p>
          ) : null}
        </>
      )}
    </div>
  );
}
