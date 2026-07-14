"use client";

import { useState, useTransition, useRef, useEffect } from "react";
import Link from "next/link";
import { AnimatePresence, motion, useReducedMotion } from "framer-motion";
import {
  ArrowLeft,
  ArrowRight,
  CircleAlert,
  Coins,
  Linkedin,
  Mail,
  PenLine,
  Play,
  RefreshCw,
  Check,
  X,
  ChevronDown,
  Search,
} from "lucide-react";
import { setLeadsSourcing } from "@/lib/api/agents";
import {
  type Agent,
  activities,
  companies,
  contacts,
  contactById,
  drafts,
  type Company,
  type Contact,
  type Draft,
  type Activity,
} from "@/lib/data";
import { ActivityFeed } from "@/components/ActivityFeed";
import { ContactsView } from "@/components/ContactsView";
import {
  Avatar,
  Card,
  FitBadge,
  SignalPill,
  StatusBadge,
} from "@/components/ui";
import { cn } from "@/lib/cn";

const TABS = [
  "Overview",
  "Discovery",
  "Contacts",
  "Queue",
  "Activity",
  "Settings",
] as const;
type Tab = (typeof TABS)[number];

export function AgentWorkspace({
  agent,
  initialCompanies,
  initialContacts,
  initialDrafts,
  initialActivities,
}: {
  agent: Agent;
  initialCompanies?: Company[];
  initialContacts?: Contact[];
  initialDrafts?: Draft[];
  initialActivities?: Activity[];
}) {
  // Default to Contacts — primary surface for unique ICP warm leads (not raw signal spam).
  const [tab, setTab] = useState<Tab>("Contacts");
  const reduceMotion = useReducedMotion();
  const running = agent.status === "Running";

  const listContacts = initialContacts || contacts;
  const getContactById = (id: string) => {
    return listContacts.find((c) => c.id === id);
  };

  const agentCompanies = initialCompanies || companies.filter((c) => c.agentId === agent.id);
  const agentContacts = initialContacts || contacts.filter((c) => c.agentId === agent.id);
  const agentDrafts = initialDrafts || drafts.filter((d) => {
    const c = getContactById(d.contactId);
    return c?.agentId === agent.id;
  });
  const agentActivities = initialActivities || activities.filter((a) => a.agentId === agent.id);

  return (
    <div className="space-y-6">
      <div>
        <Link
          href="/agents"
          className="inline-flex items-center gap-1.5 rounded text-[13px] font-medium text-mist outline-none hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
        >
          <ArrowLeft className="size-3.5" />
          Agents
        </Link>
        <div className="mt-2 flex flex-wrap items-center gap-3">
          <h1 className="font-display text-[26px] font-semibold tracking-[-0.01em] text-ink sm:text-[30px]">
            {agent.name}
          </h1>
          <AgentStatusControl agent={agent} />
        </div>
        <p className="mt-1 max-w-2xl text-[14px] text-mist">{agent.icp}</p>
      </div>

      {/* Tabs */}
      <div
        role="tablist"
        aria-label="Agent workspace sections"
        className="flex gap-1 overflow-x-auto border-b border-ink/8 pb-px"
      >
        {TABS.map((t) => {
          const active = t === tab;
          const count =
            t === "Queue" && agentDrafts.length > 0 ? agentDrafts.length : null;
          return (
            <button
              key={t}
              role="tab"
              aria-selected={active}
              onClick={() => setTab(t)}
              className={cn(
                "relative flex min-h-11 shrink-0 items-center gap-1.5 rounded-t-lg px-3.5 text-[14px] font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500",
                active ? "text-ink" : "text-mist hover:text-ink",
              )}
            >
              {t}
              {count && (
                <span className="rounded-full bg-amber-100 px-1.5 py-px text-[10px] font-semibold text-amber-600">
                  {count}
                </span>
              )}
              {active && (
                <span
                  aria-hidden
                  className="absolute inset-x-2 bottom-0 h-0.5 rounded-full bg-leaf-600"
                />
              )}
            </button>
          );
        })}
      </div>

      <AnimatePresence mode="wait">
        <motion.div
          key={tab}
          initial={reduceMotion ? false : { opacity: 0, y: 8 }}
          animate={{ opacity: 1, y: 0 }}
          exit={reduceMotion ? undefined : { opacity: 0, y: -6 }}
          transition={{ duration: 0.25 }}
        >
          {tab === "Overview" && <Overview agent={agent} drafts={agentDrafts.length} />}
          {tab === "Discovery" && <Discovery companies={agentCompanies} initialContacts={agentContacts} />}
          {tab === "Contacts" && <ContactsView initialContacts={agentContacts} />}
          {tab === "Queue" && <Queue agentId={agent.id} initialDrafts={agentDrafts} initialContacts={agentContacts} />}
          {tab === "Activity" && (
            <Card className="max-w-2xl p-6">
              <ActivityFeed items={agentActivities} />
            </Card>
          )}
          {tab === "Settings" && <AgentSettings agent={agent} />}
        </motion.div>
      </AnimatePresence>
    </div>
  );
}

/* ---------- Agent status + Leads sourcing control ---------- */

function AgentStatusControl({ agent }: { agent: Agent }) {
  const running = agent.status === "Running";
  const [open, setOpen] = useState(false);
  const [sourcing, setSourcing] = useState(agent.leadsSourcingEnabled);
  const [pending, startTransition] = useTransition();
  const ref = useRef<HTMLDivElement>(null);

  // Keep local state in sync if the server value changes on refresh.
  useEffect(() => setSourcing(agent.leadsSourcingEnabled), [agent.leadsSourcingEnabled]);

  // Close on outside click / Escape.
  useEffect(() => {
    if (!open) return;
    const onClick = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false);
    };
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && setOpen(false);
    document.addEventListener("mousedown", onClick);
    document.addEventListener("keydown", onKey);
    return () => {
      document.removeEventListener("mousedown", onClick);
      document.removeEventListener("keydown", onKey);
    };
  }, [open]);

  const toggleSourcing = () => {
    const next = !sourcing;
    setSourcing(next); // optimistic
    startTransition(async () => {
      const res = await setLeadsSourcing(agent.id, next);
      if (!res.ok) setSourcing(!next); // revert on failure
    });
  };

  return (
    <div ref={ref} className="relative">
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        aria-expanded={open}
        className={cn(
          "inline-flex items-center gap-1.5 rounded-full border px-2.5 py-1 text-[11px] font-medium outline-none transition-colors focus-visible:ring-2 focus-visible:ring-leaf-500",
          running
            ? "border-leaf-200 bg-leaf-50 text-leaf-700 hover:bg-leaf-100"
            : "border-ink/10 bg-paper text-mist hover:bg-ink/5",
        )}
      >
        <span
          className={cn("size-1.5 rounded-full", running ? "pulse-dot bg-leaf-500" : "bg-mist/60")}
          aria-hidden
        />
        {agent.status}
        <ChevronDown className={cn("size-3 transition-transform", open && "rotate-180")} />
      </button>

      {open && (
        <div className="absolute left-0 top-full z-40 mt-2 w-[300px] rounded-2xl border border-ink/10 bg-white p-2 shadow-xl">
          <div className="px-2.5 pb-2 pt-1.5">
            <p className="text-[10px] font-semibold uppercase tracking-[0.08em] text-mist">
              Agent status
            </p>
            <p className="text-[13px] font-semibold text-ink">{agent.status}</p>
          </div>

          <div className="flex items-start gap-3 rounded-xl border border-ink/8 bg-paper/60 px-3 py-3">
            <span className="mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-lg bg-amber-50 text-amber-600">
              <Search className="size-4" />
            </span>
            <div className="min-w-0 flex-1">
              <div className="flex items-center gap-1.5">
                <p className="text-[13px] font-semibold text-ink">Leads sourcing</p>
                {sourcing && running && (
                  <span className="rounded-full bg-leaf-100 px-1.5 py-px text-[9px] font-bold uppercase tracking-wide text-leaf-700">
                    Active
                  </span>
                )}
              </div>
              <p className="mt-0.5 text-[11.5px] leading-snug text-mist">
                AI re-runs discovery every 14h to find new leads matching your criteria.
              </p>
            </div>
            <button
              type="button"
              role="switch"
              aria-checked={sourcing}
              aria-label="Toggle lead sourcing"
              disabled={pending || !running}
              onClick={toggleSourcing}
              className={cn(
                "relative mt-0.5 h-5 w-9 shrink-0 rounded-full transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500 disabled:opacity-50",
                sourcing && running ? "bg-leaf-600" : "bg-ink/15",
              )}
            >
              <span
                className={cn(
                  "absolute top-0.5 size-4 rounded-full bg-white shadow transition-all",
                  sourcing && running ? "left-[18px]" : "left-0.5",
                )}
              />
            </button>
          </div>

          {!running && (
            <p className="px-2.5 pb-1 pt-2 text-[11px] text-mist">
              Agent is paused — sourcing runs resume when the agent is running.
            </p>
          )}
        </div>
      )}
    </div>
  );
}

/* ---------- Overview ---------- */

function Overview({ agent, drafts: draftCount }: { agent: Agent; drafts: number }) {
  const s = agent.stats;
  const stats = [
    { label: "Companies found", value: s.companies },
    { label: "People found", value: s.people },
    { label: "Qualified contacts", value: s.qualified },
    { label: "Contacted", value: s.contacted },
    { label: "Replies", value: s.replies },
    { label: "Meetings", value: s.meetings },
  ];

  const funnel = [
    { label: "Companies", value: s.companies },
    { label: "People", value: s.people },
    { label: "Qualified", value: s.qualified },
    { label: "Contacted", value: s.contacted },
    { label: "Replies", value: s.replies },
  ];
  const max = funnel[0].value;

  const actions: {
    icon: React.ElementType;
    label: string;
    detail: string;
    cta: string;
    urgent?: boolean;
  }[] = [];
  if (draftCount > 0)
    actions.push({
      icon: PenLine,
      label: `Review ${draftCount} AI draft${draftCount > 1 ? "s" : ""}`,
      detail: "Personalized outreach waiting for your approval",
      cta: "Review",
    });
  if (!agent.healthy)
    actions.push({
      icon: Linkedin,
      label: "LinkedIn disconnected",
      detail: agent.healthNote ?? "Reconnect to resume outreach",
      cta: "Reconnect",
      urgent: true,
    });
  if (agent.status === "Paused")
    actions.push({
      icon: Play,
      label: "Discovery paused",
      detail: "This agent stopped scanning 3 days ago",
      cta: "Resume scanning",
    });
  if (agent.id === "eu-saas")
    actions.push({
      icon: Coins,
      label: "Credits running low",
      detail: "≈4 days of discovery left at the current pace",
      cta: "Top up",
      urgent: true,
    });

  return (
    <div className="space-y-6">
      <dl className="grid grid-cols-2 gap-3 sm:grid-cols-3 xl:grid-cols-6">
        {stats.map((stat) => (
          <Card key={stat.label} className="px-4 py-4">
            <dt className="text-[12px] leading-snug text-mist">{stat.label}</dt>
            <dd className="mt-1.5 text-[24px] font-semibold tracking-tight text-ink">
              {stat.value.toLocaleString()}
            </dd>
          </Card>
        ))}
      </dl>

      <div className="grid gap-6 lg:grid-cols-[1fr_360px]">
        {/* Funnel */}
        <Card className="min-w-0 p-6">
          <h2 className="text-[15px] font-semibold text-ink">Pipeline flow</h2>
          <p className="mt-0.5 text-[13px] text-mist">
            From discovery to conversation, all time
          </p>
          <div className="mt-6 space-y-4">
            {funnel.map((step, i) => {
              const pct = Math.max((step.value / max) * 100, 4);
              return (
                <div key={step.label} className="flex items-center gap-3">
                  <span className="w-24 shrink-0 text-[12px] font-medium text-ink-soft sm:w-28">
                    {step.label}
                  </span>
                  <div className="h-7 flex-1 rounded-md bg-paper">
                    <div
                      className={cn(
                        "flex h-full items-center rounded-md px-2",
                        i === funnel.length - 1 ? "bg-leaf-600" : "bg-leaf-200",
                      )}
                      style={{ width: `${pct}%` }}
                    >
                      <span
                        className={cn(
                          "text-[12px] font-semibold whitespace-nowrap",
                          i === funnel.length - 1 ? "text-white" : "text-leaf-900",
                        )}
                      >
                        {step.value.toLocaleString()}
                      </span>
                    </div>
                  </div>
                  {i < funnel.length - 1 && (
                    <span className="hidden w-12 shrink-0 text-right text-[11px] text-mist sm:block">
                      {Math.round((funnel[i + 1].value / step.value) * 100)}%
                    </span>
                  )}
                  {i === funnel.length - 1 && (
                    <span className="hidden w-12 shrink-0 sm:block" aria-hidden />
                  )}
                </div>
              );
            })}
          </div>
        </Card>

        {/* Actions */}
        <Card className="min-w-0 p-6">
          <h2 className="text-[15px] font-semibold text-ink">Needs your attention</h2>
          {actions.length === 0 ? (
            <p className="mt-3 text-[13px] text-mist">
              Nothing right now — the agent is running smoothly.
            </p>
          ) : (
            <ul className="mt-4 space-y-3">
              {actions.map((a) => (
                <li
                  key={a.label}
                  className="flex items-start gap-3 rounded-xl border border-ink/6 bg-cream/60 p-3.5"
                >
                  <span
                    className={cn(
                      "mt-0.5 flex size-8 shrink-0 items-center justify-center rounded-full",
                      a.urgent
                        ? "bg-amber-50 text-amber-600"
                        : "bg-leaf-50 text-leaf-700",
                    )}
                    aria-hidden
                  >
                    <a.icon className="size-3.5" strokeWidth={2.2} />
                  </span>
                  <div className="min-w-0 flex-1">
                    <p className="text-[13px] font-medium text-ink">{a.label}</p>
                    <p className="mt-0.5 text-[12px] leading-snug text-mist">
                      {a.detail}
                    </p>
                  </div>
                  <button
                    type="button"
                    className="shrink-0 rounded-full border border-ink/10 bg-white px-3 py-1.5 text-[12px] font-medium text-ink transition-colors outline-none hover:border-leaf-400 hover:text-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500"
                  >
                    {a.cta}
                  </button>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </div>
  );
}

/* ---------- Discovery ---------- */

function Discovery({
  companies: list,
  initialContacts,
}: {
  companies: Company[];
  initialContacts?: Contact[];
}) {
  const listContacts = initialContacts || contacts;
  const getContactById = (id: string) => {
    return listContacts.find((c) => c.id === id);
  };

  const [selectedId, setSelectedId] = useState<string | null>(null);
  const selected = list.find((c) => c.id === selectedId) ?? null;

  const statusTone: Record<Company["status"], string> = {
    Qualified: "border-leaf-200 bg-leaf-50 text-leaf-700",
    Reviewing: "border-amber-100 bg-amber-50 text-amber-600",
    "Not a fit": "border-ink/10 bg-paper text-mist",
  };

  return (
    <div className="grid items-start gap-6 lg:grid-cols-[1fr_380px]">
      <Card className="min-w-0">
        <ul className="divide-y divide-ink/6">
          {list.map((c) => (
            <li key={c.id}>
              <button
                type="button"
                onClick={() => setSelectedId(c.id === selectedId ? null : c.id)}
                aria-expanded={c.id === selectedId}
                className={cn(
                  "flex w-full items-center gap-3 px-4 py-4 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-inset sm:px-5",
                  c.id === selectedId ? "bg-leaf-50/60" : "hover:bg-cream",
                )}
              >
                <Avatar
                  initials={c.name[0]}
                  tint={c.status === "Qualified" ? "leaf" : c.status === "Reviewing" ? "amber" : "violet"}
                  className="rounded-xl"
                />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-[14px] font-semibold text-ink">
                    {c.name}
                    <span className="ml-2 font-normal text-mist">{c.location}</span>
                  </p>
                  <p className="truncate text-[12px] text-mist">
                    {c.domain} · {c.industry} · {c.discoveredAt}
                  </p>
                </div>
                <div className="hidden md:block">
                  <SignalPill>{c.signal}</SignalPill>
                </div>
                <span
                  className={cn(
                    "hidden rounded-full border px-2.5 py-0.5 text-[11px] font-medium whitespace-nowrap sm:inline-flex",
                    statusTone[c.status],
                  )}
                >
                  {c.status}
                </span>
                <FitBadge value={c.confidence} />
              </button>
            </li>
          ))}
        </ul>
      </Card>

      {/* Company profile */}
      <div className="min-w-0 lg:sticky lg:top-10">
        {selected ? (
          <Card className="p-6">
            <div className="flex items-start justify-between gap-3">
              <div>
                <h3 className="text-[17px] font-semibold text-ink">{selected.name}</h3>
                <p className="text-[13px] text-mist">
                  {selected.domain} · {selected.location}
                </p>
              </div>
              <button
                type="button"
                onClick={() => setSelectedId(null)}
                aria-label="Close company profile"
                className="flex size-8 items-center justify-center rounded-lg text-mist outline-none hover:bg-ink/4 hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
              >
                <X className="size-4" />
              </button>
            </div>

            <p className="mt-4 text-[13px] leading-relaxed text-ink-soft">
              {selected.profile.description}
            </p>

            <ProfileSection title="Products">
              <TagRow items={selected.profile.products} />
            </ProfileSection>
            <ProfileSection title="Technologies">
              <TagRow items={selected.profile.technologies} />
            </ProfileSection>

            <ProfileSection title="Buying signals">
              <ul className="space-y-2.5">
                {selected.profile.signals.map((s) => (
                  <li key={s.label} className="rounded-xl bg-amber-50 p-3">
                    <p className="text-[13px] font-medium text-amber-600">
                      {s.label}
                      <span className="ml-2 font-normal text-mist">{s.when}</span>
                    </p>
                    <p className="mt-1 text-[12px] leading-snug text-ink-soft">
                      {s.detail}
                    </p>
                  </li>
                ))}
              </ul>
            </ProfileSection>

            <ProfileSection title="Timeline">
              <ol className="space-y-2">
                {selected.profile.timeline.map((t, i) => (
                  <li key={i} className="flex gap-3 text-[12px]">
                    <span className="w-16 shrink-0 text-mist">{t.when}</span>
                    <span className="text-ink-soft">{t.event}</span>
                  </li>
                ))}
              </ol>
            </ProfileSection>

            {selected.profile.decisionMakerIds.length > 0 && (
              <ProfileSection title="Decision makers">
                <ul className="space-y-2">
                  {selected.profile.decisionMakerIds.map((id) => {
                    const person = getContactById(id);
                    if (!person) return null;
                    return (
                      <li key={id} className="flex items-center gap-3">
                        <Avatar initials={person.initials} tint={person.tint} />
                        <div className="min-w-0 flex-1">
                          <p className="text-[13px] font-medium text-ink">
                            {person.name}
                          </p>
                          <p className="text-[12px] text-mist">{person.role}</p>
                        </div>
                        <StatusBadge status={person.status} />
                      </li>
                    );
                  })}
                </ul>
              </ProfileSection>
            )}
          </Card>
        ) : (
          <Card className="flex min-h-40 items-center justify-center border-dashed p-6 text-center">
            <p className="max-w-56 text-[13px] leading-relaxed text-mist">
              Select a company to see its full profile, signals, and decision makers.
            </p>
          </Card>
        )}
      </div>
    </div>
  );
}

function ProfileSection({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <div className="mt-5 border-t border-ink/6 pt-4">
      <h4 className="text-[11px] font-semibold tracking-[0.08em] text-mist uppercase">
        {title}
      </h4>
      <div className="mt-2.5">{children}</div>
    </div>
  );
}

function TagRow({ items }: { items: string[] }) {
  return (
    <div className="flex flex-wrap gap-1.5">
      {items.map((item) => (
        <span
          key={item}
          className="rounded-full border border-ink/8 bg-cream px-2.5 py-0.5 text-[12px] text-ink-soft"
        >
          {item}
        </span>
      ))}
    </div>
  );
}


/* ---------- Queue ---------- */

function Queue({
  agentId,
  initialDrafts,
  initialContacts,
}: {
  agentId: string;
  initialDrafts?: Draft[];
  initialContacts?: Contact[];
}) {
  const [decided, setDecided] = useState<Record<string, "approved" | "regenerating">>({});
  const listDrafts = initialDrafts || drafts;
  const listContacts = initialContacts || contacts;

  const getContactById = (id: string) => {
    return listContacts.find((c) => c.id === id);
  };

  const list = listDrafts.filter((d) => getContactById(d.contactId)?.agentId === agentId);

  if (list.length === 0)
    return (
      <Card className="flex min-h-40 items-center justify-center border-dashed p-6">
        <p className="text-[13px] text-mist">No drafts waiting for approval.</p>
      </Card>
    );

  return (
    <div className="max-w-3xl space-y-4">
      {list.map((d) => {
        const person = getContactById(d.contactId);
        if (!person) return null;
        const state = decided[d.id];
        return (
          <Card key={d.id} className="overflow-hidden">
            <div className="flex items-center gap-3 border-b border-ink/6 px-5 py-4">
              <Avatar initials={person.initials} tint={person.tint} />
              <div className="min-w-0 flex-1">
                <p className="text-[14px] font-semibold text-ink">{d.subject}</p>
                <p className="text-[12px] text-mist">
                  To {person.name} · {person.role}, {person.company}
                </p>
              </div>
              {state === "approved" && (
                <span className="inline-flex items-center gap-1 rounded-full bg-leaf-600 px-2.5 py-0.5 text-[11px] font-medium text-white">
                  <Check className="size-3" /> Approved
                </span>
              )}
            </div>

            <div className="grid gap-0 md:grid-cols-2 md:divide-x md:divide-ink/6">
              <div className="p-5">
                <h4 className="flex items-center gap-1.5 text-[11px] font-semibold tracking-[0.08em] text-mist uppercase">
                  <Mail className="size-3.5" /> Email
                </h4>
                <p className="mt-2.5 text-[13px] leading-relaxed whitespace-pre-line text-ink-soft">
                  {d.email}
                </p>
              </div>
              <div className="border-t border-ink/6 p-5 md:border-t-0">
                <h4 className="flex items-center gap-1.5 text-[11px] font-semibold tracking-[0.08em] text-mist uppercase">
                  <Linkedin className="size-3.5" /> LinkedIn
                </h4>
                <p className="mt-2.5 text-[13px] leading-relaxed text-ink-soft">
                  {d.linkedinMessage}
                </p>
                <div className="mt-5 rounded-xl bg-violet-50 p-3.5">
                  <p className="text-[11px] font-semibold tracking-[0.08em] text-violet-600 uppercase">
                    Why this message
                  </p>
                  <p className="mt-1.5 text-[12px] leading-relaxed text-ink-soft">
                    {d.why}
                  </p>
                </div>
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2 border-t border-ink/6 bg-cream/60 px-5 py-3.5">
              <button
                type="button"
                disabled={state === "approved"}
                onClick={() => setDecided((m) => ({ ...m, [d.id]: "approved" }))}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-full bg-leaf-600 px-4 text-[13px] font-medium text-white transition-colors outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2 disabled:opacity-50"
              >
                <Check className="size-3.5" strokeWidth={2.4} />
                Approve
              </button>
              <button
                type="button"
                className="inline-flex min-h-10 items-center gap-1.5 rounded-full border border-ink/10 bg-white px-4 text-[13px] font-medium text-ink transition-colors outline-none hover:border-ink/25 focus-visible:ring-2 focus-visible:ring-leaf-500"
              >
                <PenLine className="size-3.5" />
                Edit
              </button>
              <button
                type="button"
                onClick={() => setDecided((m) => ({ ...m, [d.id]: "regenerating" }))}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-full border border-ink/10 bg-white px-4 text-[13px] font-medium text-ink transition-colors outline-none hover:border-ink/25 focus-visible:ring-2 focus-visible:ring-leaf-500"
              >
                <RefreshCw
                  className={cn("size-3.5", state === "regenerating" && "animate-spin")}
                />
                Regenerate
              </button>
            </div>
          </Card>
        );
      })}
    </div>
  );
}

/* ---------- Settings ---------- */

function AgentSettings({ agent }: { agent: Agent }) {
  const s = agent.settings;
  const fields: { label: string; value: string; multiline?: boolean }[] = [
    { label: "Website", value: s.website },
    { label: "ICP", value: agent.icp, multiline: true },
    { label: "Target industries", value: s.industries.join(", ") },
    { label: "Countries", value: s.countries.join(", ") },
    { label: "Company size", value: s.companySize },
    { label: "Decision makers", value: s.decisionMakers.join(", ") },
    { label: "Buying signals", value: s.buyingSignals.join(", ") },
    { label: "Competitors", value: s.competitors.join(", ") },
    { label: "Qualification rules", value: s.qualificationRules, multiline: true },
    { label: "Schedule", value: s.schedule },
    { label: "LinkedIn account", value: s.linkedinAccount },
    { label: "LLM provider", value: s.llmProvider },
  ];

  return (
    <form
      className="max-w-2xl space-y-5"
      onSubmit={(e) => e.preventDefault()}
    >
      <Card className="divide-y divide-ink/6">
        {fields.map((f) => {
          const id = `agent-${f.label.toLowerCase().replace(/\s+/g, "-")}`;
          return (
            <div key={f.label} className="grid gap-1.5 px-5 py-4 sm:grid-cols-[180px_1fr] sm:items-start sm:gap-4">
              <label htmlFor={id} className="pt-2 text-[13px] font-medium text-ink-soft">
                {f.label}
              </label>
              {f.multiline ? (
                <textarea
                  id={id}
                  defaultValue={f.value}
                  rows={3}
                  className="w-full rounded-xl border border-ink/10 bg-cream/60 px-3.5 py-2.5 text-[13px] leading-relaxed text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
                />
              ) : (
                <input
                  id={id}
                  type="text"
                  defaultValue={f.value}
                  className="min-h-11 w-full rounded-xl border border-ink/10 bg-cream/60 px-3.5 text-[13px] text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
                />
              )}
            </div>
          );
        })}
      </Card>
      <div className="flex items-center gap-3">
        <button
          type="submit"
          className="inline-flex min-h-11 items-center gap-2 rounded-full bg-leaf-600 px-5 text-[14px] font-medium text-white transition-colors outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2"
        >
          Save changes
          <ArrowRight className="size-4" />
        </button>
        <p className="flex items-center gap-1.5 text-[12px] text-mist">
          <CircleAlert className="size-3.5" />
          Changes apply to the next discovery run.
        </p>
      </div>
    </form>
  );
}
