"use client";

import {
  useState,
  useTransition,
  useRef,
  useEffect,
  type FormEvent,
  type ReactNode,
  type Ref,
} from "react";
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
import { getAgentContacts, setLeadsSourcing } from "@/lib/api/agents";
import {
  getInviteQueue,
  getOutreachApprovals,
  approveOutreachMessage,
  editOutreachMessage,
} from "@/lib/api/outreachQueue";
import {
  tintFor,
  initialsFor,
  type QueueItem,
  type OutreachItem,
} from "@/lib/api/outreachQueue.types";
import { LinkedInSenderSettings } from "@/components/LinkedInSenderSettings";
import { AgentOpsModules } from "@/components/agent/AgentOpsModules";
import {
  type Agent,
  activities,
  contacts,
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
  StatusBadge,
} from "@/components/ui";
import { cn } from "@/lib/cn";

const TABS = [
  "Overview",
  "Contacts",
  "Queue",
  "Outreach",
  "Activity",
  "Settings",
] as const;
type Tab = (typeof TABS)[number];

export function AgentWorkspace({
  agent,
  initialContacts,
  initialDrafts,
  initialActivities,
}: {
  agent: Agent;
  /** @deprecated Discovery tab removed - kept optional for call-site compat. */
  initialCompanies?: Company[];
  initialContacts?: Contact[];
  initialDrafts?: Draft[];
  initialActivities?: Activity[];
}) {
  // Default to Contacts - primary surface for unique ICP warm leads (not raw signal spam).
  const [tab, setTab] = useState<Tab>("Contacts");
  // Set when the ops module's "Connect LinkedIn" sends the user to Settings, so
  // the Senders card opens expanded instead of making them hunt for it.
  const [focusSenders, setFocusSenders] = useState(false);
  const reduceMotion = useReducedMotion();
  const running = agent.status === "Running";
  const listening = running && agent.leadsSourcingEnabled !== false;

  const [liveContacts, setLiveContacts] = useState<Contact[] | null>(
    initialContacts ?? null,
  );
  const [latestNewId, setLatestNewId] = useState<string | null>(null);
  const knownIdsRef = useRef<Set<string>>(
    new Set((initialContacts ?? []).map((c) => c.id)),
  );

  // Keep SSR updates in sync when parent refreshes.
  useEffect(() => {
    if (initialContacts) {
      setLiveContacts(initialContacts);
      for (const c of initialContacts) knownIdsRef.current.add(c.id);
    }
  }, [initialContacts]);

  // Progressive 1-by-1: poll contacts while agent is listening (safe backend is slow; UI feels live).
  useEffect(() => {
    if (!listening) return;
    let cancelled = false;
    const tick = async () => {
      try {
        const next = await getAgentContacts(agent.id);
        if (cancelled || !Array.isArray(next)) return;
        let newest: string | null = null;
        for (const c of next) {
          if (!knownIdsRef.current.has(c.id)) {
            knownIdsRef.current.add(c.id);
            newest = c.id;
          }
        }
        setLiveContacts(next);
        if (newest) setLatestNewId(newest);
      } catch {
        // ignore transient poll errors
      }
    };
    void tick();
    const id = setInterval(tick, 5000);
    return () => {
      cancelled = true;
      clearInterval(id);
    };
  }, [agent.id, listening]);

  const listContacts = liveContacts || initialContacts || contacts;
  const getContactById = (id: string) => {
    return listContacts.find((c) => c.id === id);
  };

  const agentContacts = listContacts.filter((c) => !c.agentId || c.agentId === agent.id);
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
        {listening && (
          <p className="mt-2 text-[12.5px] text-leaf-700">
            Active · Lead discovery · LinkedIn for invites & messages only
          </p>
        )}
      </div>

      {/* Live ops: next 14h discovery batch + LinkedIn auto-outreach (real DB state) */}
      <AgentOpsModules
        agentId={agent.id}
        onConnectLinkedIn={() => {
          setTab("Settings");
          setFocusSenders(true);
        }}
      />

      {/* Tabs */}
      <div
        role="tablist"
        aria-label="Agent workspace sections"
        className="flex gap-1 overflow-x-auto border-b border-ink/8 pb-px"
      >
        {TABS.map((t) => {
          const active = t === tab;
          const count =
            t === "Outreach" && agentDrafts.length > 0 ? agentDrafts.length : null;
          return (
            <button
              key={t}
              role="tab"
              aria-selected={active}
              onClick={() => {
                setTab(t);
                setFocusSenders(false);
              }}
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
          {tab === "Contacts" && (
            <ContactsView
              initialContacts={agentContacts}
              listening={listening}
              latestNewId={latestNewId}
            />
          )}
          {tab === "Queue" && <Queue agentId={agent.id} />}
          {tab === "Outreach" && <Outreach agentId={agent.id} />}
          {tab === "Activity" && (
            <Card className="max-w-2xl p-6">
              <ActivityFeed items={agentActivities} />
            </Card>
          )}
          {tab === "Settings" && (
            <AgentSettings agent={agent} focusSenders={focusSenders} />
          )}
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
                Uses your LinkedIn session at a safe pace. New matches stream into Contacts one by one.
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
              Agent is paused - sourcing runs resume when the agent is running.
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
              Nothing right now - the agent is running smoothly.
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

/* ---------- Queue (connection-invitation lifecycle) ---------- */

// Small 1-3 fire indicator, mirroring the Contacts table's fit score.
function MiniFire({ confidence }: { confidence: number }) {
  const filled = confidence >= 80 ? 3 : confidence >= 55 ? 2 : 1;
  return (
    <span
      className="inline-flex items-center gap-0.5"
      title={`Fit score ${Math.round(confidence)} / 100`}
    >
      {[1, 2, 3].map((i) => (
        <span
          key={i}
          className={cn("text-[13px] leading-none select-none", i <= filled ? "opacity-100" : "opacity-20")}
        >
          🔥
        </span>
      ))}
    </span>
  );
}

function Queue({ agentId }: { agentId: string }) {
  const [items, setItems] = useState<QueueItem[] | null>(null);

  useEffect(() => {
    let cancelled = false;
    const tick = async () => {
      try {
        const next = await getInviteQueue(agentId);
        if (!cancelled) setItems(next);
      } catch {
        /* ignore transient poll errors */
      }
    };
    void tick();
    const id = setInterval(tick, 15000);
    return () => {
      cancelled = true;
      clearInterval(id);
    };
  }, [agentId]);

  const toSend = items?.filter((i) => i.step === "to_send").length ?? 0;
  const pending = items?.filter((i) => i.step === "pending").length ?? 0;

  return (
    <div className="space-y-4">
      <div className="rounded-2xl border border-ink/8 bg-cream/40 px-5 py-4">
        <h2 className="text-[14px] font-semibold text-ink">Connection queue</h2>
        <p className="mt-1 max-w-2xl text-[12.5px] leading-relaxed text-mist">
          Every 24h the top <strong className="font-medium text-ink">10</strong> leads get a
          connection request (max <strong className="font-medium text-ink">10 invites / 24h</strong>).
          A request moves from <em>to be sent</em> → <em>invitation pending</em>; once accepted, the
          first message opens for approval in <strong className="font-medium text-ink">Outreach</strong>.
          Invites unaccepted after <strong className="font-medium text-ink">5 days</strong> are removed
          automatically.
        </p>
        {items && (
          <div className="mt-3 flex flex-wrap gap-2 text-[11px] font-medium">
            <span className="inline-flex items-center gap-1 rounded-full bg-amber-50 px-2.5 py-1 text-amber-800">
              {toSend} to send
            </span>
            <span className="inline-flex items-center gap-1 rounded-full bg-[#0A66C2]/10 px-2.5 py-1 text-[#0A66C2]">
              {pending} pending
            </span>
          </div>
        )}
      </div>

      {items === null ? (
        <Card className="flex min-h-32 items-center justify-center border-dashed p-6">
          <p className="text-[13px] text-mist">Loading the queue…</p>
        </Card>
      ) : items.length === 0 ? (
        <Card className="flex min-h-32 items-center justify-center border-dashed p-6">
          <p className="text-[13px] text-mist">
            No invitations in flight. Top leads appear here at the next 24h window.
          </p>
        </Card>
      ) : (
        <div className="overflow-x-auto rounded-2xl border border-ink/8 bg-white">
          <table className="w-full min-w-[680px] border-collapse text-[13px]">
            <thead>
              <tr className="border-b border-ink/8">
                {["CONTACT", "SIGNAL", "SCORE", "STATUS", "NEXT STEP"].map((h) => (
                  <th
                    key={h}
                    className="px-4 py-3 text-left text-[11px] font-semibold tracking-[0.08em] text-mist first:pl-5 last:pr-5"
                  >
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-ink/6">
              {items.map((q) => (
                <tr key={q.inviteId} className="hover:bg-paper/60">
                  <td className="px-4 py-3 pl-5">
                    <div className="flex items-center gap-3 min-w-[180px] max-w-[240px]">
                      <Avatar
                        initials={initialsFor(q.name)}
                        tint={tintFor(q.personId || q.inviteId)}
                        photoUrl={q.photoUrl}
                        name={q.name}
                        linkedinUrl={q.linkedinUrl}
                        className="size-9 shrink-0"
                      />
                      <div className="min-w-0">
                        <p className="truncate font-semibold text-ink leading-tight">{q.name}</p>
                        <p className="truncate text-[12px] text-ink-soft leading-tight mt-0.5">{q.role}</p>
                        <p className="truncate text-[11px] text-mist leading-tight mt-0.5">{q.company}</p>
                      </div>
                    </div>
                  </td>
                  <td className="px-4 py-3 max-w-[240px]">
                    <p className="text-[12px] text-ink-soft leading-snug line-clamp-2">
                      {q.signal || "—"}
                    </p>
                  </td>
                  <td className="px-4 py-3">
                    <MiniFire confidence={q.confidence} />
                  </td>
                  <td className="px-4 py-3">
                    <span
                      className={cn(
                        "inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-[11px] font-medium whitespace-nowrap",
                        q.step === "pending"
                          ? "bg-[#0A66C2]/10 text-[#0A66C2]"
                          : "bg-amber-50 text-amber-800",
                      )}
                    >
                      {q.step === "pending" ? (
                        <Linkedin className="size-3" fill="currentColor" strokeWidth={0} />
                      ) : (
                        <ArrowRight className="size-3" />
                      )}
                      {q.stepLabel}
                    </span>
                  </td>
                  <td className="px-4 py-3">
                    <span className="text-[12px] text-mist">{q.nextStep}</span>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

/* ---------- Outreach (post-accept message approval) ---------- */

function Outreach({ agentId }: { agentId: string }) {
  const [items, setItems] = useState<OutreachItem[] | null>(null);
  const [refreshKey, setRefreshKey] = useState(0);

  useEffect(() => {
    let cancelled = false;
    const tick = async () => {
      try {
        const next = await getOutreachApprovals(agentId);
        if (!cancelled) setItems(next);
      } catch {
        /* ignore */
      }
    };
    void tick();
    const id = setInterval(tick, 15000);
    return () => {
      cancelled = true;
      clearInterval(id);
    };
  }, [agentId, refreshKey]);

  const reload = () => setRefreshKey((k) => k + 1);

  return (
    <div className="max-w-3xl space-y-4">
      <div className="rounded-2xl border border-ink/8 bg-cream/40 px-5 py-4">
        <h2 className="text-[14px] font-semibold text-ink">Outreach — first messages</h2>
        <p className="mt-1 text-[12.5px] leading-relaxed text-mist">
          A draft opens here as soon as the invitation is sent — approve it right away. Once they
          accept, an approved message is delivered automatically after a{" "}
          <strong className="font-medium text-ink">5–10 min</strong> human-like wait (max{" "}
          <strong className="font-medium text-ink">10 messages / 24h</strong>). Edit the copy first
          if you want.
        </p>
      </div>

      {items === null ? (
        <Card className="flex min-h-32 items-center justify-center border-dashed p-6">
          <p className="text-[13px] text-mist">Loading…</p>
        </Card>
      ) : items.length === 0 ? (
        <Card className="flex min-h-32 items-center justify-center border-dashed p-6">
          <p className="text-[13px] text-mist">
            No accepted connections yet. Messages appear here as invitations get accepted.
          </p>
        </Card>
      ) : (
        items.map((it) => <OutreachCard key={it.inviteId} item={it} onChanged={reload} />)
      )}
    </div>
  );
}

function OutreachCard({ item, onChanged }: { item: OutreachItem; onChanged: () => void }) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState(item.message);
  const [pending, startTransition] = useTransition();
  const [err, setErr] = useState("");

  useEffect(() => {
    if (!editing) setDraft(item.message);
  }, [item.message, editing]);

  const approve = () => {
    if (!item.messageId) return;
    setErr("");
    startTransition(async () => {
      const res = await approveOutreachMessage(item.messageId!);
      if (!res.ok) {
        setErr(res.error || "Could not approve.");
        return;
      }
      onChanged();
    });
  };

  const saveEdit = () => {
    if (!item.messageId) return;
    setErr("");
    startTransition(async () => {
      const res = await editOutreachMessage(item.messageId!, draft);
      if (!res.ok) {
        setErr(res.error || "Could not save.");
        return;
      }
      setEditing(false);
      onChanged();
    });
  };

  const statusBadge = () => {
    switch (item.status) {
      case "sent":
        return (
          <span className="inline-flex items-center gap-1 rounded-full bg-leaf-600 px-2.5 py-0.5 text-[11px] font-medium text-white">
            <Check className="size-3" /> Sent
          </span>
        );
      case "approved":
        return item.connectionAccepted ? (
          <span className="inline-flex items-center gap-1 rounded-full bg-leaf-50 px-2.5 py-0.5 text-[11px] font-medium text-leaf-700">
            <RefreshCw className="size-3 animate-spin" /> Sending…
          </span>
        ) : (
          <span className="inline-flex items-center gap-1 rounded-full bg-leaf-50 px-2.5 py-0.5 text-[11px] font-medium text-leaf-700">
            <Check className="size-3" /> Approved · waiting to accept
          </span>
        );
      case "failed":
        return (
          <span className="inline-flex items-center gap-1 rounded-full bg-amber-50 px-2.5 py-0.5 text-[11px] font-medium text-amber-800">
            <CircleAlert className="size-3" /> Send failed
          </span>
        );
      case "generating":
        return (
          <span className="inline-flex items-center gap-1 rounded-full bg-ink/5 px-2.5 py-0.5 text-[11px] font-medium text-mist">
            Draft generating…
          </span>
        );
      default:
        return (
          <span className="inline-flex items-center gap-1 rounded-full bg-amber-50 px-2.5 py-0.5 text-[11px] font-medium text-amber-800">
            Needs approval
          </span>
        );
    }
  };

  const canAct = item.status === "pending_approval" && !!item.messageId;

  return (
    <Card className="overflow-hidden">
      <div className="flex items-center gap-3 border-b border-ink/6 px-5 py-4">
        <Avatar
          initials={initialsFor(item.name)}
          tint={tintFor(item.personId || item.inviteId)}
          photoUrl={item.photoUrl}
          name={item.name}
          linkedinUrl={item.linkedinUrl}
        />
        <div className="min-w-0 flex-1">
          <p className="text-[14px] font-semibold text-ink">{item.name}</p>
          <p className="text-[12px] text-mist">
            {item.role}
            {item.company ? ` · ${item.company}` : ""}
          </p>
        </div>
        <div className="flex flex-col items-end gap-1.5">
          <span
            className={cn(
              "inline-flex items-center gap-1 rounded-full px-2.5 py-0.5 text-[11px] font-medium whitespace-nowrap",
              item.connectionAccepted
                ? "bg-leaf-50 text-leaf-700"
                : "bg-[#0A66C2]/10 text-[#0A66C2]",
            )}
          >
            <Linkedin className="size-3" fill="currentColor" strokeWidth={0} />
            {item.connectionAccepted ? "Connected" : "Invitation pending"}
          </span>
          {statusBadge()}
        </div>
      </div>

      <div className="p-5">
        <h4 className="flex items-center gap-1.5 text-[11px] font-semibold tracking-[0.08em] text-mist uppercase">
          <Linkedin className="size-3.5" /> First message
        </h4>
        {editing ? (
          <textarea
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            rows={5}
            className="mt-2.5 w-full rounded-xl border border-ink/10 bg-white p-3 text-[13px] leading-relaxed text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
          />
        ) : (
          <p className="mt-2.5 text-[13px] leading-relaxed whitespace-pre-line text-ink-soft">
            {item.message || "The message is being generated — check back shortly."}
          </p>
        )}
        {item.sendError && item.status === "failed" ? (
          <p className="mt-2 text-[12px] text-amber-800">Last error: {item.sendError}</p>
        ) : null}
        {err ? (
          <p className="mt-2 text-[12px] font-medium text-amber-800" role="alert">
            {err}
          </p>
        ) : null}
      </div>

      {canAct && (
        <div className="flex flex-wrap items-center gap-2 border-t border-ink/6 bg-cream/60 px-5 py-3.5">
          {editing ? (
            <>
              <button
                type="button"
                disabled={pending}
                onClick={saveEdit}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-full bg-ink px-4 text-[13px] font-medium text-white transition-colors outline-none hover:bg-ink/80 focus-visible:ring-2 focus-visible:ring-leaf-500 disabled:opacity-50"
              >
                <Check className="size-3.5" strokeWidth={2.4} />
                Save
              </button>
              <button
                type="button"
                disabled={pending}
                onClick={() => {
                  setEditing(false);
                  setDraft(item.message);
                }}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-full border border-ink/10 bg-white px-4 text-[13px] font-medium text-ink transition-colors outline-none hover:border-ink/25 focus-visible:ring-2 focus-visible:ring-leaf-500"
              >
                <X className="size-3.5" />
                Cancel
              </button>
            </>
          ) : (
            <>
              <button
                type="button"
                disabled={pending}
                onClick={approve}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-full bg-leaf-600 px-4 text-[13px] font-medium text-white transition-colors outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2 disabled:opacity-50"
              >
                <Check className="size-3.5" strokeWidth={2.4} />
                {item.connectionAccepted ? "Approve & send" : "Approve"}
              </button>
              <button
                type="button"
                disabled={pending}
                onClick={() => setEditing(true)}
                className="inline-flex min-h-10 items-center gap-1.5 rounded-full border border-ink/10 bg-white px-4 text-[13px] font-medium text-ink transition-colors outline-none hover:border-ink/25 focus-visible:ring-2 focus-visible:ring-leaf-500"
              >
                <PenLine className="size-3.5" />
                Edit
              </button>
            </>
          )}
        </div>
      )}
    </Card>
  );
}

/* ---------- Settings ---------- */

function Toggle({
  checked,
  onChange,
  id,
}: {
  checked: boolean;
  onChange: (v: boolean) => void;
  id: string;
}) {
  return (
    <button
      type="button"
      id={id}
      role="switch"
      aria-checked={checked}
      onClick={() => onChange(!checked)}
      className={cn(
        "relative h-6 w-11 shrink-0 rounded-full transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500",
        checked ? "bg-leaf-600" : "bg-ink/15",
      )}
    >
      <span
        className={cn(
          "absolute top-0.5 left-0.5 size-5 rounded-full bg-white shadow transition-transform",
          checked && "translate-x-5",
        )}
      />
    </button>
  );
}

function SettingSection({
  title,
  children,
  sectionRef,
}: {
  title: string;
  children: ReactNode;
  sectionRef?: Ref<HTMLElement>;
}) {
  return (
    <section ref={sectionRef} className="scroll-mt-6 space-y-3">
      <h2 className="text-[15px] font-semibold text-ink">{title}</h2>
      <Card className="divide-y divide-ink/6">{children}</Card>
    </section>
  );
}

function AgentSettings({
  agent,
  focusSenders = false,
}: {
  agent: Agent;
  focusSenders?: boolean;
}) {
  const s = agent.settings;
  const storageKey = `agent-settings-${agent.id}`;
  const sendersRef = useRef<HTMLElement | null>(null);

  useEffect(() => {
    if (!focusSenders) return;
    sendersRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
  }, [focusSenders]);

  const [agentName, setAgentName] = useState(agent.name);
  const [excludeFirstDegree, setExcludeFirstDegree] = useState(s.excludeFirstDegree ?? true);
  const [language, setLanguage] = useState(s.campaignLanguage ?? "English");
  const [goal, setGoal] = useState<"warm_conversations" | "book_demos">(
    s.campaignGoal ?? "warm_conversations",
  );
  const [tone, setTone] = useState<"professional" | "conversational" | "direct">(
    s.messageTone ?? "professional",
  );
  const [savedFlash, setSavedFlash] = useState(false);

  // Restore per-agent prefs after mount (avoid SSR/localStorage mismatch).
  useEffect(() => {
    try {
      const raw = localStorage.getItem(storageKey);
      if (!raw) return;
      const saved = JSON.parse(raw) as Partial<Agent["settings"]> & { agentName?: string };
      if (saved.agentName) setAgentName(saved.agentName);
      if (typeof saved.excludeFirstDegree === "boolean") setExcludeFirstDegree(saved.excludeFirstDegree);
      if (saved.campaignLanguage) setLanguage(saved.campaignLanguage);
      if (saved.campaignGoal === "warm_conversations" || saved.campaignGoal === "book_demos") {
        setGoal(saved.campaignGoal);
      }
      if (
        saved.messageTone === "professional" ||
        saved.messageTone === "conversational" ||
        saved.messageTone === "direct"
      ) {
        setTone(saved.messageTone);
      }
    } catch {
      /* ignore */
    }
  }, [storageKey]);

  const liConnected = s.linkedinConnected;
  const gConnected = s.googleConnected;
  const gEmail = s.googleAccount || "Not connected";

  const onSave = (e: FormEvent) => {
    e.preventDefault();
    const payload = {
      agentName,
      excludeFirstDegree,
      campaignLanguage: language,
      campaignGoal: goal,
      messageTone: tone,
    };
    try {
      localStorage.setItem(storageKey, JSON.stringify(payload));
      setSavedFlash(true);
      setTimeout(() => setSavedFlash(false), 2000);
    } catch {
      /* ignore quota */
    }
  };

  return (
    <div className="mx-auto max-w-2xl space-y-8">
      {/* Senders: Connect LinkedIn here (not onboarding). Email + li_at session cookie. */}
      <SettingSection title="Senders" sectionRef={sendersRef}>
        <p className="border-b border-ink/6 px-5 py-3 text-[12px] leading-relaxed text-ink-soft">
          Connect your LinkedIn account with its email and li_at session cookie to automate
          invites and messages. Safe caps: 10 invites/day, 11 messages/day, human-like pacing.
        </p>
        <LinkedInSenderSettings
          compact
          defaultOpen={focusSenders && !liConnected}
          initial={{
            connected: liConnected,
            email: s.linkedinAccount || "",
            cookieHint: liConnected ? "•••• saved" : "",
          }}
        />
        <div className="flex flex-wrap items-center gap-3 px-5 py-4">
          <span
            className={cn(
              "flex size-10 items-center justify-center rounded-xl",
              gConnected ? "bg-amber-50 text-amber-700" : "bg-paper text-mist",
            )}
          >
            <Mail className="size-5" />
          </span>
          <div className="min-w-0 flex-1">
            <p className="text-[13px] font-semibold text-ink">Google sender</p>
            <p className="truncate text-[12px] text-ink-soft">
              {gConnected ? gEmail : "Not connected"}
            </p>
            {gConnected ? (
              <p className="mt-0.5 text-[11px] text-mist">0/2 today · Ramping up</p>
            ) : null}
          </div>
          <span
            className={cn(
              "rounded-full px-2.5 py-1 text-[11px] font-semibold",
              gConnected ? "bg-leaf-50 text-leaf-800" : "bg-ink/5 text-mist",
            )}
          >
            {gConnected ? "Connected" : "Coming soon"}
          </span>
        </div>
      </SettingSection>

      <form className="space-y-8" onSubmit={onSave}>
      {/* Agent name */}
      <SettingSection title="Agent Name">
        <div className="px-5 py-4">
          <input
            type="text"
            value={agentName}
            onChange={(e) => setAgentName(e.target.value)}
            className="min-h-11 w-full rounded-xl border border-ink/10 bg-cream/60 px-3.5 text-[14px] font-medium text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
            placeholder="e.g. Senders"
          />
        </div>
      </SettingSection>

      {/* Connection settings */}
      <SettingSection title="Connection Settings">
        <div className="flex items-start gap-4 px-5 py-4">
          <div className="min-w-0 flex-1">
            <p className="text-[13px] font-semibold text-ink">
              Automatically exclude first degree connections
            </p>
            <p className="mt-1 text-[12px] leading-relaxed text-ink-soft">
              Contacts who are already in your 1st network on LinkedIn will be
              automatically excluded from your outreach campaign.
            </p>
          </div>
          <Toggle
            id="exclude-first-degree"
            checked={excludeFirstDegree}
            onChange={setExcludeFirstDegree}
          />
        </div>
      </SettingSection>

      {/* AI generation */}
      <section className="space-y-3">
        <div>
          <h2 className="text-[15px] font-semibold text-ink">AI Generation Settings</h2>
          <p className="mt-1 text-[12px] text-mist">
            These settings only apply to newly generated messages, not messages already
            generated.
          </p>
        </div>
        <Card className="space-y-5 p-5">
          <div>
            <label htmlFor="campaign-lang" className="text-[13px] font-semibold text-ink">
              Campaign Language
            </label>
            <p className="mt-0.5 text-[12px] text-mist">
              Overrides your account language for newly generated messages.
            </p>
            <select
              id="campaign-lang"
              value={language}
              onChange={(e) => setLanguage(e.target.value)}
              className="mt-2 h-11 w-full max-w-xs rounded-xl border border-ink/10 bg-white px-3 text-[13px] text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
            >
              {["English", "Hindi", "Spanish", "French", "German", "Portuguese"].map((l) => (
                <option key={l} value={l}>
                  {l}
                </option>
              ))}
            </select>
          </div>

          <div>
            <p className="text-[13px] font-semibold text-ink">Campaign Goal</p>
            <div className="mt-2 grid gap-2 sm:grid-cols-2">
              {(
                [
                  {
                    id: "warm_conversations" as const,
                    title: "Start conversations with warm prospects",
                    desc: "Build relationships and nurture leads through personalized conversations",
                  },
                  {
                    id: "book_demos" as const,
                    title: "Book qualified sales calls/demos",
                    desc: "Direct approach to schedule meetings and product demonstrations",
                  },
                ] as const
              ).map((opt) => {
                const active = goal === opt.id;
                return (
                  <button
                    key={opt.id}
                    type="button"
                    onClick={() => setGoal(opt.id)}
                    className={cn(
                      "rounded-2xl border p-4 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500",
                      active
                        ? "border-leaf-500 bg-leaf-50/80 ring-1 ring-leaf-500/30"
                        : "border-ink/10 bg-white hover:border-ink/20",
                    )}
                  >
                    <p className="text-[13px] font-semibold text-ink">{opt.title}</p>
                    <p className="mt-1 text-[12px] leading-snug text-ink-soft">{opt.desc}</p>
                  </button>
                );
              })}
            </div>
          </div>

          <div>
            <p className="text-[13px] font-semibold text-ink">Message Tone</p>
            <div className="mt-2 grid gap-2 sm:grid-cols-3">
              {(
                [
                  { id: "professional" as const, title: "Professional", desc: "Formal, polished" },
                  { id: "conversational" as const, title: "Conversational", desc: "Friendly, casual" },
                  { id: "direct" as const, title: "Direct", desc: "Bold, confident" },
                ] as const
              ).map((opt) => {
                const active = tone === opt.id;
                return (
                  <button
                    key={opt.id}
                    type="button"
                    onClick={() => setTone(opt.id)}
                    className={cn(
                      "rounded-2xl border p-3.5 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500",
                      active
                        ? "border-leaf-500 bg-leaf-50/80 ring-1 ring-leaf-500/30"
                        : "border-ink/10 bg-white hover:border-ink/20",
                    )}
                  >
                    <p className="text-[13px] font-semibold text-ink">{opt.title}</p>
                    <p className="mt-0.5 text-[11px] text-ink-soft">{opt.desc}</p>
                  </button>
                );
              })}
            </div>
          </div>
        </Card>
      </section>

      {/* ICP read-only snapshot */}
      <SettingSection title="ICP (from campaign)">
        <div className="grid gap-1 px-5 py-4 text-[13px]">
          <p className="text-ink-soft">
            <span className="font-medium text-ink">Industries: </span>
            {s.industries.join(", ") || "-"}
          </p>
          <p className="text-ink-soft">
            <span className="font-medium text-ink">Decision makers: </span>
            {s.decisionMakers.join(", ") || "-"}
          </p>
          <p className="text-ink-soft">
            <span className="font-medium text-ink">Company size: </span>
            {s.companySize || "-"}
          </p>
          <p className="mt-1 text-[12px] text-mist">
            Edit ICP in onboarding / campaign setup. Discovery uses these filters for leads.
          </p>
        </div>
      </SettingSection>

      <div className="flex flex-wrap items-center gap-3 pb-8">
        <button
          type="submit"
          className="inline-flex min-h-11 items-center gap-2 rounded-full bg-leaf-600 px-5 text-[14px] font-medium text-white transition-colors outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2"
        >
          {savedFlash ? (
            <>
              <Check className="size-4" />
              Saved
            </>
          ) : (
            <>
              Save outreach settings
              <ArrowRight className="size-4" />
            </>
          )}
        </button>
        <p className="flex items-center gap-1.5 text-[12px] text-mist">
          <CircleAlert className="size-3.5" />
          LinkedIn account saves separately above. Outreach settings apply to new messages.
        </p>
      </div>
      </form>
    </div>
  );
}
