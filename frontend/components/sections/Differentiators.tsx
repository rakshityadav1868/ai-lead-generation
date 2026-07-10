"use client";

import { motion } from "framer-motion";
import { X, Check, Database, Sparkles } from "lucide-react";
import { Container } from "../ui/Container";
import { SectionHeading } from "../ui/SectionHeading";
import { viewportOnce, EASE } from "@/lib/motion";

const oldWay = [
  "Buy a static database that's stale on arrival",
  "Write Boolean searches and export CSVs",
  "Opaque \"intent scores\" you can't verify",
  "Blast the same template to 5,000 contacts",
  "Re-do the whole process every quarter",
];

const scoutWay = [
  "A live engine that discovers companies as they start to fit",
  "One URL in — AI builds the strategy for you",
  "Plain-English reasoning with linked evidence for every lead",
  "Outreach written from each lead's actual context",
  "Agents keep the pipeline warm forever",
];

export function Differentiators() {
  return (
    <section className="relative overflow-hidden bg-paper py-28">
      <div className="dot-grid absolute inset-0 opacity-50" />
      <Container className="relative">
        <SectionHeading
          eyebrow="Why Scout"
          eyebrowTone="amber"
          title={
            <>
              Not a CRM. Not a database.{" "}
              <span className="serif-accent text-amber-600">An engine.</span>
            </>
          }
          description="Apollo and ZoomInfo sell you yesterday's data. Scout hunts for tomorrow's customers — and shows its work."
        />

        <div className="mt-16 grid gap-5 lg:grid-cols-2">
          <motion.div
            className="rounded-3xl border border-ink/8 bg-white/70 p-8"
            initial={{ opacity: 0, x: -28 }}
            whileInView={{ opacity: 1, x: 0 }}
            viewport={viewportOnce}
            transition={{ duration: 0.8, ease: EASE }}
          >
            <div className="flex items-center gap-3">
              <span className="flex size-10 items-center justify-center rounded-2xl bg-ink/6 text-mist">
                <Database className="size-4.5" />
              </span>
              <h3 className="text-lg font-semibold text-ink/60">
                The old playbook
              </h3>
            </div>
            <ul className="mt-6 space-y-3.5">
              {oldWay.map((item) => (
                <li key={item} className="flex items-start gap-3 text-[15px] text-mist">
                  <X className="mt-0.5 size-4 shrink-0 text-ink/25" />
                  {item}
                </li>
              ))}
            </ul>
          </motion.div>

          <motion.div
            className="relative overflow-hidden rounded-3xl border border-leaf-200 bg-white p-8 shadow-lift"
            initial={{ opacity: 0, x: 28 }}
            whileInView={{ opacity: 1, x: 0 }}
            viewport={viewportOnce}
            transition={{ duration: 0.8, ease: EASE, delay: 0.1 }}
          >
            <div className="flex items-center gap-3">
              <span className="flex size-10 items-center justify-center rounded-2xl bg-gradient-to-br from-leaf-400 to-leaf-600 text-white shadow-[0_8px_20px_-6px_rgb(46_138_79/0.5)]">
                <Sparkles className="size-4.5" />
              </span>
              <h3 className="text-lg font-semibold text-ink">The Scout way</h3>
            </div>
            <ul className="mt-6 space-y-3.5">
              {scoutWay.map((item) => (
                <li
                  key={item}
                  className="flex items-start gap-3 text-[15px] font-medium text-ink-soft"
                >
                  <Check className="mt-0.5 size-4 shrink-0 text-leaf-600" />
                  {item}
                </li>
              ))}
            </ul>
            <div className="pointer-events-none absolute -top-20 -right-20 size-48 rounded-full bg-leaf-100 blur-3xl" />
          </motion.div>
        </div>
      </Container>
    </section>
  );
}
