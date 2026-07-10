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
  "1,000 qualified leads / month",
  "3 autonomous Lead Agents",
  "AI qualification with reasoning",
  "Personalized outreach drafts",
  "All buying-signal sources",
  "Evidence links on every data point",
  "CRM & sequence integrations",
];

const smallPlans = [
  {
    name: "Starter",
    monthly: 49,
    blurb: "For solo founders validating outbound for the first time.",
    features: [
      "200 qualified leads / month",
      "1 campaign",
      "AI qualification with reasoning",
      "AI outreach drafts",
      "Email support",
    ],
  },
  {
    name: "Scale",
    monthly: 399,
    blurb: "For teams running outbound across multiple markets and segments.",
    features: [
      "Unlimited qualified leads",
      "Unlimited Lead Agents",
      "Multi-workspace & team roles",
      "API access & webhooks",
      "Dedicated success manager",
    ],
  },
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

        {/* Featured wide violet card — Growth */}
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
                <span className="rounded-full bg-white/15 px-3 py-1 text-[11px] font-semibold tracking-wide uppercase">
                  Most popular
                </span>
              </div>
              <p className="mt-3 max-w-sm text-[15px] leading-relaxed text-white/70">
                The full autonomous engine — discovery, people, qualification,
                and outreach for a growing GTM team.
              </p>
              <Price
                value={price(149) + (addon ? 20 : 0)}
                className="mt-10"
              />
              {annual && (
                <p className="mt-2 text-[13px] text-white/60">
                  Billed annually · ${(price(149) + (addon ? 20 : 0)) * 12}/year
                </p>
              )}
              <motion.a
                href="#"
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
              <div className="mt-7 flex items-center gap-4 rounded-2xl bg-paper px-5 py-4">
                <button
                  onClick={() => setAddon((v) => !v)}
                  aria-pressed={addon}
                  className={cn(
                    "flex h-7 w-12 shrink-0 cursor-pointer items-center rounded-full p-1 transition-colors",
                    addon ? "bg-violet-500" : "bg-ink/15"
                  )}
                >
                  <motion.span
                    className="size-5 rounded-full bg-white shadow"
                    animate={{ x: addon ? 20 : 0 }}
                    transition={{ duration: 0.3, ease: EASE }}
                  />
                </button>
                <div>
                  <p className="text-sm font-semibold text-ink">
                    Managed sending domain +$20/mo
                  </p>
                  <p className="text-[13px] text-mist">
                    Warmed inboxes and deliverability handled for you.
                  </p>
                </div>
              </div>
            </div>
          </div>
        </motion.div>

        {/* Starter & Scale */}
        <div className="mt-5 grid gap-5 lg:grid-cols-2">
          {smallPlans.map((plan, i) => (
            <motion.div
              key={plan.name}
              className="flex flex-col rounded-[32px] border border-ink/6 bg-white p-8 shadow-soft sm:p-9"
              initial={{ opacity: 0, y: 28 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={viewportOnce}
              transition={{ duration: 0.7, ease: EASE, delay: i * 0.1 }}
            >
              <h3 className="text-xl font-semibold tracking-tight text-ink">
                {plan.name}
              </h3>
              <p className="mt-2 text-[15px] leading-relaxed text-mist">
                {plan.blurb}
              </p>
              <Price value={price(plan.monthly)} className="mt-7 text-ink" />
              <ul className="mt-7 space-y-3">
                {plan.features.map((f) => (
                  <li key={f} className="flex items-start gap-2.5 text-sm text-ink-soft">
                    <CheckCircle2 className="mt-0.5 size-4 shrink-0 text-leaf-600" />
                    {f}
                  </li>
                ))}
              </ul>
              <a
                href="#"
                className="mt-8 inline-flex items-center justify-center rounded-full border border-ink/10 bg-cream px-7 py-3.5 text-sm font-semibold text-ink transition-colors hover:bg-paper"
              >
                Start Finding Leads
              </a>
            </motion.div>
          ))}
        </div>

        <Reveal delay={2} className="mt-10 text-center">
          <p className="text-sm text-mist">
            Need SSO, custom data residency, or 10+ seats?{" "}
            <a href="#" className="font-semibold text-violet-600 hover:text-violet-800">
              Talk to us about Enterprise →
            </a>
          </p>
        </Reveal>
      </Container>
    </section>
  );
}
