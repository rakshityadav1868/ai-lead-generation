"use client";

import Image from "next/image";
import { ArrowRight, Play } from "lucide-react";
import { Button } from "../ui/Button";
import { Reveal } from "../ui/Reveal";

export function FinalCTA() {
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
            Paste your website and watch qualified leads appear — in minutes,
            not quarters. First 50 leads are on us.
          </p>
        </Reveal>
        <Reveal delay={2} className="mt-9 flex flex-col items-center gap-3 sm:flex-row">
          <Button size="lg" href="#pricing">
            Start Finding Leads
            <ArrowRight className="size-4" />
          </Button>
          <Button size="lg" variant="glass" href="#product">
            <span className="flex size-5 items-center justify-center rounded-full bg-ink text-white">
              <Play className="ml-px size-2.5 fill-current" />
            </span>
            Watch Demo
          </Button>
        </Reveal>
      </div>
    </section>
  );
}
