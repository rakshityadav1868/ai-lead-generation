"use client";

import { useState } from "react";
import { motion, AnimatePresence } from "framer-motion";
import { CheckCircle2, Sparkles } from "lucide-react";
import { Container } from "../ui/Container";
import { SectionHeading } from "../ui/SectionHeading";
import { Reveal } from "../ui/Reveal";
import { viewportOnce, EASE } from "@/lib/motion";
import { cn } from "@/lib/cn";

const growthFeatures = [
  "Unlimited company discovery",
  "1 Linkedin Account",
  "50 leads per day",
  "AI qualification with reasoning",
  "Personalized outreach drafts",
  "All buying-signal sources",
  "Evidence links on every data point",
  "1 campaign",
];


function Price({
  value,
  suffix = "/ per month",
  className,
}: {
  value: number;
  suffix?: string;
  className?: string;
}) {
  return (
    <div className={cn("flex items-baseline gap-2", className)}>
      <AnimatePresence mode="popLayout" initial={false}>
        <motion.span
          key={value}
          className="font-serif text-6xl tracking-tight"
          initial={{ opacity: 0, y: 12 }}
          animate={{ opacity: 1, y: 0 }}
          exit={{ opacity: 0, y: -12 }}
          transition={{ duration: 0.35, ease: EASE }}
        >
          ${value}
        </motion.span>
      </AnimatePresence>
      <span className="text-sm opacity-70">{suffix}</span>
    </div>
  );
}

export function Pricing() {
  const [annual, setAnnual] = useState(true);
  const [addon, setAddon] = useState(false);
  const price = (m: number) => (annual ? Math.round(m * 0.8) : m);

  const dashboardUrl =
    process.env.NEXT_PUBLIC_DASHBOARD_URL ?? "http://localhost:3001";

  return (
    <section id="pricing" className="bg-paper py-28">
      <Container>
        <SectionHeading
          eyebrow="Pricing"
          eyebrowTone="violet"
          title={
            <>
              Less than one bad hire.{" "}
              <span className="serif-accent text-violet-600">
                Infinitely more pipeline.
              </span>
            </>
          }
          description="Start free with 50 leads. Upgrade when the pipeline speaks for itself."
        />

        {/* Billing toggle */}
        <Reveal delay={2} className="mt-10 flex justify-center">
          <div className="flex items-center gap-1 rounded-full border border-ink/8 bg-white p-1.5 shadow-soft">
            {[
              { label: "Monthly", value: false },
              { label: "Annual · save 20%", value: true },
            ].map((opt) => (
              <button
                key={opt.label}
                onClick={() => setAnnual(opt.value)}
                className={cn(
                  "relative cursor-pointer rounded-full px-5 py-2 text-sm font-medium transition-colors",
                  annual === opt.value ? "text-white" : "text-mist hover:text-ink"
                )}
              >
                {annual === opt.value && (
                  <motion.span
                    layoutId="billing-pill"
                    className="absolute inset-0 rounded-full bg-ink"
                    transition={{ duration: 0.4, ease: EASE }}
                  />
                )}
                <span className="relative">{opt.label}</span>
              </button>
            ))}
          </div>
        </Reveal>

        {/* Featured wide violet card - Growth */}
        <motion.div
          className="mt-12 overflow-hidden rounded-[32px] bg-gradient-to-br from-violet-500 to-violet-800 p-8 text-white shadow-float sm:p-10"
          initial={{ opacity: 0, y: 36 }}
          whileInView={{ opacity: 1, y: 0 }}
          viewport={viewportOnce}
          transition={{ duration: 0.9, ease: EASE }}
        >
          <div className="grid gap-10 lg:grid-cols-[1fr_1.15fr]">
            {/* Left: plan + price + CTA */}
            <div className="flex flex-col">
              <div className="flex items-center gap-2.5">
                <Sparkles className="size-5 text-violet-200" />
                <h3 className="text-2xl font-semibold tracking-tight">Growth</h3>
                
              </div>
              <p className="mt-3 max-w-sm text-[15px] leading-relaxed text-white/70">
                The full autonomous engine covering discovery, people, qualification,
                and outreach for a growing GTM team.
              </p>
              <Price
                value={price(29) + (addon ? 20 : 0)}
                className="mt-10"
              />
              {annual && (
                <p className="mt-2 text-[13px] text-white/60">
                  Billed annually · ${(price(29) + (addon ? 20 : 0)) * 12}/year
                </p>
              )}
              <motion.a
                href={dashboardUrl}
                whileTap={{ scale: 0.98 }}
                className="mt-auto inline-flex w-full items-center justify-center rounded-full bg-white px-8 py-4 pt-10 text-[15px] font-semibold text-violet-800 shadow-lift transition-colors hover:bg-violet-50 sm:pt-4 lg:w-auto lg:self-start"
              >
                Start Finding Leads
              </motion.a>
            </div>

            {/* Right: white features panel */}
            <div className="rounded-3xl bg-white p-7 text-ink shadow-lift sm:p-8">
              <p className="text-[15px] font-semibold">Everything included:</p>
              <ul className="mt-5 grid gap-x-6 gap-y-3.5 sm:grid-cols-2">
                {growthFeatures.map((f) => (
                  <li key={f} className="flex items-start gap-2.5 text-sm text-ink-soft">
                    <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-violet-500" />
                    {f}
                  </li>
                ))}
              </ul>

              {/* Add-on toggle row */}
              
            </div>
          </div>
        </motion.div>


        
      </Container>
    </section>
  );
}
