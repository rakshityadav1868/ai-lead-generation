"use client";

import { useState } from "react";
import Image from "next/image";
import { motion } from "framer-motion";
import { ArrowRight, Globe } from "lucide-react";
import { HeroDashboard } from "../mock/HeroDashboard";
import { CircledWord } from "../ui/CircledWord";
import { EASE } from "@/lib/motion";

const enter = (delay: number) => ({
  initial: { opacity: 0, y: 28 },
  animate: { opacity: 1, y: 0 },
  transition: { duration: 0.9, ease: EASE, delay },
});

export function Hero() {
  const [website, setWebsite] = useState("");

  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!website.trim()) return;
    // TODO: kick off discovery for the entered website
    document.getElementById("pricing")?.scrollIntoView({ behavior: "smooth" });
  };

  return (
    <section className="relative overflow-hidden pb-10">
      {/* Meadow backdrop */}
      <div className="absolute inset-0 -z-10">
        <Image
          src="/hero-bg.jpg"
          alt=""
          fill
          priority
          className="object-cover object-top"
        />
        {/* Deepen the sky slightly so the white headline stays legible */}
        <div className="absolute inset-0 bg-gradient-to-b from-ink/25 via-ink/5 to-transparent" />
        <div className="absolute inset-x-0 bottom-0 h-40 bg-gradient-to-b from-transparent to-cream" />
      </div>

      <div className="mx-auto flex max-w-5xl flex-col items-center px-5 pt-36 text-center sm:pt-44">
        <motion.h1
          className="font-display text-[44px] leading-[1.1] font-medium tracking-[-0.02em] text-balance text-white [text-shadow:0_1px_2px_rgb(23_32_26/0.15),0_10px_44px_rgb(23_32_26/0.18)] sm:text-[70px] sm:leading-[1.08] lg:text-[86px]"
          {...enter(0.15)}
        >
          Your AI sales agent never stops{" "}
          <CircledWord>prospecting</CircledWord>.
        </motion.h1>

        <motion.p
          className="mt-7 max-w-xl text-lg leading-relaxed text-pretty text-white [text-shadow:0_1px_14px_rgb(23_32_26/0.22)] sm:text-xl"
          {...enter(0.28)}
        >
          Scout discovers companies that match your ICP, qualifies every lead
          with AI, and writes personalized outreach automatically.
        </motion.p>

        <motion.form
          onSubmit={handleSubmit}
          className="mt-9 flex w-full max-w-xl items-center gap-2 rounded-full border border-white/70 bg-white/80 p-1.5 pl-4 shadow-lift backdrop-blur-md transition-shadow focus-within:shadow-float sm:pl-5"
          {...enter(0.4)}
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
            className="min-w-0 flex-1 bg-transparent py-2.5 text-[15px] text-ink placeholder:text-mist focus:outline-none"
          />
          <motion.button
            type="submit"
            whileTap={{ scale: 0.97 }}
            className="inline-flex shrink-0 cursor-pointer items-center gap-2 rounded-full bg-leaf-600 px-5 py-3 text-[15px] font-medium whitespace-nowrap text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.2),0_8px_24px_-8px_rgb(46_138_79/0.6)] transition-colors duration-200 select-none hover:bg-leaf-700 sm:px-7"
          >
            Find Leads
            <ArrowRight className="size-4" />
          </motion.button>
        </motion.form>
      </div>

      {/* Dashboard mockup */}
      <motion.div
        className="mx-auto mt-16 w-full max-w-6xl px-4 sm:px-8"
        initial={{ opacity: 0, y: 64, scale: 0.97 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        transition={{ duration: 1.1, ease: EASE, delay: 0.55 }}
      >
        <HeroDashboard />
      </motion.div>
    </section>
  );
}
