"use client";

// Step 2 - Campaign Goals. The AI suggests a campaign from the business
// profile; the user edits; saving persists the campaign and immediately
// kicks off strategy synthesis on the backend.

import { useEffect, useRef, useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import {
  finishGoalsStep,
  saveCampaignGoals,
  startCampaignSuggestion,
  type CampaignAnswers,
  ONBOARDING_SOURCES,
  ONBOARDING_ROLES,
  ONBOARDING_TEAM_SIZES,
  type JobView,
} from "@/lib/onboarding/actions";
import { JobProgress } from "./JobProgress";
import {
  ErrorNote,
  FieldLabel,
  NextButton,
  StepCard,
  StepHeading,
  TagEditor,
  TextArea,
  TextField,
} from "./primitives";

const EMPTY: CampaignAnswers = {
  name: "",
  goal: "meetings",
  tone: "professional",
  priority: "reply_rate",
  pain_points: [],
  objections: [],
  // Empty until AI campaign suggest fills product_category from the business profile.
  product_category: "",
};

const PRODUCT_CATEGORIES: { value: string; label: string }[] = [
  { value: "lead_generation", label: "Lead generation / prospecting" },
  { value: "sales_engagement", label: "Sales engagement / dialer / sequences" },
  { value: "data_enrichment", label: "Data enrichment / contact data" },
  { value: "crm", label: "CRM" },
  { value: "sales_intelligence", label: "Sales intelligence / intent" },
  { value: "marketing_automation", label: "Marketing automation" },
  { value: "customer_support", label: "Customer support / success" },
  { value: "recruiting_ats", label: "Recruiting / ATS" },
  { value: "analytics_bi", label: "Analytics / BI" },
  { value: "payments_billing", label: "Payments / billing" },
  { value: "project_management", label: "Project management" },
  { value: "security_compliance", label: "Security / compliance" },
  { value: "devtools", label: "Developer tools" },
  { value: "vertical_saas", label: "Vertical SaaS (industry-specific)" },
  { value: "services_agency", label: "Services / agency" },
  { value: "other", label: "Other" },
];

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
    // Prefer AI-suggested category; never hard-default to lead_generation.
    product_category: str(source.product_category, ""),
    q_source: str(source.q_source, ""),
    q_role: str(source.q_role, ""),
    q_company_size: str(source.q_company_size, ""),
    q_goal: str(source.q_goal, ""),
  };
}

/** A labelled dropdown with a "choose" placeholder, matching the step's fields. */
function QuestionSelect({
  id,
  label,
  value,
  options,
  onChange,
}: {
  id: string;
  label: string;
  value: string;
  options: string[];
  onChange: (v: string) => void;
}) {
  return (
    <div>
      <FieldLabel htmlFor={id}>{label}</FieldLabel>
      <select
        id={id}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="w-full h-10 rounded-xl border border-ink/10 bg-white px-3 text-[13px] text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
      >
        <option value="">Select…</option>
        {options.map((o) => (
          <option key={o} value={o}>
            {o}
          </option>
        ))}
      </select>
    </div>
  );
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
        eyebrow="Step 2 of 4"
        title={
          <>
            What should this campaign <em className="serif-accent">achieve?</em>
          </>
        }
        lede="Scout drafted a campaign from your business profile. Adjust anything - this shapes strategy, targeting and every message."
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
                placeholder="Q3 outbound - mid-market SaaS"
              />
            </div>
            <div>
              <FieldLabel htmlFor="c-product">Your product category</FieldLabel>
              <p className="mb-2 text-[12px] leading-relaxed text-mist">
                Auto-selected from your business profile (what you sell). Used to flag
                competitors and partners among leads — edit if the AI got it wrong.
              </p>
              <select
                id="c-product"
                value={answers.product_category || ""}
                onChange={(e) => set("product_category", e.target.value)}
                className="w-full h-10 rounded-xl border border-ink/10 bg-white px-3 text-[13px] text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
              >
                <option value="" disabled>
                  AI selecting from your product…
                </option>
                {PRODUCT_CATEGORIES.map((o) => (
                  <option key={o.value} value={o.value}>
                    {o.label}
                  </option>
                ))}
              </select>
            </div>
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

          </StepCard>

          <StepCard className="space-y-6">
            <div>
              <h3 className="text-[15px] font-semibold text-ink">Tell us about you</h3>
              <p className="mt-1 text-[13px] leading-relaxed text-mist">
                Who is doing the outreach, not who you are targeting. A solo
                founder and a 200-person sales team selling the same product
                need very different framing.
              </p>
            </div>
            <div className="grid gap-6 sm:grid-cols-2">
              <QuestionSelect
                id="q-source"
                label="Where did you hear about us?"
                value={answers.q_source ?? ""}
                options={ONBOARDING_SOURCES}
                onChange={(v) => set("q_source", v)}
              />
              <QuestionSelect
                id="q-role"
                label="What is your job?"
                value={answers.q_role ?? ""}
                options={ONBOARDING_ROLES}
                onChange={(v) => set("q_role", v)}
              />
            </div>
            <QuestionSelect
              id="q-size"
              label="Company size"
              value={answers.q_company_size ?? ""}
              options={ONBOARDING_TEAM_SIZES}
              onChange={(v) => set("q_company_size", v)}
            />
            <div>
              <FieldLabel htmlFor="q-goal">
                What do you want this to help with?
              </FieldLabel>
              <TextArea
                id="q-goal"
                rows={3}
                value={answers.q_goal ?? ""}
                onChange={(e) => set("q_goal", e.target.value)}
                placeholder="Example: find SaaS founders and start LinkedIn outreach"
              />
            </div>
          </StepCard>

          <ErrorNote message={error} />
          <div className="flex justify-end">
            <NextButton
              label="Save & build strategy"
              pending={pending}
              onClick={save}
              disabled={!answers.name.trim() || !answers.product_category?.trim()}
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
