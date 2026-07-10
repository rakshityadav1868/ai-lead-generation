"use client";

import { motion } from "framer-motion";
import {
  Brain,
  Link2,
  MessageSquareText,
  Zap,
  RefreshCcw,
  ShieldCheck,
} from "lucide-react";
import { Container } from "../ui/Container";
import { SectionHeading } from "../ui/SectionHeading";
import { viewportOnce, EASE } from "@/lib/motion";
import { cn } from "@/lib/cn";

const features = [
  {
    icon: Brain,
    title: "Zero-configuration intelligence",
    body: "No Boolean strings, no prompt engineering, no CSV uploads. Scout reads your website and extracts your entire go-to-market context automatically.",
    span: "lg:col-span-2",
    tone: "leaf",
  },
  {
    icon: Link2,
    title: "Evidence-backed data",
    body: "Every company property, title, and buying signal links to the exact source it was found on. Verify anything in one click.",
    span: "",
    tone: "violet",
  },
  {
    icon: Zap,
    title: "Real-time buying signals",
    body: "Funding rounds, hiring sprees, tech adoption, product launches — catch companies in the window when they're actually ready to buy.",
    span: "",
    tone: "amber",
  },
  {
    icon: MessageSquareText,
    title: "Outreach with context",
    body: "Drafts built from each lead's business, stack, signals, and role — messages that read like an SDR spent an hour on research.",
    span: "",
    tone: "violet",
  },
  {
    icon: RefreshCcw,
    title: "A pipeline that never goes stale",
    body: "Static lists decay from day one. Scout's continuous agents keep discovering, re-checking, and re-qualifying so your pipeline reflects the market as it is today — not last quarter.",
    span: "lg:col-span-2",
    tone: "leaf",
  },
] as const;

const tones = {
  leaf: "bg-leaf-50 text-leaf-700 border-leaf-100",
  violet: "bg-violet-50 text-violet-600 border-violet-100",
  amber: "bg-amber-50 text-amber-600 border-amber-100",
};

export function Features() {
  return (
    <section className="bg-cream py-28">
      <Container>
        <SectionHeading
          eyebrow="Features"
          title={
            <>
              Everything a 10-person SDR team does.{" "}
              <span className="serif-accent text-leaf-700">On autopilot.</span>
            </>
          }
          description="Built for founders and GTM teams who'd rather talk to qualified buyers than build lists."
        />

        <div className="mt-16 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
          {features.map((f, i) => (
            <motion.div
              key={f.title}
              className={cn(
                "group relative overflow-hidden rounded-3xl border border-ink/6 bg-white p-7 shadow-soft transition-shadow duration-300 hover:shadow-lift",
                f.span
              )}
              initial={{ opacity: 0, y: 28 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={viewportOnce}
              transition={{ duration: 0.7, ease: EASE, delay: (i % 3) * 0.1 }}
            >
              <span
                className={cn(
                  "flex size-11 items-center justify-center rounded-2xl border",
                  tones[f.tone]
                )}
              >
                <f.icon className="size-5" />
              </span>
              <h3 className="mt-5 text-lg font-semibold tracking-tight text-ink">
                {f.title}
              </h3>
              <p className="mt-2 max-w-md text-[15px] leading-relaxed text-mist">
                {f.body}
              </p>
              <div className="pointer-events-none absolute -right-16 -bottom-16 size-40 rounded-full bg-gradient-to-br from-leaf-50 to-violet-50 opacity-0 blur-2xl transition-opacity duration-500 group-hover:opacity-100" />
            </motion.div>
          ))}

          {/* Security card */}
          <motion.div
            className="relative overflow-hidden rounded-3xl border border-ink/6 bg-ink p-7 text-white shadow-soft"
            initial={{ opacity: 0, y: 28 }}
            whileInView={{ opacity: 1, y: 0 }}
            viewport={viewportOnce}
            transition={{ duration: 0.7, ease: EASE, delay: 0.2 }}
          >
            <span className="flex size-11 items-center justify-center rounded-2xl border border-white/15 bg-white/10">
              <ShieldCheck className="size-5 text-leaf-300" />
            </span>
            <h3 className="mt-5 text-lg font-semibold tracking-tight">
              Compliant by design
            </h3>
            <p className="mt-2 text-[15px] leading-relaxed text-white/65">
              Public-data sources only, GDPR-aware enrichment, and SOC 2 Type II
              infrastructure.
            </p>
            <div className="pointer-events-none absolute -right-12 -bottom-12 size-36 rounded-full bg-leaf-500/30 blur-3xl" />
          </motion.div>
        </div>
      </Container>
    </section>
  );
}
