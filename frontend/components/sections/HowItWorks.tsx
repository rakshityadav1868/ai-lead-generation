"use client";

import { motion } from "framer-motion";
import {
  Globe,
  SlidersHorizontal,
  Radar,
  Users,
  BadgeCheck,
  PenLine,
} from "lucide-react";
import { Container } from "../ui/Container";
import { SectionHeading } from "../ui/SectionHeading";
import { Reveal } from "../ui/Reveal";
import { viewportOnce, EASE } from "@/lib/motion";

const steps = [
  {
    icon: Globe,
    tone: "leaf",
    step: "01 · Website",
    title: "Paste your website. Scout learns your business.",
    body: "Our AI reads your site and builds a full business profile — products, ICP, buyer personas, competitors, technologies, and value proposition. Review it, tweak it, approve it.",
    visual: (
      <div className="flex flex-col gap-2">
        <div className="flex items-center gap-2 rounded-xl border border-ink/8 bg-white px-3.5 py-2.5 shadow-soft">
          <Globe className="size-3.5 text-leaf-600" />
          <span className="font-mono text-xs text-ink-soft">acme.com</span>
          <span className="ml-auto rounded-full bg-leaf-600 px-2.5 py-0.5 text-[10px] font-semibold text-white">
            Analyze
          </span>
        </div>
        <div className="grid grid-cols-2 gap-2">
          {["B2B SaaS · DevTools", "ICP: 11–200 eng teams", "Sells to: CTOs, VPs Eng", "vs. Legacy CI vendors"].map((chip) => (
            <span
              key={chip}
              className="truncate rounded-lg bg-leaf-50 px-2.5 py-1.5 text-[11px] font-medium text-leaf-700"
            >
              {chip}
            </span>
          ))}
        </div>
      </div>
    ),
  },
  {
    icon: SlidersHorizontal,
    tone: "violet",
    step: "02 · Campaign",
    title: "Answer a few questions. We build the strategy.",
    body: "Pick industries, company size, countries, buying signals, and the decision makers you want. Scout turns it into an intelligent search strategy — no Boolean strings, no prompts.",
    visual: (
      <div className="flex flex-wrap gap-1.5">
        {["SaaS", "Fintech", "11–50 employees", "🇺🇸 US", "🇩🇪 DACH", "Recently funded", "Hiring sales", "CTO / VP Eng"].map((chip, i) => (
          <span
            key={chip}
            className={`rounded-full px-3 py-1.5 text-[11px] font-medium ${
              i % 3 === 0
                ? "bg-violet-100 text-violet-600"
                : "border border-ink/8 bg-white text-ink-soft"
            }`}
          >
            {chip}
          </span>
        ))}
      </div>
    ),
  },
  {
    icon: Radar,
    tone: "amber",
    step: "03 · Discovery",
    title: "Companies stream in — continuously.",
    body: "Scout scans LinkedIn, websites, hiring boards, funding events, and technology signals to surface companies that actually match, each with clickable evidence for every data point.",
    visual: (
      <div className="flex flex-col gap-1.5">
        {[
          ["Driftstack", "Adopted Kubernetes", "88%"],
          ["Fernhill", "Hiring 3 AEs", "86%"],
          ["Quantel", "Raised $8M seed", "92%"],
        ].map(([name, signal, fit]) => (
          <div
            key={name}
            className="flex items-center gap-2 rounded-xl border border-ink/6 bg-white px-3 py-2"
          >
            <span className="size-5 rounded-md bg-amber-100" />
            <span className="text-[12px] font-semibold text-ink">{name}</span>
            <span className="truncate text-[11px] text-mist">{signal}</span>
            <span className="ml-auto rounded-full bg-leaf-50 px-2 py-0.5 text-[10px] font-bold text-leaf-700">
              {fit}
            </span>
          </div>
        ))}
      </div>
    ),
  },
  {
    icon: Users,
    tone: "leaf",
    step: "04 · People",
    title: "The right people, not just companies.",
    body: "For every qualified company, Scout finds the decision makers who match your persona — title, location, LinkedIn, and the evidence for why they're the one to talk to.",
    visual: (
      <div className="flex flex-col gap-1.5">
        {[
          ["MK", "Maya Krishnan", "CTO · Northwind Labs"],
          ["JR", "Jonas Reiter", "VP Engineering · Corely"],
        ].map(([initials, name, role]) => (
          <div
            key={name}
            className="flex items-center gap-2.5 rounded-xl border border-ink/6 bg-white px-3 py-2"
          >
            <span className="flex size-7 items-center justify-center rounded-full bg-gradient-to-br from-leaf-200 to-leaf-400 text-[10px] font-bold text-leaf-900">
              {initials}
            </span>
            <div className="min-w-0">
              <p className="text-[12px] font-semibold text-ink">{name}</p>
              <p className="truncate text-[11px] text-mist">{role}</p>
            </div>
            <span className="ml-auto rounded-full bg-violet-100 px-2 py-0.5 text-[10px] font-semibold text-violet-600">
              Persona match
            </span>
          </div>
        ))}
      </div>
    ),
  },
  {
    icon: BadgeCheck,
    tone: "violet",
    step: "05 · Qualification",
    title: "Every lead qualified — with reasons, not scores.",
    body: "No black-box scoring. Scout explains in plain English why each lead fits or doesn't, and you can override any decision. Trust what you can verify.",
    visual: (
      <div className="rounded-xl border border-leaf-200 bg-leaf-50 p-3">
        <span className="rounded-full bg-leaf-600 px-2.5 py-0.5 text-[10px] font-bold text-white">
          QUALIFIED
        </span>
        <p className="mt-2 text-[12px] leading-relaxed text-leaf-900">
          "Matches ICP: 11–50 employees, B2B SaaS, currently hiring React
          developers, raised Series A three weeks ago."
        </p>
      </div>
    ),
  },
  {
    icon: PenLine,
    tone: "amber",
    step: "06 · AI Outreach",
    title: "Outreach that sounds like you did the research.",
    body: "Personalized drafts built from the lead's business context, tech stack, buying signals, and role. Edit, regenerate, and push to your CRM or sequence tool.",
    visual: (
      <div className="rounded-xl border border-ink/8 bg-white p-3.5">
        <p className="text-[12px] leading-relaxed text-ink-soft">
          "Hi Maya — congrats on the Series A. Scaling from 12 to 40 engineers
          usually breaks manual prospecting first…"
        </p>
        <div className="mt-2.5 flex gap-1.5">
          <span className="rounded-full bg-ink px-2.5 py-1 text-[10px] font-semibold text-white">
            Send to CRM
          </span>
          <span className="rounded-full border border-ink/10 px-2.5 py-1 text-[10px] text-mist">
            Regenerate
          </span>
        </div>
      </div>
    ),
  },
];

const toneStyles: Record<string, string> = {
  leaf: "bg-leaf-50 text-leaf-700 border-leaf-100",
  violet: "bg-violet-50 text-violet-600 border-violet-100",
  amber: "bg-amber-50 text-amber-600 border-amber-100",
};

export function HowItWorks() {
  return (
    <section id="how-it-works" className="bg-cream py-28">
      <Container>
        <SectionHeading
          eyebrow="How it works"
          title={
            <>
              From website to warm pipeline{" "}
              <span className="serif-accent text-leaf-700">in minutes.</span>
            </>
          }
          description="One URL in, qualified conversations out. Six stages, fully automated — and transparent at every step."
        />

        <div className="mt-16 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
          {steps.map((step, i) => (
            <motion.div
              key={step.step}
              className="group flex flex-col rounded-3xl border border-ink/6 bg-white p-6 shadow-soft transition-shadow duration-300 hover:shadow-lift"
              initial={{ opacity: 0, y: 28 }}
              whileInView={{ opacity: 1, y: 0 }}
              viewport={viewportOnce}
              transition={{ duration: 0.7, ease: EASE, delay: (i % 3) * 0.1 }}
            >
              <div className="flex items-center justify-between">
                <span
                  className={`flex size-10 items-center justify-center rounded-2xl border ${toneStyles[step.tone]}`}
                >
                  <step.icon className="size-4.5" />
                </span>
                <span className="font-mono text-[11px] font-medium tracking-widest text-mist uppercase">
                  {step.step}
                </span>
              </div>
              <h3 className="mt-5 text-[17px] leading-snug font-semibold tracking-tight text-ink">
                {step.title}
              </h3>
              <p className="mt-2 text-sm leading-relaxed text-mist">
                {step.body}
              </p>
              <div className="mt-5 rounded-2xl bg-paper/70 p-3">
                {step.visual}
              </div>
            </motion.div>
          ))}
        </div>
      </Container>
    </section>
  );
}
