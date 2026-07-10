"use client";

import { Reveal } from "../ui/Reveal";

// Fictional wordmarks rendered typographically for a clean, believable logo wall
const logos = [
  { name: "Northbeam", className: "font-serif italic tracking-tight" },
  { name: "corely", className: "font-bold tracking-tighter lowercase" },
  { name: "QUANTIC", className: "font-semibold tracking-[0.28em]" },
  { name: "Framehouse", className: "font-medium tracking-tight" },
  { name: "astrellis", className: "font-serif tracking-wide lowercase" },
  { name: "DATAWISE", className: "font-bold tracking-[0.18em]" },
  { name: "Bloomtree", className: "font-semibold italic tracking-tight" },
  { name: "vexel", className: "font-black tracking-tighter lowercase" },
];

export function TrustedBy() {
  return (
    <section className="border-y border-ink/5 bg-cream py-14">
      <Reveal>
        <p className="text-center text-[13px] font-medium tracking-wide text-mist">
          Trusted by GTM teams at fast-growing companies
        </p>
      </Reveal>
      <Reveal delay={1} className="relative mt-8 overflow-hidden">
        <div className="pointer-events-none absolute inset-y-0 left-0 z-10 w-28 bg-gradient-to-r from-cream to-transparent" />
        <div className="pointer-events-none absolute inset-y-0 right-0 z-10 w-28 bg-gradient-to-l from-cream to-transparent" />
        <div className="flex w-max animate-marquee items-center gap-16 pr-16">
          {[...logos, ...logos].map((logo, i) => (
            <span
              key={logo.name + i}
              className={`text-xl whitespace-nowrap text-ink/40 transition-colors hover:text-ink/70 ${logo.className}`}
            >
              {logo.name}
            </span>
          ))}
        </div>
      </Reveal>
    </section>
  );
}
