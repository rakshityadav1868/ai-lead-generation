"use client";

import { motion } from "framer-motion";
import { cn } from "@/lib/cn";

type Variant = "primary" | "dark" | "ghost" | "glass" | "white";

const styles: Record<Variant, string> = {
  primary:
    "bg-leaf-600 text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.2),0_8px_24px_-8px_rgb(46_138_79/0.6)] hover:bg-leaf-700",
  dark: "bg-ink text-cream shadow-lift hover:bg-ink-soft",
  ghost:
    "bg-transparent text-ink hover:bg-ink/5 border border-transparent",
  glass:
    "bg-white/70 text-ink backdrop-blur-md border border-white/60 shadow-soft hover:bg-white/90",
  white: "bg-white text-violet-800 shadow-soft hover:bg-violet-50",
};

export function Button({
  variant = "primary",
  size = "md",
  className,
  children,
  href,
  onClick,
}: {
  variant?: Variant;
  size?: "md" | "lg";
  className?: string;
  children: React.ReactNode;
  href?: string;
  onClick?: () => void;
}) {
  const cls = cn(
    "inline-flex cursor-pointer items-center justify-center gap-2 rounded-full font-medium whitespace-nowrap transition-colors duration-200 select-none",
    size === "lg" ? "px-7 py-3.5 text-[15px]" : "px-5 py-2.5 text-sm",
    styles[variant],
    className
  );

  if (href) {
    return (
      <motion.a href={href} className={cls} whileTap={{ scale: 0.97 }}>
        {children}
      </motion.a>
    );
  }
  return (
    <motion.button onClick={onClick} className={cls} whileTap={{ scale: 0.97 }}>
      {children}
    </motion.button>
  );
}
