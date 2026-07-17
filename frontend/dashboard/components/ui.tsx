"use client";

import { useMemo, useState } from "react";
import { BadgeCheck } from "lucide-react";
import { cn } from "@/lib/cn";
import type { ContactStatus } from "@/lib/data";

export function Card({
  className,
  children,
}: {
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div
      className={cn(
        "rounded-2xl border border-ink/8 bg-white shadow-soft",
        className,
      )}
    >
      {children}
    </div>
  );
}

const tintClasses = {
  leaf: "bg-leaf-100 text-leaf-700",
  amber: "bg-amber-100 text-amber-600",
  violet: "bg-violet-100 text-violet-600",
} as const;

/** Build avatar URL candidates: real CDN → LinkedIn resolver → stable monogram. */
export function avatarCandidates(opts: {
  photoUrl?: string;
  linkedinUrl?: string;
  name?: string;
}): string[] {
  const out: string[] = [];
  const seen = new Set<string>();
  const add = (u?: string) => {
    const s = (u || "").trim();
    if (!s || !/^https?:\/\//i.test(s) || seen.has(s)) return;
    seen.add(s);
    out.push(s);
  };

  const photo = (opts.photoUrl || "").trim();
  // Prefer real LinkedIn CDN first (media.licdn.com from server Microlink resolve).
  if (photo && /licdn\.com|media\.licdn|googleusercontent|profile-displayphoto/i.test(photo)) {
    add(photo);
  } else if (photo && !/unavatar\.io|ui-avatars\.com/i.test(photo)) {
    add(photo);
  }

  // Backend resolver (no user LinkedIn cookie) → redirects to media.licdn.com when public OG exists.
  const li = (opts.linkedinUrl || "").trim();
  if (li && /linkedin\.com\/in\//i.test(li)) {
    const api =
      (typeof window !== "undefined"
        ? (process.env.NEXT_PUBLIC_GO_API_URL || "http://localhost:8090")
        : process.env.NEXT_PUBLIC_GO_API_URL ||
          process.env.GO_API_URL ||
          "http://localhost:8090") || "http://localhost:8090";
    if (!photo || /unavatar\.io|ui-avatars\.com|static\.licdn\.com/i.test(photo)) {
      add(
        `${String(api).replace(/\/$/, "")}/v1/avatar?linkedin=${encodeURIComponent(li)}&redirect=1`,
      );
    }
  }

  if (photo && /unavatar\.io/i.test(photo)) {
    add(photo.replace(/\?fallback=false/i, "").replace(/&fallback=false/i, ""));
  }

  const m = li.match(/linkedin\.com\/in\/([^/?#]+)/i);
  if (m?.[1]) {
    let slug = m[1].replace(/\/+$/, "");
    try {
      slug = decodeURIComponent(slug);
    } catch {
      /* keep raw */
    }
    if (slug) {
      add(`https://unavatar.io/linkedin/${encodeURIComponent(slug)}`);
    }
  }

  const name = (opts.name || "").trim() || "Lead";
  // Last resort monogram (always works).
  add(
    `https://ui-avatars.com/api/?name=${encodeURIComponent(name)}&background=1B7A4E&color=fff&size=128&bold=true&format=png`,
  );
  return out;
}

export function Avatar({
  initials,
  tint,
  className,
  photoUrl,
  name,
  linkedinUrl,
}: {
  initials: string;
  tint: keyof typeof tintClasses;
  className?: string;
  /** Preferred profile photo URL when available. */
  photoUrl?: string;
  /** Full name — monogram image fallback when photos 404 / rate-limit. */
  name?: string;
  /** LinkedIn profile URL — try public avatar resolvers. */
  linkedinUrl?: string;
}) {
  const candidates = useMemo(
    () => avatarCandidates({ photoUrl, linkedinUrl, name: name || initials }),
    [photoUrl, linkedinUrl, name, initials],
  );
  const [idx, setIdx] = useState(0);
  const [showInitials, setShowInitials] = useState(candidates.length === 0);
  const src = !showInitials ? candidates[idx] || "" : "";

  if (!src || showInitials) {
    return (
      <span
        aria-hidden
        className={cn(
          "flex size-9 shrink-0 items-center justify-center rounded-full text-[12px] font-semibold",
          tintClasses[tint],
          className,
        )}
      >
        {initials}
      </span>
    );
  }

  return (
    <span
      aria-hidden
      className={cn(
        "relative flex size-9 shrink-0 overflow-hidden rounded-full bg-paper",
        className,
      )}
    >
      {/* eslint-disable-next-line @next/next/no-img-element -- remote avatar hosts vary */}
      <img
        key={src}
        src={src}
        alt=""
        referrerPolicy="no-referrer"
        className="size-full object-cover"
        onError={() => {
          if (idx + 1 < candidates.length) {
            setIdx((i) => i + 1);
            return;
          }
          setShowInitials(true);
        }}
      />
    </span>
  );
}

const statusTones: Record<ContactStatus, string> = {
  Qualified: "bg-leaf-50 text-leaf-700 border-leaf-200",
  "Draft Ready": "bg-amber-50 text-amber-600 border-amber-100",
  Contacted: "bg-paper text-ink-soft border-ink/10",
  Replied: "bg-violet-50 text-violet-600 border-violet-200",
  "Meeting Booked": "bg-leaf-600 text-white border-leaf-600",
};

export function StatusBadge({ status }: { status: ContactStatus }) {
  return (
    <span
      className={cn(
        "inline-flex items-center rounded-full border px-2.5 py-0.5 text-[11px] font-medium whitespace-nowrap",
        statusTones[status],
      )}
    >
      {status}
    </span>
  );
}

export function FitBadge({ value }: { value: number }) {
  const low = value < 60;
  return (
    <span
      className={cn(
        "inline-flex items-center gap-1 rounded-full border px-2.5 py-0.5 text-[11px] font-medium whitespace-nowrap",
        low
          ? "border-ink/10 bg-paper text-mist"
          : "border-leaf-200 bg-leaf-50 text-leaf-700",
      )}
    >
      <BadgeCheck className="size-3.5" strokeWidth={2.2} />
      {value}% fit
    </span>
  );
}

export function SignalPill({ children }: { children: React.ReactNode }) {
  return (
    <span className="inline-flex items-center gap-1 rounded-full border border-amber-100 bg-amber-50 px-2.5 py-0.5 text-[11px] font-medium whitespace-nowrap text-amber-600">
      {children}
    </span>
  );
}

export function PageHeader({
  title,
  subtitle,
  action,
}: {
  title: React.ReactNode;
  subtitle?: string;
  action?: React.ReactNode;
}) {
  return (
    <div className="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="font-display text-[26px] font-semibold tracking-[-0.01em] text-ink sm:text-[30px]">
          {title}
        </h1>
        {subtitle && (
          <p className="mt-1 max-w-xl text-[14px] leading-relaxed text-mist">
            {subtitle}
          </p>
        )}
      </div>
      {action}
    </div>
  );
}
