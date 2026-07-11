"use client";

// Step 1 — Business Understanding. The user gives a URL; the Go backend crawls
// and analyzes it; the resulting profile is loaded from the database and every
// field is editable before continuing.

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { Globe } from "lucide-react";
import {
  getBusinessProfileDraft,
  saveBusinessProfile,
  startBusinessAnalysis,
  type BusinessProfileDraft,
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

type Phase = "url" | "analyzing" | "review";

export function BusinessStep({
  initialProfile,
  resumeJob,
}: {
  initialProfile: BusinessProfileDraft | null;
  resumeJob: JobView | null;
}) {
  const router = useRouter();
  const [phase, setPhase] = useState<Phase>(
    initialProfile ? "review" : resumeJob ? "analyzing" : "url"
  );
  const [url, setUrl] = useState(initialProfile?.website_url ?? "");
  const [jobId, setJobId] = useState<string | null>(resumeJob?.id ?? null);
  const [profile, setProfile] = useState<BusinessProfileDraft | null>(initialProfile);
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();

  const analyze = () => {
    setError("");
    startTransition(async () => {
      const res = await startBusinessAnalysis(url);
      if (res.error || !res.job_id) {
        setError(res.error ?? "Could not start the analysis.");
        return;
      }
      setJobId(res.job_id);
      setPhase("analyzing");
    });
  };

  const onAnalyzed = (job: JobView) => {
    const profileId = job.result?.business_profile_id as string | undefined;
    if (!profileId) {
      setError("The analysis finished but returned no profile.");
      setPhase("url");
      return;
    }
    startTransition(async () => {
      const draft = await getBusinessProfileDraft(profileId);
      if (!draft) {
        setError("Could not load the generated profile from the database.");
        setPhase("url");
        return;
      }
      setProfile(draft);
      setPhase("review");
    });
  };

  const next = () => {
    if (!profile) return;
    setError("");
    startTransition(async () => {
      const res = await saveBusinessProfile(profile.id, {
        name: profile.name,
        tagline: profile.tagline,
        description: profile.description,
        industry: profile.industry,
        features: profile.features,
        competitors: profile.competitors,
        pain_points: profile.pain_points,
        target_industries: profile.target_industries,
        target_company_sizes: profile.target_company_sizes,
        keywords: profile.keywords,
      });
      if (!res.ok) {
        setError(res.error ?? "Could not save your edits.");
        return;
      }
      router.push("/onboarding/goals");
    });
  };

  const set = <K extends keyof BusinessProfileDraft>(
    key: K,
    value: BusinessProfileDraft[K]
  ) => setProfile((p) => (p ? { ...p, [key]: value } : p));

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 1 of 7"
        title={
          <>
            First, let&rsquo;s understand{" "}
            <em className="serif-accent">your business</em>
          </>
        }
        lede="Your agent reads your website the way a good SDR would — what you sell, who it's for, and why it wins."
      />

      {phase === "url" ? (
        <StepCard>
          <form
            onSubmit={(e) => {
              e.preventDefault();
              analyze();
            }}
            className="space-y-4"
          >
            <div>
              <FieldLabel htmlFor="website">Website URL</FieldLabel>
              <div className="relative">
                <Globe
                  className="absolute top-1/2 left-3.5 size-4 -translate-y-1/2 text-mist"
                  aria-hidden
                />
                <TextField
                  id="website"
                  type="text"
                  inputMode="url"
                  required
                  value={url}
                  onChange={(e) => setUrl(e.target.value)}
                  placeholder="yourcompany.com"
                  className="pl-10"
                />
              </div>
            </div>
            <ErrorNote message={error} />
            <NextButton type="submit" label="Analyze my website" pending={pending} />
          </form>
        </StepCard>
      ) : null}

      {phase === "analyzing" && jobId ? (
        <JobProgress
          jobId={jobId}
          title="Understanding your business…"
          initial={resumeJob}
          onDone={onAnalyzed}
          onRetry={() => setPhase("url")}
        />
      ) : null}

      {phase === "review" && profile ? (
        <div className="space-y-5">
          <StepCard className="space-y-5">
            <div className="grid gap-5 sm:grid-cols-2">
              <div>
                <FieldLabel htmlFor="bp-name">Company name</FieldLabel>
                <TextField
                  id="bp-name"
                  value={profile.name}
                  onChange={(e) => set("name", e.target.value)}
                />
              </div>
              <div>
                <FieldLabel htmlFor="bp-industry">Industry</FieldLabel>
                <TextField
                  id="bp-industry"
                  value={profile.industry}
                  onChange={(e) => set("industry", e.target.value)}
                />
              </div>
            </div>
            <div>
              <FieldLabel htmlFor="bp-tagline">Value proposition</FieldLabel>
              <TextField
                id="bp-tagline"
                value={profile.tagline}
                onChange={(e) => set("tagline", e.target.value)}
              />
            </div>
            <div>
              <FieldLabel htmlFor="bp-desc">Description</FieldLabel>
              <TextArea
                id="bp-desc"
                rows={4}
                value={profile.description}
                onChange={(e) => set("description", e.target.value)}
              />
            </div>
          </StepCard>

          <StepCard className="space-y-5">
            <TagEditor
              label="Features"
              values={profile.features}
              onChange={(v) => set("features", v)}
            />
            <TagEditor
              label="Pain points you solve"
              values={profile.pain_points}
              onChange={(v) => set("pain_points", v)}
            />
            <TagEditor
              label="Competitors"
              values={profile.competitors}
              onChange={(v) => set("competitors", v)}
            />
          </StepCard>

          <StepCard className="space-y-5">
            <TagEditor
              label="Target industries"
              values={profile.target_industries}
              onChange={(v) => set("target_industries", v)}
            />
            <TagEditor
              label="Target company sizes"
              values={profile.target_company_sizes}
              onChange={(v) => set("target_company_sizes", v)}
            />
            <TagEditor
              label="Keywords"
              values={profile.keywords}
              onChange={(v) => set("keywords", v)}
            />
            {profile.social_proof.length > 0 ? (
              <p className="text-[13px] text-mist">
                Named customers found: {profile.social_proof.join(", ")}
              </p>
            ) : null}
            {profile.pricing.length > 0 ? (
              <p className="text-[13px] text-mist">
                Pricing detected: {profile.pricing.join(" · ")}
              </p>
            ) : null}
          </StepCard>

          <ErrorNote message={error} />
          <div className="flex items-center justify-between gap-4">
            <button
              type="button"
              onClick={() => setPhase("url")}
              className="rounded-lg px-2 py-1 text-[13px] font-medium text-mist outline-none hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
            >
              Re-analyze a different site
            </button>
            <NextButton label="Looks right — continue" pending={pending} onClick={next} />
          </div>
        </div>
      ) : null}
    </div>
  );
}
