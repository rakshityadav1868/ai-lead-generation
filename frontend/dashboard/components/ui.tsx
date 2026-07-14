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

export function Avatar({
  initials,
  tint,
  className,
  photoUrl,
}: {
  initials: string;
  tint: keyof typeof tintClasses;
  className?: string;
  /** When set, show real profile photo; initials are fallback if image fails. */
  photoUrl?: string;
}) {
  const src = (photoUrl || "").trim();
  if (src) {
    return (
      <span
        aria-hidden
        className={cn(
          "relative flex size-9 shrink-0 overflow-hidden rounded-full bg-paper",
          className,
        )}
      >
        {/* eslint-disable-next-line @next/next/no-img-element -- LinkedIn CDN; avoid next/image domain allowlist */}
        <img
          src={src}
          alt=""
          referrerPolicy="no-referrer"
          className="size-full object-cover"
          onError={(e) => {
            // Hide broken photo; show initials underneath via sibling.
            const el = e.currentTarget;
            el.style.display = "none";
            const fallback = el.nextElementSibling as HTMLElement | null;
            if (fallback) fallback.style.display = "flex";
          }}
        />
        <span
          className={cn(
            "absolute inset-0 hidden items-center justify-center text-[12px] font-semibold",
            tintClasses[tint],
          )}
        >
          {initials}
        </span>
      </span>
    );
  }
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
