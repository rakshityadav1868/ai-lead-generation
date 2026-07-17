"use client";

import { motion } from "framer-motion";
import {
  Bot,
  Radar,
  Bell,
  Zap,
  ArrowRight,
  Sparkles,
  TrendingUp,
} from "lucide-react";
import { Container } from "../ui/Container";
import { SectionHeading } from "../ui/SectionHeading";
import { Reveal } from "../ui/Reveal";
import { Button } from "../ui/Button";
import { viewportOnce, EASE } from "@/lib/motion";

const feed = [
  {
    time: "2m ago",
    icon: Zap,
    text: "Quantel raised new funding: auto-qualified, CTO identified, draft ready",
    tone: "text-amber-300",
  },
  {
    time: "38m ago",
    icon: Radar,
    text: "Bloomtree opened a US office, matching the expansion signal",
    tone: "text-leaf-300",
  },
  {
    time: "2h ago",
    icon: Bell,
    text: "Fernhill posted new sales roles: hiring signal triggered",
    tone: "text-violet-300",
  },
  {
    time: "5h ago",
    icon: Sparkles,
    text: "Multiple companies matched \"DACH · B2B SaaS\" strategy",
    tone: "text-leaf-300",
  },
];

export function LeadAgents() {
  const dashboardUrl =
    process.env.NEXT_PUBLIC_DASHBOARD_URL ?? "http://localhost:3001";

  return (
    <section
      id="agents"
      className="relative overflow-hidden bg-leaf-900 py-28 text-white"
    >
      {/* Ambient glows */}
      <div className="pointer-events-none absolute -top-40 left-1/4 size-[480px] rounded-full bg-leaf-500/20 blur-[140px]" />
      <div className="pointer-events-none absolute -right-32 bottom-0 size-[420px] rounded-full bg-violet-500/20 blur-[140px]" />
      <div className="dot-grid absolute inset-0 opacity-[0.12] invert" />

      <Container className="relative">
        <div className="grid items-center gap-14 lg:grid-cols-2">
          <div>
            <SectionHeading
              dark
              align="left"
              eyebrow={
                <>
                  <Bot className="size-3.5" /> Autonomous Lead Agents
                </>
              }
              title={
                <>
                  Your pipeline fills itself,{" "}
                  <span className="serif-accent text-leaf-300">
                    even while you sleep.
                  </span>
                </>
              }
              description="Toggle on a Lead Agent and Scout keeps watching the market for you. From new funding rounds, key hires, tech adoption, to product launches: the moment a company starts matching your ICP, it's discovered, enriched, qualified, and waiting in your inbox."
            />
            <Reveal delay={3} className="mt-8 flex flex-col gap-3 sm:flex-row">
              <Button size="lg" href={dashboardUrl}>
                Create your first agent
                <ArrowRight className="size-4" />
              </Button>
              <Button
                size="lg"
                variant="glass"
                href="#how-it-works"
                className="!border-white/20 !bg-white/10 !text-white hover:!bg-white/20"
              >
                See how agents work
              </Button>
            </Reveal>
            <Reveal delay={4} className="mt-10 grid grid-cols-1 gap-4 sm:grid-cols-3 sm:gap-6 border-t border-white/10 pt-8">
              {[
                ["Continuous", "Market monitoring around the clock"],
                ["Enriched", "Decision-maker details auto-identified"],
                ["Outreach-ready", "Drafts prepared instantly for review"],
              ].map(([title, label]) => (
                <div key={title}>
                  <p className="text-lg font-semibold text-leaf-300">
                    {title}
                  </p>
                  <p className="mt-1 text-sm text-white/60">{label}</p>
                </div>
              ))}
            </Reveal>
          </div>

          {/* Agent card mock */}
          <motion.div
            initial={{ opacity: 0, y: 40 }}
            whileInView={{ opacity: 1, y: 0 }}
            viewport={viewportOnce}
            transition={{ duration: 0.9, ease: EASE }}
            className="relative"
          >
            <div className="rounded-3xl border border-white/12 bg-white/[0.07] p-6 shadow-float backdrop-blur-xl">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-3">
                  <span className="flex size-11 items-center justify-center rounded-2xl bg-gradient-to-br from-leaf-400 to-leaf-600 shadow-[0_8px_24px_-8px_rgb(58_160_94/0.8)]">
                    <Bot className="size-5 text-white" />
                  </span>
                  <div>
                    <p className="text-[15px] font-semibold">
                      EU SaaS Expansion Agent
                    </p>
                    <p className="flex items-center gap-1.5 text-xs text-white/60">
                      <span className="relative flex size-1.5">
                        <span className="absolute inline-flex size-full animate-ping rounded-full bg-leaf-300 opacity-75" />
                        <span className="relative inline-flex size-1.5 rounded-full bg-leaf-400" />
                      </span>
                      Monitoring active targets
                    </p>
                  </div>
                </div>
                {/* Toggle */}
                <span className="flex h-7 w-12 items-center rounded-full bg-leaf-500 p-1">
                  <motion.span
                    className="size-5 rounded-full bg-white shadow"
                    initial={{ x: 0 }}
                    whileInView={{ x: 20 }}
                    viewport={viewportOnce}
                    transition={{ duration: 0.5, ease: EASE, delay: 0.6 }}
                  />
                </span>
              </div>

              <div className="mt-5 flex flex-wrap gap-1.5">
                {["B2B SaaS", "11-50 employees", "DACH + Nordics", "Funding events", "Sales hiring"].map((chip) => (
                  <span
                    key={chip}
                    className="rounded-full border border-white/15 bg-white/8 px-3 py-1 text-[11px] font-medium text-white/80"
                  >
                    {chip}
                  </span>
                ))}
              </div>

              <div className="mt-5 space-y-2">
                {feed.map((item, i) => (
                  <motion.div
                    key={item.text}
                    className="flex items-start gap-3 rounded-2xl border border-white/8 bg-white/[0.05] px-4 py-3"
                    initial={{ opacity: 0, x: 16 }}
                    whileInView={{ opacity: 1, x: 0 }}
                    viewport={viewportOnce}
                    transition={{ duration: 0.5, ease: EASE, delay: 0.3 + i * 0.12 }}
                  >
                    <item.icon className={`mt-0.5 size-4 shrink-0 ${item.tone}`} />
                    <p className="text-[13px] leading-snug text-white/85">
                      {item.text}
                    </p>
                    <span className="ml-auto shrink-0 text-[11px] text-white/40">
                      {item.time}
                    </span>
                  </motion.div>
                ))}
              </div>

              <div className="mt-5 flex items-center justify-between rounded-2xl bg-gradient-to-r from-leaf-500/20 to-violet-500/20 px-4 py-3">
                <span className="flex items-center gap-2 text-[13px] font-medium text-white/90">
                  <TrendingUp className="size-4 text-leaf-300" />
                  Qualified leads added this week
                </span>
                <ArrowRight className="size-4 text-white/60" />
              </div>
            </div>
          </motion.div>
        </div>
      </Container>
    </section>
  );
}
