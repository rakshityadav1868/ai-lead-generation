"use client";

import { useState } from "react";
import { motion, AnimatePresence } from "framer-motion";
import { Plus } from "lucide-react";
import { Container } from "../ui/Container";
import { SectionHeading } from "../ui/SectionHeading";
import { Reveal } from "../ui/Reveal";
import { EASE } from "@/lib/motion";
import { cn } from "@/lib/cn";

const faqs = [
  {
    q: "How is Scout different from Apollo or ZoomInfo?",
    a: "Apollo and ZoomInfo are databases: you search static records that were true at some point. Scout is an engine: it understands your specific business from your website, then continuously discovers companies as they start matching your ICP, qualifies them with transparent AI reasoning, and writes context-aware outreach. You get a living pipeline, not an export.",
  },
  {
    q: "What do I need to get started?",
    a: "Just your company's website URL. Scout analyzes it to build your business profile, which includes products, ICP, personas, competitors, and technologies. You review the profile, answer a few campaign questions (industries, company size, countries, signals, decision-maker roles), and discovery starts immediately.",
  },
  {
    q: "Where does the data come from?",
    a: "Scout discovers companies from LinkedIn, company websites, hiring boards, funding announcements, technology signals, and other public sources. Every data point (company property, title, or buying signal) includes a clickable evidence link to the exact source where it was found.",
  },
  {
    q: "How does AI qualification work? Can I trust it?",
    a: "No black-box scores. Every lead comes with a plain-English explanation, like \"Matches ICP: 11–50 employees, B2B SaaS, currently hiring React developers.\" Disqualifications are explained the same way, and you can override any decision with one click.",
  },
  {
    q: "What exactly is a Lead Agent?",
    a: "A Lead Agent is a continuous monitor you configure once and leave running. It watches the market for your ICP (new companies, funding rounds, key hires, tech adoption) and automatically discovers, enriches, and qualifies new leads, notifying you in your unified inbox.",
  },
  {
    q: "Does Scout send emails for me?",
    a: "Scout generates personalized outreach drafts that you review, edit, or regenerate in a live editor. When you approve, push them to your CRM or email sequence tool. With the managed sending add-on, we handle warmed inboxes and deliverability too.",
  },
  {
    q: "Is this GDPR compliant?",
    a: "Yes. Scout only processes publicly available business data, honors data-subject requests, and our enrichment pipeline is GDPR-aware by design. Infrastructure is SOC 2 Type II certified.",
  },
  {
    q: "Can I try it before paying?",
    a: "Yes, every account starts with 50 free qualified leads, no credit card required. Most teams see their first qualified leads within minutes of connecting their website.",
  },
];

function FaqItem({ q, a }: { q: string; a: string }) {
  const [open, setOpen] = useState(false);
  return (
    <div className="overflow-hidden rounded-2xl border border-ink/6 bg-white shadow-soft">
      <button
        onClick={() => setOpen((v) => !v)}
        className="flex w-full cursor-pointer items-center justify-between gap-4 px-6 py-5 text-left"
        aria-expanded={open}
      >
        <span className="text-[15.5px] font-semibold tracking-tight text-ink">
          {q}
        </span>
        <motion.span
          animate={{ rotate: open ? 45 : 0 }}
          transition={{ duration: 0.3, ease: EASE }}
          className={cn(
            "flex size-8 shrink-0 items-center justify-center rounded-full border transition-colors",
            open
              ? "border-leaf-200 bg-leaf-50 text-leaf-700"
              : "border-ink/8 text-mist"
          )}
        >
          <Plus className="size-4" />
        </motion.span>
      </button>
      <AnimatePresence initial={false}>
        {open && (
          <motion.div
            initial={{ height: 0, opacity: 0 }}
            animate={{ height: "auto", opacity: 1 }}
            exit={{ height: 0, opacity: 0 }}
            transition={{ duration: 0.4, ease: EASE }}
          >
            <p className="px-6 pb-6 text-[15px] leading-relaxed text-mist">
              {a}
            </p>
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}

export function FAQ() {
  return (
    <section id="faq" className="bg-cream py-28">
      <Container className="max-w-3xl">
        <SectionHeading
          eyebrow="FAQ"
          title={
            <>
              Questions?{" "}
              <span className="serif-accent text-leaf-700">Answered.</span>
            </>
          }
        />
        <div className="mt-14 flex flex-col gap-3">
          {faqs.map((faq, i) => (
            <Reveal key={faq.q} delay={i % 4}>
              <FaqItem q={faq.q} a={faq.a} />
            </Reveal>
          ))}
        </div>
      </Container>
    </section>
  );
}
