"use client";

// Step 2 — Campaign Goals. The AI suggests a campaign from the business
// profile; the user edits; saving persists the campaign and immediately
// kicks off strategy synthesis on the backend.

import { useEffect, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import {
  finishGoalsStep,
  saveCampaignGoals,
  startCampaignSuggestion,
  type CampaignAnswers,
  type JobView,
} from "@/lib/onboarding/actions";
import { JobProgress } from "./JobProgress";
import {
  ChoiceGroup,
  ErrorNote,
  FieldLabel,
  NextButton,
  StepCard,
  StepHeading,
  TagEditor,
  TextField,
} from "./primitives";

const GOALS = [
  { id: "meetings", label: "Meeting booking" },
  { id: "pipeline", label: "Pipeline" },
  { id: "replies", label: "Replies" },
  { id: "revenue", label: "Revenue" },
  { id: "relationships", label: "Relationship building" },
];
const TONES = [
  { id: "professional", label: "Professional" },
  { id: "friendly", label: "Friendly" },
  { id: "founder", label: "Founder" },
  { id: "technical", label: "Technical" },
  { id: "direct", label: "Direct" },
];
const PRIORITIES = [
  { id: "reply_rate", label: "Reply rate" },
  { id: "meetings", label: "Meetings" },
  { id: "pipeline", label: "Pipeline" },
  { id: "revenue", label: "Revenue" },
];

const EMPTY: CampaignAnswers = {
  name: "",
  goal: "meetings",
  tone: "professional",
  priority: "reply_rate",
  pain_points: [],
  objections: [],
  cta: "",
  language: "English",
};

type Phase = "suggesting" | "editing" | "strategy";

function answersFrom(source: Record<string, unknown>): CampaignAnswers {
  const arr = (v: unknown): string[] =>
    Array.isArray(v) ? v.map(String).filter(Boolean) : [];
  const str = (v: unknown, fallback: string): string =>
    typeof v === "string" && v ? v : fallback;
  return {
    name: str(source.campaign_name ?? source.name, ""),
    goal: str(source.onboarding_goal ?? source.goal, "meetings"),
    tone: str(source.tone, "professional"),
    priority: str(source.priority, "reply_rate"),
    pain_points: arr(source.pain_points),
    objections: arr(source.objections),
    cta: str(source.cta, ""),
    language: str(source.language, "English"),
  };
}

export function GoalsStep({
  savedAnswers,
  resumeSuggestJob,
  resumeStrategyJob,
}: {
  savedAnswers: Record<string, unknown> | null;
  resumeSuggestJob: JobView | null;
  resumeStrategyJob: JobView | null;
}) {
  const router = useRouter();
  const [answers, setAnswers] = useState<CampaignAnswers>(() => {
    if (savedAnswers) return answersFrom(savedAnswers);
    if (resumeSuggestJob?.status === "done" && resumeSuggestJob.result) {
      return answersFrom(resumeSuggestJob.result);
    }
    return EMPTY;
  });
  const [phase, setPhase] = useState<Phase>(() => {
    if (resumeStrategyJob) return "strategy";
    if (savedAnswers || resumeSuggestJob?.status === "done") return "editing";
    return "suggesting";
  });
  const [suggestJobId, setSuggestJobId] = useState<string | null>(
    resumeSuggestJob && resumeSuggestJob.status !== "done"
      ? resumeSuggestJob.id
      : null
  );
  const [strategyJobId, setStrategyJobId] = useState<string | null>(
    resumeStrategyJob?.id ?? null
  );
  const [rationale, setRationale] = useState("");
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();
  const suggestedOnce = useRef(false);

  // Auto-start the AI suggestion the first time this step is reached.
  useEffect(() => {
    if (phase !== "suggesting" || suggestJobId || suggestedOnce.current) return;
    suggestedOnce.current = true;
    startTransition(async () => {
      const res = await startCampaignSuggestion();
      if (res.error || !res.job_id) {
        setError(res.error ?? "Could not start the campaign suggestion.");
        setPhase("editing");
        return;
      }
      setSuggestJobId(res.job_id);
    });
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [phase, suggestJobId]);

  const onSuggested = (job: JobView) => {
    if (job.result) {
      setAnswers(answersFrom(job.result));
      setRationale(String(job.result.rationale ?? ""));
    }
    setPhase("editing");
  };

  const save = () => {
    setError("");
    startTransition(async () => {
      const res = await saveCampaignGoals(answers);
      if (res.error || !res.jobId) {
        setError(res.error ?? "Could not save the campaign.");
        return;
      }
      setStrategyJobId(res.jobId);
      setPhase("strategy");
    });
  };

  const onStrategyDone = () => {
    startTransition(async () => {
      await finishGoalsStep();
      router.push("/onboarding/icp");
    });
  };

  const set = <K extends keyof CampaignAnswers>(key: K, value: CampaignAnswers[K]) =>
    setAnswers((a) => ({ ...a, [key]: value }));

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 2 of 7"
        title={
          <>
            What should this campaign <em className="serif-accent">achieve?</em>
          </>
        }
        lede="Scout drafted a campaign from your business profile. Adjust anything — this shapes strategy, targeting and every message."
      />

      {phase === "suggesting" && suggestJobId ? (
        <JobProgress
          jobId={suggestJobId}
          title="Designing your campaign…"
          onDone={onSuggested}
          onRetry={() => {
            setSuggestJobId(null);
            suggestedOnce.current = false;
          }}
        />
      ) : null}

      {phase === "suggesting" && !suggestJobId ? (
        <StepCard>
          <p className="text-[14px] text-ink-soft">Starting the campaign designer…</p>
        </StepCard>
      ) : null}

      {phase === "editing" ? (
        <div className="space-y-5">
          {rationale ? (
            <p className="rounded-2xl border border-leaf-200 bg-leaf-50 px-5 py-4 text-[14px] leading-relaxed text-leaf-900">
              {rationale}
            </p>
          ) : null}

          <StepCard className="space-y-6">
            <div>
              <FieldLabel htmlFor="c-name">Campaign name</FieldLabel>
              <TextField
                id="c-name"
                value={answers.name}
                onChange={(e) => set("name", e.target.value)}
                placeholder="Q3 outbound — mid-market SaaS"
              />
            </div>
            <ChoiceGroup
              label="Campaign goal"
              options={GOALS}
              value={answers.goal}
              onChange={(v) => set("goal", v)}
            />
            <ChoiceGroup
              label="Tone"
              options={TONES}
              value={answers.tone}
              onChange={(v) => set("tone", v)}
            />
            <ChoiceGroup
              label="Optimize for"
              options={PRIORITIES}
              value={answers.priority}
              onChange={(v) => set("priority", v)}
            />
          </StepCard>

          <StepCard className="space-y-6">
            <TagEditor
              label="Pain points to lead with"
              values={answers.pain_points}
              onChange={(v) => set("pain_points", v)}
            />
            <TagEditor
              label="Customer objections to pre-empt"
              values={answers.objections}
              onChange={(v) => set("objections", v)}
            />
            <div className="grid gap-5 sm:grid-cols-[1fr_180px]">
              <div>
                <FieldLabel htmlFor="c-cta">Call to action</FieldLabel>
                <TextField
                  id="c-cta"
                  value={answers.cta}
                  onChange={(e) => set("cta", e.target.value)}
                  placeholder="Open to a 20-minute walkthrough next week?"
                />
              </div>
              <div>
                <FieldLabel htmlFor="c-lang">Language</FieldLabel>
                <TextField
                  id="c-lang"
                  value={answers.language}
                  onChange={(e) => set("language", e.target.value)}
                />
              </div>
            </div>
          </StepCard>

          <ErrorNote message={error} />
          <div className="flex justify-end">
            <NextButton
              label="Save & build strategy"
              pending={pending}
              onClick={save}
              disabled={!answers.name.trim()}
            />
          </div>
        </div>
      ) : null}

      {phase === "strategy" && strategyJobId ? (
        <JobProgress
          jobId={strategyJobId}
          title="Building your campaign strategy…"
          initial={resumeStrategyJob}
          onDone={onStrategyDone}
          onRetry={() => setPhase("editing")}
        />
      ) : null}
    </div>
  );
}
