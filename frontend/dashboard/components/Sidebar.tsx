"use client";

import { useState } from "react";
import Link from "next/link";
import { usePathname } from "next/navigation";
import {
  LayoutGrid,
  Bot,
  Users,
  Inbox,
  ChartNoAxesColumn,
  Settings,
  Sparkles,
  Menu,
  X,
} from "lucide-react";
import { cn } from "@/lib/cn";

function NavLinks({
  onNavigate,
  unreadCount = 1,
}: {
  onNavigate?: () => void;
  unreadCount?: number;
}) {
  const pathname = usePathname();
  const nav = [
    { href: "/", label: "Dashboard", icon: LayoutGrid },
    { href: "/agents", label: "Agents", icon: Bot },
    { href: "/contacts", label: "Contacts", icon: Users },
    { href: "/inbox", label: "Inbox", icon: Inbox, badge: unreadCount },
    { href: "/analytics", label: "Analytics", icon: ChartNoAxesColumn },
    { href: "/settings", label: "Settings", icon: Settings },
  ];

  return (
    <nav aria-label="Main" className="flex flex-col gap-1">
      {nav.map(({ href, label, icon: Icon, badge }) => {
        const active =
          href === "/" ? pathname === "/" : pathname.startsWith(href);
        return (
          <Link
            key={href}
            href={href}
            onClick={onNavigate}
            aria-current={active ? "page" : undefined}
            className={cn(
              "flex min-h-11 items-center gap-3 rounded-xl px-3 text-[14px] font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500",
              active
                ? "bg-leaf-50 text-leaf-700"
                : "text-ink-soft hover:bg-ink/4 hover:text-ink",
            )}
          >
            <Icon className="size-[18px]" strokeWidth={2} />
            {label}
            {badge ? (
              <span className="ml-auto rounded-full bg-leaf-600 px-1.5 py-px text-[10px] font-semibold text-white">
                {badge}
              </span>
            ) : null}
          </Link>
        );
      })}
    </nav>
  );
}

function Brand() {
  return (
    <Link
      href="/"
      className="flex items-center gap-2.5 rounded-lg outline-none focus-visible:ring-2 focus-visible:ring-leaf-500"
    >
      <span className="flex size-8 items-center justify-center rounded-[10px] bg-leaf-700 text-white shadow-[inset_0_1px_0_rgb(255_255_255/0.25)]">
        <Sparkles className="size-4" strokeWidth={2.2} />
      </span>
      <span className="font-display text-[17px] font-semibold tracking-[-0.01em] text-ink">
        Scout
      </span>
    </Link>
  );
}

function AgentPulse({ pulse }: { pulse?: { signalsCount: number; regionsText: string } }) {
  const text = pulse
    ? `Monitoring ${pulse.signalsCount} buying signal${pulse.signalsCount === 1 ? "" : "s"} across ${pulse.regionsText}`
    : "Monitoring 6 buying signals across EU + US";

  return (
    <div className="rounded-xl border border-leaf-200/70 bg-leaf-50 p-3.5">
      <p className="flex items-center gap-2 text-[13px] font-semibold text-leaf-700">
        <span className="pulse-dot size-2 rounded-full bg-leaf-500" aria-hidden />
        Agents active
      </p>
      <p className="mt-1 text-[12px] leading-relaxed text-ink-soft">
        {text}
      </p>
    </div>
  );
}

export function Sidebar({
  pulse,
  unreadCount = 1,
}: {
  pulse?: { signalsCount: number; regionsText: string };
  unreadCount?: number;
}) {
  const [open, setOpen] = useState(false);

  return (
    <>
      {/* Desktop sidebar */}
      <aside className="fixed inset-y-0 left-0 z-30 hidden w-60 flex-col border-r border-ink/8 bg-cream px-4 py-6 lg:flex">
        <div className="px-2">
          <Brand />
        </div>
        <div className="mt-8 flex-1">
          <NavLinks unreadCount={unreadCount} />
        </div>
        <AgentPulse pulse={pulse} />
      </aside>

      {/* Mobile top bar */}
      <header className="fixed inset-x-0 top-0 z-30 flex h-14 items-center justify-between border-b border-ink/8 bg-cream/95 px-4 backdrop-blur lg:hidden">
        <Brand />
        <button
          type="button"
          onClick={() => setOpen(!open)}
          aria-expanded={open}
          aria-label={open ? "Close menu" : "Open menu"}
          className="flex size-11 items-center justify-center rounded-xl text-ink outline-none hover:bg-ink/4 focus-visible:ring-2 focus-visible:ring-leaf-500"
        >
          {open ? <X className="size-5" /> : <Menu className="size-5" />}
        </button>
      </header>

      {/* Mobile menu */}
      {open && (
        <div className="fixed inset-0 z-20 lg:hidden">
          <button
            type="button"
            aria-label="Close menu"
            onClick={() => setOpen(false)}
            className="absolute inset-0 bg-ink/20"
          />
          <div className="absolute inset-x-0 top-14 border-b border-ink/8 bg-cream p-4 shadow-lift">
            <NavLinks onNavigate={() => setOpen(false)} unreadCount={unreadCount} />
            <div className="mt-4">
              <AgentPulse pulse={pulse} />
            </div>
          </div>
        </div>
      )}
    </>
  );
}
