"use client";

import { ArrowRight, Linkedin, Twitter, Github } from "lucide-react";
import { Logo } from "../ui/Logo";
import { Reveal } from "../ui/Reveal";

const columns = [
  {
    title: "Product",
    links: ["How it works", "Lead Agents", "Discovery Engine", "AI Outreach", /* "Pricing", */ "Changelog"],
  },
  {
    title: "Company",
    links: ["About", "Blog", "Careers", "Customers", "Contact"],
  },
  {
    title: "Resources",
    links: ["Docs", "API", "Outbound playbooks", "ICP templates", "Security"],
  },
];

export function Footer() {
  return (
    <footer className="bg-cream px-4 pb-6 sm:px-6">
      <Reveal>
        <div className="relative mx-auto max-w-7xl overflow-hidden rounded-[36px] bg-ink px-8 pt-16 pb-10 text-white sm:px-14">
          {/* Watermark */}
          <span
            aria-hidden
            className="pointer-events-none absolute -bottom-10 left-1/2 -translate-x-1/2 text-[26vw] leading-none font-bold tracking-tighter whitespace-nowrap text-white/[0.04] select-none sm:text-[240px]"
          >
            scout
          </span>
          <div className="pointer-events-none absolute -top-32 right-0 size-[360px] rounded-full bg-leaf-500/10 blur-[120px]" />

          <div className="relative grid gap-12 lg:grid-cols-[1.2fr_2fr]">
            <div>
              <Logo dark />
              <p className="mt-5 max-w-xs text-[15px] leading-relaxed text-white/60">
                The autonomous AI lead generation engine. Scout finds, qualifies,
                and writes, you close.
              </p>
              <p className="mt-9 text-sm font-semibold text-white">
                Get outbound insights in your inbox
              </p>
              <form
                className="mt-3 flex max-w-sm overflow-hidden rounded-full border border-white/15 bg-white/5 p-1 backdrop-blur"
                onSubmit={(e) => e.preventDefault()}
              >
                <input
                  type="email"
                  placeholder="you@company.com"
                  className="w-full bg-transparent px-4 text-sm text-white outline-none placeholder:text-white/40"
                />
                <button
                  type="submit"
                  className="flex shrink-0 cursor-pointer items-center gap-1.5 rounded-full bg-white px-5 py-2.5 text-sm font-semibold text-ink transition-colors hover:bg-leaf-100"
                >
                  Subscribe
                  <ArrowRight className="size-3.5" />
                </button>
              </form>
            </div>

            <div className="grid grid-cols-2 gap-8 sm:grid-cols-3">
              {columns.map((col) => (
                <div key={col.title}>
                  <p className="text-[13px] font-semibold tracking-wide text-white/40 uppercase">
                    {col.title}
                  </p>
                  <ul className="mt-4 space-y-2.5">
                    {col.links.map((link) => (
                      <li key={link}>
                        <a
                          href="#"
                          className="text-[14.5px] text-white/70 transition-colors hover:text-white"
                        >
                          {link}
                        </a>
                      </li>
                    ))}
                  </ul>
                </div>
              ))}
            </div>
          </div>

          <div className="relative mt-16 flex flex-col items-center justify-between gap-4 border-t border-white/10 pt-6 sm:flex-row">
            <p className="text-[13px] text-white/40">
              © {new Date().getFullYear()} Scout Labs, Inc. All rights reserved.
            </p>
            <div className="flex items-center gap-5 text-[13px] text-white/40">
              <a href="#" className="hover:text-white/80">Privacy</a>
              <a href="#" className="hover:text-white/80">Terms</a>
              <a href="#" className="hover:text-white/80">DPA</a>
            </div>
            <div className="flex items-center gap-3">
              {[Twitter, Linkedin, Github].map((Icon, i) => (
                <a
                  key={i}
                  href="#"
                  className="flex size-9 items-center justify-center rounded-full border border-white/10 text-white/60 transition-colors hover:border-white/30 hover:text-white"
                >
                  <Icon className="size-4" />
                </a>
              ))}
            </div>
          </div>
        </div>
      </Reveal>
    </footer>
  );
}
