"use client";

import { useEffect, useState, type FormEvent } from "react";
import { ArrowRight, Check, CircleAlert, Info } from "lucide-react";
import { Card } from "@/components/ui";
import { cn } from "@/lib/cn";

export type CompanyWorkspaceValues = {
  companyName: string;
  website: string;
  industry: string;
  companySize: string;
  valueProposition: string;
  painPoints: string;
  keyFeatures: string;
  socialProof: string;
  linkedinCompanyPage: string;
  autoEnrichEmail: boolean;
  preventDuplication: boolean;
};

function Toggle({
  checked,
  onChange,
  id,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  id: string;
}) {
  return (
    <button
      type="button"
      id={id}
      role="switch"
      aria-checked={checked}
      onClick={() => onChange(!checked)}
      className={cn(
        "relative h-6 w-11 shrink-0 rounded-full transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500",
        checked ? "bg-leaf-600" : "bg-ink/15",
      )}
    >
      <span
        className={cn(
          "absolute top-0.5 left-0.5 size-5 rounded-full bg-white shadow transition-transform",
          checked && "translate-x-5",
        )}
      />
    </button>
  );
}

function CharCount({ n, max }: { n: number; max: number }) {
  return (
    <span
      className={cn(
        "text-[11px] tabular-nums",
        n > max ? "font-semibold text-red-600" : "text-mist",
      )}
    >
      {n}/{max}
    </span>
  );
}

const STORAGE_KEY = "workspace-company-settings";

export function WorkspaceCompanySettings({ initial }: { initial: CompanyWorkspaceValues }) {
  const [companyName, setCompanyName] = useState(initial.companyName);
  const [website, setWebsite] = useState(initial.website);
  const [industry, setIndustry] = useState(initial.industry);
  const [companySize, setCompanySize] = useState(initial.companySize);
  const [valueProposition, setValueProposition] = useState(initial.valueProposition);
  const [painPoints, setPainPoints] = useState(initial.painPoints);
  const [keyFeatures, setKeyFeatures] = useState(initial.keyFeatures);
  const [socialProof, setSocialProof] = useState(initial.socialProof);
  const [linkedinPage, setLinkedinPage] = useState(initial.linkedinCompanyPage);
  const [autoEnrich, setAutoEnrich] = useState(initial.autoEnrichEmail);
  const [preventDup, setPreventDup] = useState(initial.preventDuplication);
  const [savedFlash, setSavedFlash] = useState(false);

  // Merge local prefs after mount (avoid SSR mismatch).
  useEffect(() => {
    try {
      const raw = localStorage.getItem(STORAGE_KEY);
      if (!raw) return;
      const s = JSON.parse(raw) as Partial<CompanyWorkspaceValues>;
      if (s.companyName != null) setCompanyName(s.companyName);
      if (s.website != null) setWebsite(s.website);
      if (s.industry != null) setIndustry(s.industry);
      if (s.companySize != null) setCompanySize(s.companySize);
      if (s.valueProposition != null) setValueProposition(s.valueProposition);
      if (s.painPoints != null) setPainPoints(s.painPoints);
      if (s.keyFeatures != null) setKeyFeatures(s.keyFeatures);
      if (s.socialProof != null) setSocialProof(s.socialProof);
      if (s.linkedinCompanyPage != null) setLinkedinPage(s.linkedinCompanyPage);
      if (typeof s.autoEnrichEmail === "boolean") setAutoEnrich(s.autoEnrichEmail);
      if (typeof s.preventDuplication === "boolean") setPreventDup(s.preventDuplication);
    } catch {
      /* ignore */
    }
  }, []);

  const onSave = (e: FormEvent) => {
    e.preventDefault();
    const payload: CompanyWorkspaceValues = {
      companyName: companyName.trim(),
      website: website.trim(),
      industry: industry.trim(),
      companySize: companySize.trim(),
      valueProposition: valueProposition.slice(0, 3000),
      painPoints: painPoints.slice(0, 2000),
      keyFeatures: keyFeatures.trim(),
      socialProof: socialProof.trim(),
      linkedinCompanyPage: linkedinPage.trim(),
      autoEnrichEmail: autoEnrich,
      preventDuplication: preventDup,
    };
    try {
      localStorage.setItem(STORAGE_KEY, JSON.stringify(payload));
      setSavedFlash(true);
      setTimeout(() => setSavedFlash(false), 2000);
    } catch {
      /* ignore */
    }
  };

  const inputClass =
    "mt-1.5 w-full min-h-11 rounded-xl border border-ink/10 bg-cream/60 px-3.5 text-[13px] text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200";
  const areaClass =
    "mt-1.5 w-full rounded-xl border border-ink/10 bg-cream/60 px-3.5 py-2.5 text-[13px] leading-relaxed text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200";

  return (
    <form className="space-y-8" onSubmit={onSave}>
      {/* Banner: workspace defaults */}
      <div className="flex gap-3 rounded-2xl border border-leaf-200 bg-leaf-50/60 px-4 py-3">
        <Info className="mt-0.5 size-4 shrink-0 text-leaf-700" />
        <div>
          <p className="text-[13px] font-semibold text-leaf-900">
            You&apos;re editing the workspace defaults
          </p>
          <p className="mt-0.5 text-[12px] leading-relaxed text-leaf-800/80">
            These values are inherited by every member&apos;s AI messages — unless they
            create their own customization. Agent-level Senders / Review Mode live under
            each Agent → Settings.
          </p>
        </div>
      </div>

      {/* Company Information */}
      <section className="space-y-3">
        <div>
          <h2 className="text-[15px] font-semibold text-ink">Company Information</h2>
          <p className="mt-1 text-[12px] text-mist">
            These details power your AI-generated messages. Update them whenever your
            value proposition changes.
          </p>
        </div>
        <Card className="space-y-5 p-5">
          <div className="grid gap-4 sm:grid-cols-2">
            <div>
              <label htmlFor="co-name" className="text-[12px] font-semibold text-ink">
                Company Name <span className="text-red-500">*</span>
              </label>
              <input
                id="co-name"
                required
                value={companyName}
                onChange={(e) => setCompanyName(e.target.value)}
                className={inputClass}
              />
            </div>
            <div>
              <label htmlFor="co-web" className="text-[12px] font-semibold text-ink">
                Website
              </label>
              <input
                id="co-web"
                type="url"
                placeholder="https://"
                value={website}
                onChange={(e) => setWebsite(e.target.value)}
                className={inputClass}
              />
            </div>
            <div>
              <label htmlFor="co-ind" className="text-[12px] font-semibold text-ink">
                Industry <span className="text-red-500">*</span>
              </label>
              <input
                id="co-ind"
                required
                value={industry}
                onChange={(e) => setIndustry(e.target.value)}
                className={inputClass}
                placeholder="e.g. SaaS, Developer Tools"
              />
            </div>
            <div>
              <label htmlFor="co-size" className="text-[12px] font-semibold text-ink">
                Company Size <span className="text-red-500">*</span>
              </label>
              <select
                id="co-size"
                required
                value={companySize}
                onChange={(e) => setCompanySize(e.target.value)}
                className={inputClass}
              >
                <option value="">Select size</option>
                {[
                  "1-10",
                  "11-50",
                  "51-200",
                  "201-500",
                  "501-1000",
                  "1000+",
                  "SMB",
                  "Mid Market",
                  "Enterprise",
                ].map((sz) => (
                  <option key={sz} value={sz}>
                    {sz}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div>
            <div className="flex items-center justify-between gap-2">
              <label htmlFor="co-vp" className="text-[12px] font-semibold text-ink">
                Value Proposition
              </label>
              <CharCount n={valueProposition.length} max={3000} />
            </div>
            <textarea
              id="co-vp"
              rows={4}
              maxLength={3000}
              value={valueProposition}
              onChange={(e) => setValueProposition(e.target.value)}
              className={areaClass}
              placeholder="What you sell and why customers choose you…"
            />
          </div>

          <div>
            <div className="flex items-center justify-between gap-2">
              <label htmlFor="co-pain" className="text-[12px] font-semibold text-ink">
                Customers&apos; Pain Points
              </label>
              <CharCount n={painPoints.length} max={2000} />
            </div>
            <textarea
              id="co-pain"
              rows={3}
              maxLength={2000}
              value={painPoints}
              onChange={(e) => setPainPoints(e.target.value)}
              className={areaClass}
              placeholder="Problems your buyers face that you solve…"
            />
          </div>

          <div>
            <label htmlFor="co-feat" className="text-[12px] font-semibold text-ink">
              Key Features
            </label>
            <textarea
              id="co-feat"
              rows={3}
              value={keyFeatures}
              onChange={(e) => setKeyFeatures(e.target.value)}
              className={areaClass}
              placeholder="One feature per line…"
            />
          </div>

          <div>
            <label htmlFor="co-proof" className="text-[12px] font-semibold text-ink">
              Social Proof
            </label>
            <textarea
              id="co-proof"
              rows={2}
              value={socialProof}
              onChange={(e) => setSocialProof(e.target.value)}
              className={areaClass}
              placeholder="Customer logos, metrics, quotes…"
            />
          </div>

          <div>
            <label htmlFor="co-li" className="text-[12px] font-semibold text-ink">
              LinkedIn Company Page
            </label>
            <input
              id="co-li"
              type="url"
              placeholder="https://www.linkedin.com/company/…"
              value={linkedinPage}
              onChange={(e) => setLinkedinPage(e.target.value)}
              className={inputClass}
            />
          </div>
        </Card>
      </section>

      {/* Company Preferences */}
      <section className="space-y-3">
        <h2 className="text-[15px] font-semibold text-ink">Company Preferences</h2>
        <Card className="divide-y divide-ink/6">
          <div className="flex items-start gap-4 px-5 py-4">
            <div className="min-w-0 flex-1">
              <p className="text-[13px] font-semibold text-ink">Auto-enrich email addresses</p>
              <p className="mt-1 text-[12px] leading-relaxed text-ink-soft">
                Automatically find and enrich email addresses for generated leads.
              </p>
            </div>
            <Toggle id="auto-enrich" checked={autoEnrich} onChange={setAutoEnrich} />
          </div>
          <div className="flex items-start gap-4 px-5 py-4">
            <div className="min-w-0 flex-1">
              <p className="text-[13px] font-semibold text-ink">
                Prevent contact duplication across team members
              </p>
              <p className="mt-1 text-[12px] leading-relaxed text-ink-soft">
                When enabled, AI agents will ensure the same lead is not imported into
                multiple team members&apos; contact lists within your organization.
              </p>
            </div>
            <Toggle id="prevent-dup" checked={preventDup} onChange={setPreventDup} />
          </div>
        </Card>
      </section>

      <div className="flex flex-wrap items-center gap-3 pb-4">
        <button
          type="submit"
          className="inline-flex min-h-11 items-center gap-2 rounded-full bg-leaf-600 px-5 text-[14px] font-medium text-white transition-colors outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2"
        >
          {savedFlash ? (
            <>
              <Check className="size-4" />
              Saved
            </>
          ) : (
            <>
              Save company settings
              <ArrowRight className="size-4" />
            </>
          )}
        </button>
        <p className="flex items-center gap-1.5 text-[12px] text-mist">
          <CircleAlert className="size-3.5" />
          Applies to AI messages for the whole workspace.
        </p>
      </div>
    </form>
  );
}
