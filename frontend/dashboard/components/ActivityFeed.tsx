"use client";

import { motion, useReducedMotion } from "framer-motion";
import {
  Radar,
  Zap,
  UserRoundSearch,
  BadgeCheck,
  PenLine,
  Send,
  MailOpen,
} from "lucide-react";
import type { Activity, ActivityType } from "@/lib/data";
import { cn } from "@/lib/cn";

const meta: Record<
  ActivityType,
  { icon: React.ElementType; tone: string }
> = {
  discovered: { icon: Radar, tone: "bg-paper text-ink-soft" },
  signal: { icon: Zap, tone: "bg-amber-50 text-amber-600" },
  "decision-maker": { icon: UserRoundSearch, tone: "bg-violet-50 text-violet-600" },
  qualified: { icon: BadgeCheck, tone: "bg-leaf-50 text-leaf-700" },
  outreach: { icon: PenLine, tone: "bg-paper text-ink-soft" },
  approved: { icon: Send, tone: "bg-leaf-50 text-leaf-700" },
  reply: { icon: MailOpen, tone: "bg-leaf-600 text-white" },
};

export function ActivityFeed({
  items,
  compact = false,
}: {
  items: Activity[];
  compact?: boolean;
}) {
  const reduceMotion = useReducedMotion();

  return (
    <ol className="relative">
      {items.map((item, i) => {
        const { icon: Icon, tone } = meta[item.type];
        const last = i === items.length - 1;
        return (
          <motion.li
            key={item.id}
            initial={reduceMotion ? false : { opacity: 0, y: 10 }}
            animate={{ opacity: 1, y: 0 }}
            transition={{ duration: 0.45, delay: Math.min(i * 0.06, 0.6) }}
            className="relative flex gap-3 pb-5 last:pb-0"
          >
            {!last && (
              <span
                aria-hidden
                className="absolute top-8 left-[15px] h-[calc(100%-28px)] w-px bg-ink/8"
              />
            )}
            <span
              className={cn(
                "flex size-8 shrink-0 items-center justify-center rounded-full",
                tone,
              )}
              aria-hidden
            >
              <Icon className="size-3.5" strokeWidth={2.2} />
            </span>
            <div className="min-w-0 pt-0.5">
              <p className="text-[13px] leading-snug font-medium text-ink">
                {item.text}
              </p>
              {item.detail && !compact && (
                <p className="mt-0.5 truncate text-[12px] text-mist">
                  {item.detail}
                </p>
              )}
              <p className="mt-0.5 text-[11px] text-mist/80">{item.time}</p>
            </div>
          </motion.li>
        );
      })}
    </ol>
  );
}
