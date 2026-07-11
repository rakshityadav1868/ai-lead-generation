"use client";

// Wizard rail — reflects the six onboarding stages. The current stage comes
// from the URL; completion state comes from the database via the layout.

import { usePathname } from "next/navigation";
import { Check } from "lucide-react";
import { cn } from "@/lib/cn";

const STEPS = [
  { slug: "business", label: "Business" },
  { slug: "goals", label: "Goals" },
  { slug: "icp", label: "ICP" },
  { slug: "plan", label: "Plan" },
  { slug: "linkedin", label: "LinkedIn" },
  { slug: "discovery", label: "Discovery" },
  { slug: "launch", label: "Launch" },
] as const;

export function Stepper({ reachedIndex }: { reachedIndex: number }) {
  const pathname = usePathname();
  const activeIndex = STEPS.findIndex((s) => pathname.includes(`/${s.slug}`));

  return (
    <nav aria-label="Onboarding steps" className="overflow-x-auto">
      <ol className="flex min-w-max items-center gap-1 sm:gap-2">
        {STEPS.map((step, i) => {
          const isActive = i === activeIndex;
          const isDone = i < reachedIndex && !isActive;
          return (
            <li key={step.slug} className="flex items-center gap-1 sm:gap-2">
              {i > 0 ? (
                <span
                  aria-hidden
                  className={cn(
                    "h-px w-4 sm:w-7",
                    i <= reachedIndex ? "bg-leaf-400" : "bg-ink/15"
                  )}
                />
              ) : null}
              <span
                aria-current={isActive ? "step" : undefined}
                className={cn(
                  "flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[12px] font-medium sm:px-3",
                  isActive && "bg-ink text-white",
                  isDone && "text-leaf-700",
                  !isActive && !isDone && "text-mist"
                )}
              >
                {isDone ? (
                  <Check className="size-3.5" strokeWidth={3} aria-hidden />
                ) : (
                  <span className="tabular-nums">{i + 1}</span>
                )}
                {step.label}
              </span>
            </li>
          );
        })}
      </ol>
    </nav>
  );
}
