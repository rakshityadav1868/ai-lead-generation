"use client";

import { useState } from "react";
import Image from "next/image";
import { motion } from "framer-motion";
import { ArrowRight, Globe } from "lucide-react";
import { Reveal } from "../ui/Reveal";

export function FinalCTA() {
  const [website, setWebsite] = useState("");

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    const site = website.trim();
    if (!site) return;
    // Hand off to the dashboard app with the entered website
    const dashboardUrl =
      process.env.NEXT_PUBLIC_DASHBOARD_URL ?? "http://localhost:3001";
    window.location.href = `${dashboardUrl}/?website=${encodeURIComponent(site)}`;
  };

  return (
    <section className="relative overflow-hidden py-36">
      <div className="absolute inset-0 -z-10">
        <Image
          src="/hero-bg.jpg"
          alt=""
          fill
          className="object-cover object-[center_30%]"
        />
        <div className="absolute inset-0 bg-gradient-to-b from-cream via-white/40 to-cream" />
      </div>

      <div className="mx-auto flex max-w-3xl flex-col items-center px-5 text-center">
        <Reveal>
          <h2 className="text-4xl leading-[1.06] font-semibold tracking-[-0.03em] text-balance text-ink sm:text-6xl">
            Your next customer is out there.{" "}
            <span className="serif-accent text-leaf-700">
              Scout is already looking.
            </span>
          </h2>
        </Reveal>
        <Reveal delay={1}>
          <p className="mt-6 max-w-xl text-lg leading-relaxed text-ink-soft">
            Paste your website and watch qualified leads appear in minutes,
            not quarters. Get started for free.
          </p>
        </Reveal>
        <Reveal delay={2} className="w-full max-w-xl flex justify-center">
          <form
            onSubmit={handleSubmit}
            className="mt-9 flex w-full items-center gap-2 rounded-full border border-white/70 bg-white/80 p-1.5 pl-4 shadow-lift backdrop-blur-md transition-shadow focus-within:shadow-float sm:pl-5"
          >
            <Globe className="size-[18px] shrink-0 text-mist" strokeWidth={2} />
            <input
              type="text"
              inputMode="url"
              autoComplete="url"
              value={website}
              onChange={(e) => setWebsite(e.target.value)}
              placeholder="Enter your website"
              aria-label="Your website"
              className="min-w-0 flex-1 bg-transparent py-2.5 text-[15px] text-ink placeholder:text-mist focus:outline-none text-left"
            />
            <motion.button
              type="submit"
              whileTap={{ scale: 0.97 }}
              className="inline-flex shrink-0 cursor-pointer items-center gap-2 rounded-full bg-leaf-600 px-5 py-3 text-[15px] font-medium whitespace-nowrap text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.2),0_8px_24px_-8px_rgb(46_138_79/0.6)] transition-colors duration-200 select-none hover:bg-leaf-700 sm:px-7"
            >
              Find Leads
              <ArrowRight className="size-4" />
            </motion.button>
          </form>
        </Reveal>
      </div>
    </section>
  );
}
