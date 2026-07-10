import { cn } from "@/lib/cn";
import { Reveal } from "./Reveal";

export function Eyebrow({
  children,
  tone = "leaf",
  className,
}: {
  children: React.ReactNode;
  tone?: "leaf" | "violet" | "amber" | "light";
  className?: string;
}) {
  const tones = {
    leaf: "bg-leaf-50 text-leaf-700 border-leaf-100",
    violet: "bg-violet-50 text-violet-600 border-violet-100",
    amber: "bg-amber-50 text-amber-600 border-amber-100",
    light: "bg-white/10 text-white/90 border-white/15",
  };
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1.5 rounded-full border px-3.5 py-1.5 text-xs font-semibold tracking-[0.14em] uppercase",
        tones[tone],
        className
      )}
    >
      {children}
    </span>
  );
}

export function SectionHeading({
  eyebrow,
  eyebrowTone,
  title,
  description,
  align = "center",
  dark = false,
  className,
}: {
  eyebrow?: React.ReactNode;
  eyebrowTone?: "leaf" | "violet" | "amber" | "light";
  title: React.ReactNode;
  description?: React.ReactNode;
  align?: "center" | "left";
  dark?: boolean;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex flex-col gap-5",
        align === "center" && "items-center text-center",
        className
      )}
    >
      {eyebrow && (
        <Reveal>
          <Eyebrow tone={eyebrowTone ?? (dark ? "light" : "leaf")}>{eyebrow}</Eyebrow>
        </Reveal>
      )}
      <Reveal delay={1}>
        <h2
          className={cn(
            "font-display text-4xl leading-[1.08] font-semibold tracking-[-0.02em] text-balance sm:text-5xl",
            dark ? "text-white" : "text-ink"
          )}
        >
          {title}
        </h2>
      </Reveal>
      {description && (
        <Reveal delay={2}>
          <p
            className={cn(
              "max-w-2xl text-lg leading-relaxed text-pretty",
              dark ? "text-white/70" : "text-mist"
            )}
          >
            {description}
          </p>
        </Reveal>
      )}
    </div>
  );
}
