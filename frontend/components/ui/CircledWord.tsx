"use client";

import { cn } from "@/lib/cn";

/**
 * Wraps a headline word in the serif italic accent used across the site.
 * The hand-drawn circle has been removed per user request.
 */
export function CircledWord({
  children,
  className,
}: {
  children: React.ReactNode;
  delay?: number;
  className?: string;
  strokeClassName?: string;
}) {
  return (
    <span className={cn("serif-accent", className)}>
      {children}
    </span>
  );
}
