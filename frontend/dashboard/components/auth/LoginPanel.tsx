"use client";

// Sign-in panel UI. All Supabase calls happen in server actions
// (lib/auth/actions.ts); this component only renders forms and state.

import { useActionState, useState } from "react";
import Link from "next/link";
import { useFormStatus } from "react-dom";
import { ArrowRight, Eye, EyeOff, Loader2, Sparkles } from "lucide-react";
import {
  requestPasswordReset,
  signInWithGoogle,
  signInWithPassword,
  signUpWithPassword,
  type AuthFormState,
} from "@/lib/auth/actions";
import { cn } from "@/lib/cn";

type Mode = "signin" | "signup" | "reset";

const copy: Record<Mode, { heading: string; submit: string }> = {
  signin: { heading: "Welcome back", submit: "Sign in" },
  signup: { heading: "Create your account", submit: "Create account" },
  reset: { heading: "Reset your password", submit: "Send reset link" },
};

function GoogleIcon() {
  return (
    <svg className="size-5" viewBox="0 0 24 24" aria-hidden>
      <path
        fill="#4285F4"
        d="M23.52 12.27c0-.85-.08-1.67-.22-2.45H12v4.63h6.46a5.52 5.52 0 0 1-2.4 3.62v3h3.88c2.27-2.09 3.58-5.17 3.58-8.8Z"
      />
      <path
        fill="#34A853"
        d="M12 24c3.24 0 5.96-1.07 7.94-2.91l-3.88-3.01c-1.07.72-2.45 1.15-4.06 1.15-3.13 0-5.78-2.11-6.72-4.95H1.27v3.11A12 12 0 0 0 12 24Z"
      />
      <path
        fill="#FBBC05"
        d="M5.28 14.28a7.2 7.2 0 0 1 0-4.56V6.61H1.27a12 12 0 0 0 0 10.78l4.01-3.11Z"
      />
      <path
        fill="#EA4335"
        d="M12 4.77c1.76 0 3.34.61 4.59 1.8l3.44-3.44A11.98 11.98 0 0 0 1.27 6.61l4.01 3.11C6.22 6.88 8.87 4.77 12 4.77Z"
      />
    </svg>
  );
}

// Lives inside the Google form so useFormStatus sees its pending state.
function GoogleButton() {
  const { pending } = useFormStatus();
  return (
    <>
      <button
        type="submit"
        disabled={pending}
        className="flex h-12 w-full items-center justify-center gap-3 rounded-xl border border-ink/10 bg-white text-[15px] font-medium text-ink transition-colors outline-none hover:border-ink/25 hover:bg-cream focus-visible:ring-2 focus-visible:ring-leaf-500 disabled:opacity-70"
      >
        <GoogleIcon />
        Sign in with Google
      </button>
      {pending ? (
        <div
          role="status"
          className="fixed inset-0 z-50 flex flex-col items-center justify-center gap-4 bg-white/90 backdrop-blur-sm"
        >
          <Loader2 className="size-7 animate-spin text-leaf-600" aria-hidden />
          <p className="text-[15px] font-medium text-ink">Signing you in…</p>
        </div>
      ) : null}
    </>
  );
}

function SubmitButton({ label }: { label: string }) {
  const { pending } = useFormStatus();
  return (
    <button
      type="submit"
      disabled={pending}
      className="group flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-ink text-[15px] font-medium text-white transition-colors outline-none hover:bg-ink-soft focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2 disabled:opacity-70"
    >
      {pending ? (
        <Loader2 className="size-4 animate-spin" aria-hidden />
      ) : null}
      {label}
      {!pending ? (
        <ArrowRight
          className="size-4 transition-transform group-hover:translate-x-0.5"
          aria-hidden
        />
      ) : null}
    </button>
  );
}

export function LoginPanel({ configured }: { configured: boolean }) {
  const [mode, setMode] = useState<Mode>("signin");
  const [showPassword, setShowPassword] = useState(false);

  const passwordAction =
    mode === "signup" ? signUpWithPassword : signInWithPassword;
  const [state, formAction] = useActionState<AuthFormState, FormData>(
    mode === "reset" ? requestPasswordReset : passwordAction,
    null
  );

  const switchMode = (next: Mode) => {
    setMode(next);
    setShowPassword(false);
  };

  return (
    <div className="flex min-h-dvh flex-1 flex-col px-6 py-6 sm:px-10">
      {/* Header */}
      <header className="flex items-center justify-between">
        <Link
          href="/"
          className="flex items-center gap-2.5 rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-leaf-500"
        >
          <span className="flex size-8 items-center justify-center rounded-[10px] bg-leaf-700 text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.25)]">
            <Sparkles className="size-4" strokeWidth={2.2} aria-hidden />
          </span>
          <span className="font-display text-[17px] font-semibold tracking-[-0.01em] text-ink">
            Scout
          </span>
        </Link>
        <button
          type="button"
          onClick={() => switchMode(mode === "signup" ? "signin" : "signup")}
          className="rounded-lg px-2 py-1 text-[14px] font-medium text-ink outline-none hover:text-ink-soft focus-visible:ring-2 focus-visible:ring-leaf-500"
        >
          {mode === "signup" ? "Sign in" : "Sign up"}
        </button>
      </header>

      {/* Form */}
      <div className="flex flex-1 items-center justify-center py-12">
        <div className="w-full max-w-sm">
          <h1 className="font-display text-[36px] font-medium tracking-[-0.02em] text-ink sm:text-[40px]">
            {copy[mode].heading}
          </h1>

          <div className="mt-9 space-y-4">
            {mode !== "reset" ? (
              <>
                <form action={signInWithGoogle}>
                  <GoogleButton />
                </form>

                <div className="flex items-center gap-4 py-1" aria-hidden>
                  <span className="h-px flex-1 bg-ink/10" />
                  <span className="text-[13px] text-mist">or</span>
                  <span className="h-px flex-1 bg-ink/10" />
                </div>
              </>
            ) : (
              <p className="text-[14px] leading-relaxed text-ink-soft">
                Enter your email and we&rsquo;ll send you a link to reset your
                password.
              </p>
            )}

            <form action={formAction} className="space-y-4">
              <div>
                <label htmlFor="email" className="sr-only">
                  Email
                </label>
                <input
                  id="email"
                  name="email"
                  type="email"
                  required
                  autoComplete="email"
                  placeholder="Email"
                  className="h-12 w-full rounded-xl border border-ink/10 bg-white px-4 text-[15px] text-ink placeholder:text-mist outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
                />
              </div>

              {mode !== "reset" ? (
                <div className="relative">
                  <label htmlFor="password" className="sr-only">
                    Password
                  </label>
                  <input
                    id="password"
                    name="password"
                    type={showPassword ? "text" : "password"}
                    required
                    minLength={mode === "signup" ? 8 : undefined}
                    autoComplete={
                      mode === "signup" ? "new-password" : "current-password"
                    }
                    placeholder="Password"
                    className="h-12 w-full rounded-xl border border-ink/10 bg-white px-4 pr-12 text-[15px] text-ink placeholder:text-mist outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
                  />
                  <button
                    type="button"
                    onClick={() => setShowPassword(!showPassword)}
                    aria-label={showPassword ? "Hide password" : "Show password"}
                    className="absolute inset-y-0 right-0 flex w-12 items-center justify-center rounded-r-xl text-mist outline-none hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
                  >
                    {showPassword ? (
                      <EyeOff className="size-[18px]" aria-hidden />
                    ) : (
                      <Eye className="size-[18px]" aria-hidden />
                    )}
                  </button>
                </div>
              ) : null}

              {mode === "signin" ? (
                <div className="flex justify-end">
                  <button
                    type="button"
                    onClick={() => switchMode("reset")}
                    className="rounded text-[13px] font-medium text-ink-soft outline-none hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
                  >
                    Forgot password?
                  </button>
                </div>
              ) : null}

              {state?.error ? (
                <p role="alert" className="text-[13px] leading-snug text-[#b3261e]">
                  {state.error}
                </p>
              ) : null}
              {state?.message ? (
                <p role="status" className="text-[13px] leading-snug text-leaf-700">
                  {state.message}
                </p>
              ) : null}

              <SubmitButton label={copy[mode].submit} />
            </form>

            <p className="pt-3 text-center text-[14px] text-ink-soft">
              {mode === "signin" ? (
                <>
                  New to Scout?{" "}
                  <button
                    type="button"
                    onClick={() => switchMode("signup")}
                    className="rounded font-medium text-ink underline-offset-4 outline-none hover:underline focus-visible:ring-2 focus-visible:ring-leaf-500"
                  >
                    Create an account
                  </button>
                </>
              ) : (
                <>
                  Already have an account?{" "}
                  <button
                    type="button"
                    onClick={() => switchMode("signin")}
                    className="rounded font-medium text-ink underline-offset-4 outline-none hover:underline focus-visible:ring-2 focus-visible:ring-leaf-500"
                  >
                    Sign in
                  </button>
                </>
              )}
            </p>

            {!configured ? (
              <p
                className={cn(
                  "rounded-xl border border-amber-100 bg-amber-50 px-4 py-3",
                  "text-[13px] leading-relaxed text-amber-600"
                )}
              >
                Supabase isn&rsquo;t configured. In Vercel → Settings →
                Environment Variables add{" "}
                <code className="mx-1 font-mono text-[12px]">
                  NEXT_PUBLIC_SUPABASE_URL
                </code>{" "}
                and{" "}
                <code className="mx-1 font-mono text-[12px]">
                  NEXT_PUBLIC_SUPABASE_ANON_KEY
                </code>
                , then Redeploy.
              </p>
            ) : null}
          </div>
        </div>
      </div>

      {/* Footer */}
      <footer className="flex items-center justify-between text-[13px] text-mist">
        <p>© 2026 Scout</p>
        <div className="flex gap-6">
          <Link
            href="/privacy"
            className="rounded outline-none hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
          >
            Privacy
          </Link>
          <Link
            href="/terms"
            className="rounded outline-none hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
          >
            Terms
          </Link>
        </div>
      </footer>
    </div>
  );
}
