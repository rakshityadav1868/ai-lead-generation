"use client";

import { useEffect, useState } from "react";
import { motion, AnimatePresence } from "framer-motion";
import {
  LayoutGrid,
  Radar,
  Users,
  Inbox,
  Bot,
  Search,
  Bell,
  Sparkles,
  TrendingUp,
  CheckCircle2,
} from "lucide-react";
import { LogoMark } from "../ui/Logo";
import { EASE } from "@/lib/motion";
import { cn } from "@/lib/cn";

type Company = {
  name: string;
  domain: string;
  initial: string;
  hue: string;
  signal: string;
  fit: number;
  region: string;
};

const COMPANIES: Company[] = [
  { name: "Northwind Labs", domain: "northwind.io", initial: "N", hue: "bg-violet-100 text-violet-600", signal: "Raised $12M Series A", fit: 94, region: "Berlin, DE" },
  { name: "Corely", domain: "corely.com", initial: "C", hue: "bg-leaf-100 text-leaf-700", signal: "Hiring 4 SDRs", fit: 91, region: "Austin, US" },
  { name: "Driftstack", domain: "driftstack.dev", initial: "D", hue: "bg-amber-100 text-amber-600", signal: "Adopted Snowflake", fit: 88, region: "London, UK" },
  { name: "Fernhill Systems", domain: "fernhill.co", initial: "F", hue: "bg-leaf-100 text-leaf-700", signal: "Launched new product", fit: 86, region: "Toronto, CA" },
  { name: "Quantel", domain: "quantel.ai", initial: "Q", hue: "bg-violet-100 text-violet-600", signal: "Migrating to AWS", fit: 90, region: "Paris, FR" },
  { name: "Bloomtree", domain: "bloomtree.app", initial: "B", hue: "bg-amber-100 text-amber-600", signal: "Opened US office", fit: 84, region: "Sydney, AU" },
];

const sidebar = [
  { icon: LayoutGrid, label: "Dashboard", active: true },
  { icon: Radar, label: "Discovery" },
  { icon: Users, label: "People" },
  { icon: Inbox, label: "Unified Inbox" },
  { icon: Bot, label: "Lead Agents" },
];

function StatCard({
  label,
  value,
  delta,
}: {
  label: string;
  value: string;
  delta: string;
}) {
  return (
    <div className="rounded-2xl border border-ink/6 bg-white p-4">
      <p className="text-[11px] font-medium tracking-wide text-mist">{label}</p>
      <div className="mt-1.5 flex items-baseline gap-2">
        <span className="text-xl font-semibold tracking-tight text-ink">
          {value}
        </span>
        <span className="flex items-center gap-0.5 text-[11px] font-semibold text-leaf-600">
          <TrendingUp className="size-3" />
          {delta}
        </span>
      </div>
    </div>
  );
}

type FeedRow = Company & { id: number };

export function HeroDashboard() {
  const [rows, setRows] = useState<FeedRow[]>(
    COMPANIES.slice(0, 5).map((c, i) => ({ ...c, id: i }))
  );

  useEffect(() => {
    let i = 5;
    const id = setInterval(() => {
      setRows((prev) => {
        const next = [
          { ...COMPANIES[i % COMPANIES.length], id: i },
          ...prev.slice(0, 4),
        ];
        i += 1;
        return next;
      });
    }, 2600);
    return () => clearInterval(id);
  }, []);

  return (
    <div className="flex flex-col h-[500px] sm:h-[580px] overflow-hidden rounded-3xl border border-white/50 bg-white/80 shadow-float ring-1 ring-ink/5 backdrop-blur-xl">
      {/* Window chrome */}
      <div className="flex items-center gap-3 border-b border-ink/6 bg-white/70 px-5 py-3 shrink-0">
        <div className="flex gap-1.5">
          <span className="size-2.5 rounded-full bg-[#f76f5e]" />
          <span className="size-2.5 rounded-full bg-[#f5bd4f]" />
          <span className="size-2.5 rounded-full bg-[#5fc454]" />
        </div>
        <span className="font-mono text-[11px] tracking-tight text-mist">
          scout.ai · dashboard · acme-campaign
        </span>
        <div className="ml-auto flex items-center gap-3 text-mist">
          <Search className="size-3.5" />
          <Bell className="size-3.5" />
        </div>
      </div>

      <div className="flex flex-1 min-h-0 bg-gradient-to-b from-white/60 to-paper/80 text-left">
        {/* Sidebar */}
        <aside className="hidden w-48 shrink-0 flex-col border-r border-ink/6 p-4 sm:flex">
          <div className="mb-5 flex items-center gap-2 px-1">
            <LogoMark className="size-6 rounded-lg" />
            <span className="text-sm font-semibold text-ink">Scout</span>
          </div>
          <nav className="flex flex-col gap-0.5">
            {sidebar.map((item) => (
              <span
                key={item.label}
                className={cn(
                  "flex items-center gap-2.5 rounded-xl px-3 py-2 text-[13px] font-medium",
                  item.active
                    ? "bg-leaf-50 text-leaf-700"
                    : "text-mist hover:text-ink"
                )}
              >
                <item.icon className="size-3.5" />
                {item.label}
              </span>
            ))}
          </nav>
          <div className="mt-auto rounded-2xl border border-violet-100 bg-violet-50 p-3">
            <div className="flex items-center gap-1.5 text-[11px] font-semibold text-violet-600">
              <span className="relative flex size-2">
                <span className="absolute inline-flex size-full animate-ping rounded-full bg-violet-400 opacity-60" />
                <span className="relative inline-flex size-2 rounded-full bg-violet-500" />
              </span>
              Agent active
            </div>
            <p className="mt-1 text-[11px] leading-snug text-violet-800/70">
              Monitoring 6 buying signals across EU + US
            </p>
          </div>
        </aside>

        {/* Main panel */}
        <div className="min-w-0 flex-1 p-4 sm:p-5">
          <div className="flex items-center justify-between">
            <div>
              <h3 className="text-[15px] font-semibold tracking-tight text-ink">
                Discovery Engine
              </h3>
              <p className="text-xs text-mist">
                Companies matching your ICP, qualified in real time
              </p>
            </div>
            <span className="flex items-center gap-1.5 rounded-full border border-leaf-200 bg-leaf-50 px-3 py-1 text-[11px] font-semibold text-leaf-700">
              <span className="relative flex size-1.5">
                <span className="absolute inline-flex size-full animate-ping rounded-full bg-leaf-400 opacity-75" />
                <span className="relative inline-flex size-1.5 rounded-full bg-leaf-500" />
              </span>
              Live
            </span>
          </div>

          <div className="mt-4 grid grid-cols-2 gap-2.5 lg:grid-cols-4">
            <StatCard label="Companies discovered" value="12,847" delta="18%" />
            <StatCard label="Decision makers" value="8,102" delta="12%" />
            <StatCard label="Qualified leads" value="3,214" delta="24%" />
            <StatCard label="Reply rate" value="34%" delta="9%" />
          </div>

          {/* Live feed */}
          <div className="mt-4 overflow-hidden rounded-2xl border border-ink/6 bg-white">
            <div className="flex items-center justify-between border-b border-ink/5 px-4 py-2.5">
              <span className="text-xs font-semibold text-ink">
                Live discovery feed
              </span>
              <span className="text-[11px] text-mist">Updated just now</span>
            </div>
            <ul
              className="divide-y divide-ink/4"
              style={{ overflowAnchor: "none" }}
            >
              <AnimatePresence initial={false} mode="popLayout">
                {rows.map((c) => (
                  <motion.li
                    key={c.id}
                    layout
                    initial={{ opacity: 0, y: -14 }}
                    animate={{ opacity: 1, y: 0 }}
                    exit={{ opacity: 0 }}
                    transition={{ duration: 0.5, ease: EASE }}
                    className="flex items-center gap-3 px-4 py-2.5"
                  >
                    <span
                      className={cn(
                        "flex size-7 shrink-0 items-center justify-center rounded-lg text-xs font-bold",
                        c.hue
                      )}
                    >
                      {c.initial}
                    </span>
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-[13px] font-semibold text-ink">
                        {c.name}
                        <span className="ml-2 hidden font-normal text-mist md:inline">
                          {c.region}
                        </span>
                      </p>
                      <p className="truncate text-[11px] text-mist">{c.domain}</p>
                    </div>
                    <span className="hidden shrink-0 items-center gap-1 rounded-full bg-amber-50 px-2.5 py-1 text-[11px] font-medium text-amber-600 sm:flex">
                      <Sparkles className="size-3" />
                      {c.signal}
                    </span>
                    <span className="flex shrink-0 items-center gap-1 rounded-full bg-leaf-50 px-2.5 py-1 text-[11px] font-semibold text-leaf-700">
                      <CheckCircle2 className="size-3" />
                      {c.fit}% fit
                    </span>
                  </motion.li>
                ))}
              </AnimatePresence>
            </ul>
          </div>
        </div>

        {/* Right rail — AI outreach preview */}
        <aside className="hidden w-64 shrink-0 flex-col gap-3 border-l border-ink/6 p-4 lg:flex">
          <div className="rounded-2xl border border-ink/6 bg-white p-4">
            <div className="flex items-center gap-1.5 text-[11px] font-semibold tracking-wide text-violet-600 uppercase">
              <Sparkles className="size-3" />
              AI Outreach draft
            </div>
            <p className="mt-2.5 text-[12px] leading-relaxed text-ink-soft">
              Hi Maya, saw Northwind just raised its Series A and is scaling
              the platform team. Most teams at that stage hit the same wall
              with manual prospecting…
            </p>
            <div className="mt-3 flex gap-1.5">
              <span className="rounded-full bg-leaf-600 px-3 py-1 text-[11px] font-semibold text-white">
                Approve
              </span>
              <span className="rounded-full border border-ink/10 px-3 py-1 text-[11px] font-medium text-mist">
                Regenerate
              </span>
            </div>
          </div>
          <div className="rounded-2xl border border-ink/6 bg-white p-4">
            <p className="text-[11px] font-semibold tracking-wide text-mist uppercase">
              Why qualified
            </p>
            <ul className="mt-2 flex flex-col gap-1.5">
              {[
                "Matches ICP: 11–50, B2B SaaS",
                "Hiring React developers",
                "Raised Series A · 3 weeks ago",
              ].map((reason) => (
                <li
                  key={reason}
                  className="flex items-start gap-1.5 text-[12px] leading-snug text-ink-soft"
                >
                  <CheckCircle2 className="mt-0.5 size-3 shrink-0 text-leaf-500" />
                  {reason}
                </li>
              ))}
            </ul>
          </div>
        </aside>
      </div>
    </div>
  );
}
