"use client";

import { useState, useTransition } from "react";
import { useRouter } from "next/navigation";
import { connectLinkedin } from "@/lib/onboarding/actions";
import {
  ErrorNote,
  NextButton,
  StepCard,
  StepHeading,
  TextField,
  FieldLabel,
} from "./primitives";
import { Linkedin, ShieldCheck } from "lucide-react";

export function LinkedinStep({
  initialEmail,
}: {
  initialEmail: string;
}) {
  const router = useRouter();
  const [email, setEmail] = useState(initialEmail || "");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const [pending, startTransition] = useTransition();

  const handleConnect = () => {
    setError("");
    if (!email.trim()) {
      setError("Please enter your LinkedIn email address.");
      return;
    }
    if (!password.trim()) {
      setError("Please enter your LinkedIn password.");
      return;
    }
    startTransition(async () => {
      const res = await connectLinkedin(email.trim(), password.trim());
      if (res.error) {
        setError(res.error);
        return;
      }
      router.push("/onboarding/discovery");
    });
  };

  return (
    <div className="space-y-8">
      <StepHeading
        eyebrow="Step 5 of 7"
        title={
          <>
            Connect your <em className="serif-accent text-leaf-700">LinkedIn account</em>
          </>
        }
        lede="Scout uses your LinkedIn account to query matching leads via secure cloud APIs — no local browser required."
      />

      <StepCard className="space-y-6 relative overflow-hidden">
        {/* Header */}
        <div className="flex items-center justify-between border-b border-ink/5 pb-5">
          <div className="flex items-center gap-3">
            <div className="flex size-11 items-center justify-center rounded-xl bg-leaf-500/10 text-leaf-700">
              <Linkedin className="size-6 text-leaf-700" />
            </div>
            <div>
              <p className="text-[14px] font-semibold text-ink">LinkedIn Credentials</p>
              <p className="text-[12px] text-ink-soft mt-0.5">
                Passwords are fully encrypted prior to database storage.
              </p>
            </div>
          </div>
          <div className="flex items-center gap-1.5 rounded-full bg-emerald-50 px-3 py-1 text-[11px] font-medium text-emerald-700">
            <ShieldCheck className="size-3.5" />
            AES-256 Protected
          </div>
        </div>

        {/* Form Inputs */}
        <div className="space-y-4">
          <div>
            <FieldLabel htmlFor="li-email">LinkedIn Email</FieldLabel>
            <TextField
              id="li-email"
              type="email"
              placeholder="you@company.com"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              disabled={pending}
            />
          </div>

          <div>
            <FieldLabel htmlFor="li-pass">LinkedIn Password</FieldLabel>
            <TextField
              id="li-pass"
              type="password"
              placeholder="••••••••"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              disabled={pending}
            />
          </div>
        </div>

        <ErrorNote message={error} />

        {/* Navigation */}
        <div className="flex justify-between items-center pt-2">
          <button
            type="button"
            onClick={() => router.push("/onboarding/plan")}
            className="text-[13px] font-medium text-mist hover:text-ink outline-none"
            disabled={pending}
          >
            Back to plan
          </button>
          <NextButton
            label="Connect & start discovery"
            pending={pending}
            onClick={handleConnect}
          />
        </div>
      </StepCard>
    </div>
  );
}
