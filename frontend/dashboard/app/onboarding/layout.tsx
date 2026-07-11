import { redirect } from "next/navigation";
import Link from "next/link";
import { Sparkles } from "lucide-react";
import { Stepper } from "@/components/onboarding/Stepper";
import { getOnboardingContext, setOnboardingStep, stepIndex } from "@/lib/onboarding/state";
import { signOut } from "@/lib/auth/actions";

const STEPS_WITH_LEADS = new Set(["discovery", "launch"]);

// Onboarding shell — a calm, focused wizard frame in the Scout visual
// language: cream field, soft leaf wash, single centered column.
export default async function OnboardingLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const ctx = await getOnboardingContext();
  if (!ctx) redirect("/");

  if (!ctx.completed && STEPS_WITH_LEADS.has(ctx.currentStep)) {
    await setOnboardingStep(ctx.dbUserId, "done");
    redirect("/dashboard?resume=1");
  }

  return (
    <div className="relative min-h-dvh bg-cream">
      {/* Background wash — matches the landing/login art direction. */}
      <div
        aria-hidden
        className="pointer-events-none absolute inset-x-0 top-0 h-[420px]"
        style={{
          background:
            "radial-gradient(90rem 26rem at 50% -8rem, rgb(217 238 221 / 0.55), transparent 70%)",
        }}
      />
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0 opacity-[0.35]"
        style={{
          backgroundImage:
            "radial-gradient(rgb(23 32 26 / 0.055) 1px, transparent 1px)",
          backgroundSize: "22px 22px",
          maskImage:
            "linear-gradient(to bottom, black, transparent 55%)",
          WebkitMaskImage:
            "linear-gradient(to bottom, black, transparent 55%)",
        }}
      />

      <div className="relative mx-auto flex min-h-dvh w-full max-w-3xl flex-col px-5 py-6 sm:px-8">
        <header className="flex items-center justify-between gap-4">
          <Link
            href="/onboarding"
            className="flex items-center gap-2.5 rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-leaf-500"
          >
            <span className="flex size-8 items-center justify-center rounded-[10px] bg-leaf-700 text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.25)]">
              <Sparkles className="size-4" strokeWidth={2.2} aria-hidden />
            </span>
            <span className="font-display text-[17px] font-semibold tracking-[-0.01em] text-ink">
              Scout
            </span>
          </Link>
          <form action={signOut}>
            <button
              type="submit"
              className="rounded-lg px-2 py-1 text-[13px] font-medium text-mist outline-none hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
            >
              Sign out
            </button>
          </form>
        </header>

        <div className="mt-8">
          <Stepper reachedIndex={stepIndex(ctx.currentStep)} />
        </div>

        <main className="flex-1 py-8">{children}</main>

        <footer className="pt-6 text-[12px] text-mist">
          Setting up your autonomous sales agent — every step is saved as you
          go.
        </footer>
      </div>
    </div>
  );
}
