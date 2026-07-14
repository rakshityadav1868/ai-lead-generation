"use client";

import { useEffect, useRef, useState } from "react";
import { Linkedin, Search, Plus, MoreHorizontal, ExternalLink, Radio } from "lucide-react";
import { contacts, type Contact, type Agent } from "@/lib/data";
import { Avatar } from "@/components/ui";
import { cn } from "@/lib/cn";

// ── Fire score ──────────────────────────────────────────────────────────────
// Maps confidence (0–100) to 1–3 fires.
// 1 fire  = confidence < 55   (cool lead)
// 2 fires = confidence 55–79  (warm lead)
// 3 fires = confidence >= 80  (hot lead)
function FireScore({ confidence }: { confidence: number }) {
  const filled = confidence >= 80 ? 3 : confidence >= 55 ? 2 : 1;
  return (
    <span className="inline-flex items-center gap-0.5" aria-label={`Priority: ${filled} of 3`}>
      {[1, 2, 3].map((i) => (
        <span
          key={i}
          className={cn(
            "text-[15px] leading-none select-none",
            i <= filled ? "opacity-100" : "opacity-20",
          )}
        >
          🔥
        </span>
      ))}
    </span>
  );
}

// ── Formatted date ──────────────────────────────────────────────────────────
function fmtDate(iso: string): string {
  if (!iso) return "—";
  try {
    return new Intl.DateTimeFormat("en-US", {
      month: "numeric",
      day: "numeric",
      year: "2-digit",
      hour: "numeric",
      minute: "2-digit",
    }).format(new Date(iso));
  } catch {
    return iso;
  }
}

/**
 * Renders signal/why copy and turns "LinkedIn post" into a clickable link to
 * the actual post (proofUrl) when we have one.
 */
function TextWithPostLink({
  text,
  proofUrl,
  className,
}: {
  text: string;
  proofUrl?: string;
  className?: string;
}) {
  const url = (proofUrl || "").trim();
  if (!url || !/linkedin\s+post/i.test(text)) {
    return <span className={className}>{text}</span>;
  }
  // Split on "LinkedIn post" (any casing) and wrap matches as anchors.
  const parts = text.split(/(LinkedIn\s+post)/i);
  return (
    <span className={className}>
      {parts.map((part, i) =>
        /^LinkedIn\s+post$/i.test(part) ? (
          <a
            key={i}
            href={url}
            target="_blank"
            rel="noopener noreferrer"
            className="font-semibold text-[#0A66C2] underline decoration-[#0A66C2]/40 underline-offset-2 hover:decoration-[#0A66C2]"
            title={url}
          >
            {part}
          </a>
        ) : (
          <span key={i}>{part}</span>
        ),
      )}
    </span>
  );
}

// ── Filter tabs ─────────────────────────────────────────────────────────────
const FILTERS = ["All contacts", "Qualified", "Contacted", "Replied", "Meeting Booked"] as const;
type Filter = (typeof FILTERS)[number];

const filterToStatus: Record<Filter, string | null> = {
  "All contacts": null,
  Qualified: "Qualified",
  Contacted: "Contacted",
  Replied: "Replied",
  "Meeting Booked": "Meeting Booked",
};

export function ContactsView({
  initialContacts,
  initialAgents,
  listening = false,
  latestNewId,
}: {
  initialContacts?: Contact[];
  initialAgents?: Agent[];
  /** Agent is actively listening — empty state is calm, not "stuck". */
  listening?: boolean;
  /** Most recently arrived contact id — highlights 1-by-1 stream. */
  latestNewId?: string | null;
}) {
  const [filter, setFilter] = useState<Filter>("All contacts");
  const [search, setSearch] = useState("");
  const [flashIds, setFlashIds] = useState<Set<string>>(new Set());
  const seenRef = useRef<Set<string>>(new Set());

  const all = initialContacts ?? contacts;

  // Mark newly arrived rows for a soft highlight (1, then 1, then 1).
  useEffect(() => {
    const nextFlash = new Set<string>();
    for (const c of all) {
      if (!seenRef.current.has(c.id)) {
        if (seenRef.current.size > 0) {
          nextFlash.add(c.id);
        }
        seenRef.current.add(c.id);
      }
    }
    if (latestNewId) nextFlash.add(latestNewId);
    if (nextFlash.size === 0) return;
    setFlashIds((prev) => {
      const merged = new Set(prev);
      nextFlash.forEach((id) => merged.add(id));
      return merged;
    });
    const t = setTimeout(() => {
      setFlashIds((prev) => {
        const copy = new Set(prev);
        nextFlash.forEach((id) => copy.delete(id));
        return copy;
      });
    }, 2400);
    return () => clearTimeout(t);
  }, [all, latestNewId]);

  const list = all.filter((c) => {
    const statusOk = !filterToStatus[filter] || c.status === filterToStatus[filter];
    const q = search.toLowerCase();
    const searchOk =
      !q ||
      c.name.toLowerCase().includes(q) ||
      c.company.toLowerCase().includes(q) ||
      c.role.toLowerCase().includes(q) ||
      c.email.toLowerCase().includes(q);
    return statusOk && searchOk;
  });

  return (
    <div className="space-y-4">
      {listening && (
        <div
          className="flex items-start gap-2.5 rounded-2xl border border-leaf-200/80 bg-leaf-50/80 px-3.5 py-2.5"
          role="status"
        >
          <span className="mt-0.5 flex size-7 shrink-0 items-center justify-center rounded-lg bg-white text-leaf-600 shadow-sm">
            <Radio className="size-3.5" />
          </span>
          <div className="min-w-0">
            <p className="text-[13px] font-semibold text-ink">Active · watching for intent</p>
            <p className="mt-0.5 text-[12px] leading-snug text-mist">
              New matches show up here one by one — no long wait screen. Safe pacing protects your LinkedIn session.
            </p>
          </div>
        </div>
      )}

      {/* ── Top bar ── */}
      <div className="flex flex-wrap items-center gap-3">
        {/* Search */}
        <div className="relative flex-1 min-w-[200px] max-w-xs">
          <Search className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 size-3.5 text-mist" />
          <input
            type="search"
            placeholder="Search by name, email, company, job…"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            className="w-full h-9 rounded-xl border border-ink/10 bg-white pl-8 pr-3 text-[13px] text-ink placeholder:text-mist outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
          />
        </div>

        {/* Filter dropdown */}
        <select
          value={filter}
          onChange={(e) => setFilter(e.target.value as Filter)}
          className="h-9 rounded-xl border border-ink/10 bg-white px-3 text-[13px] text-ink outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
        >
          {FILTERS.map((f) => (
            <option key={f} value={f}>
              {f}
            </option>
          ))}
        </select>

        {/* Lead count */}
        <span className="text-[13px] text-ink-soft">{all.length} leads</span>

        {/* Add lead sources */}
        <button
          type="button"
          className="ml-auto inline-flex h-9 items-center gap-1.5 rounded-xl bg-ink px-4 text-[13px] font-medium text-white outline-none hover:bg-ink/80 focus-visible:ring-2 focus-visible:ring-leaf-500"
        >
          <Plus className="size-3.5" />
          Add lead sources
        </button>
      </div>

      {/* ── Table ── */}
      {list.length === 0 ? (
        <div className="flex min-h-40 flex-col items-center justify-center gap-2 rounded-2xl border border-dashed border-ink/10 p-6 text-center">
          {listening ? (
            <>
              <p className="text-[13px] font-medium text-ink">Listening for the first match</p>
              <p className="max-w-sm text-[12px] leading-relaxed text-mist">
                Your agent is active. Profiles appear here as soon as we spot intent — one at a time.
              </p>
            </>
          ) : (
            <p className="text-[13px] text-mist">No contacts found.</p>
          )}
        </div>
      ) : (
        <div className="overflow-x-auto rounded-2xl border border-ink/8 bg-white">
          <table className="w-full min-w-[900px] border-collapse text-[13px]">
            <thead>
              <tr className="border-b border-ink/8">
                {["CONTACT", "SIGNAL / WHY", "PROOF", "SCORE", "EMAIL", "OUTREACH STEP", "CREATED", "SOURCE", ""].map(
                  (h) => (
                    <th
                      key={h || "actions"}
                      className="px-4 py-3 text-left text-[11px] font-semibold tracking-[0.08em] text-mist first:pl-5 last:pr-4"
                    >
                      {h}
                    </th>
                  ),
                )}
              </tr>
            </thead>
            <tbody className="divide-y divide-ink/6">
              {list.map((c) => (
                <ContactRow key={c.id} contact={c} isNew={flashIds.has(c.id)} />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

// ── Row component ────────────────────────────────────────────────────────────
function ContactRow({ contact: c, isNew }: { contact: Contact; isNew?: boolean }) {
  const [rejected, setRejected] = useState(false);
  if (rejected) return null;

  return (
    <tr
      className={cn(
        "group transition-colors",
        isNew ? "bg-leaf-50/90 animate-[contactIn_0.45s_ease-out]" : "hover:bg-paper/60",
      )}
    >
      {/* CONTACT */}
      <td className="px-4 py-3 pl-5">
        <div className="flex items-center gap-3 min-w-[180px] max-w-[220px]">
          <Avatar
            initials={c.initials}
            tint={c.tint}
            photoUrl={c.photoUrl}
            className="size-9 shrink-0"
          />
          <div className="min-w-0">
            <div className="flex items-center gap-1.5">
              <p className="truncate font-semibold text-ink leading-tight">{c.name}</p>
              {c.linkedinUrl ? (
                <a
                  href={c.linkedinUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  aria-label={`${c.name} on LinkedIn`}
                  className="shrink-0 text-[#0077B5] hover:opacity-75"
                >
                  <Linkedin className="size-3.5" fill="currentColor" strokeWidth={0} />
                </a>
              ) : null}
            </div>
            <p className="truncate text-[12px] text-ink-soft leading-tight mt-0.5">{c.role}</p>
            <p className="truncate text-[11px] text-mist leading-tight mt-0.5 flex items-center gap-1">
              <span className="inline-block size-1.5 rounded-full bg-mist/50" />
              {c.company}
            </p>
          </div>
        </div>
      </td>

      {/* SIGNAL / WHY — "LinkedIn post" is a live link to the post when proofUrl exists */}
      <td className="px-4 py-3 max-w-[280px]">
        <p className="text-[12px] font-medium text-ink leading-snug line-clamp-3">
          <TextWithPostLink
            text={c.signal || "Intent signal"}
            proofUrl={c.proofUrl}
          />
        </p>
        {c.why && c.why !== c.signal ? (
          <p className="mt-0.5 text-[11px] text-ink-soft leading-snug line-clamp-2" title={c.why}>
            <TextWithPostLink text={c.why} proofUrl={c.proofUrl} />
          </p>
        ) : null}
        {/* Fallback chip if signal text has no "LinkedIn post" phrase but we still have a post URL */}
        {c.proofUrl &&
        c.proofKind === "post" &&
        !/linkedin\s+post/i.test(c.signal || "") &&
        !/linkedin\s+post/i.test(c.why || "") ? (
          <a
            href={c.proofUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="mt-1 inline-flex items-center gap-1 text-[11px] font-medium text-[#0A66C2] hover:underline"
            title={c.proofUrl}
          >
            <ExternalLink className="size-3" />
            LinkedIn post
          </a>
        ) : null}
      </td>

      {/* PROOF — same post link as backup button */}
      <td className="px-4 py-3">
        {c.proofUrl ? (
          <a
            href={c.proofUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 rounded-lg border border-leaf-200 bg-leaf-50 px-2.5 py-1 text-[11.5px] font-medium text-leaf-800 hover:bg-leaf-100 transition-colors"
            title={c.proofUrl}
          >
            <ExternalLink className="size-3 shrink-0" />
            {c.proofKind === "post"
              ? "Open post"
              : c.proofKind === "profile"
              ? "Open profile"
              : "Open proof"}
          </a>
        ) : (
          <span className="text-mist text-[12px]">—</span>
        )}
      </td>

      {/* SCORE (fire) */}
      <td className="px-4 py-3">
        <FireScore confidence={c.confidence} />
      </td>

      {/* EMAIL */}
      <td className="px-4 py-3">
        {c.email ? (
          <a
            href={`mailto:${c.email}`}
            className="inline-flex items-center rounded-lg border border-amber-200 bg-amber-50 px-2.5 py-1 text-[11.5px] font-medium text-amber-700 hover:bg-amber-100 transition-colors"
          >
            {c.status === "Contacted" || c.status === "Replied" ? "Sent" : "Enrich"}
          </a>
        ) : (
          <span className="text-mist text-[12px]">—</span>
        )}
      </td>

      {/* OUTREACH STEP */}
      <td className="px-4 py-3">
        <span className="text-[12px] text-ink-soft">
          {c.status === "Contacted"
            ? "1st message"
            : c.status === "Replied"
            ? "Replied"
            : c.status === "Meeting Booked"
            ? "Meeting booked"
            : "—"}
        </span>
      </td>

      {/* CREATED */}
      <td className="px-4 py-3 whitespace-nowrap">
        <span className="text-[12px] text-ink-soft">{fmtDate(c.createdAt) || c.foundAt}</span>
      </td>

      {/* SOURCE */}
      <td className="px-4 py-3 max-w-[160px]">
        <p className="truncate text-[12px] font-medium text-leaf-700">{c.source}</p>
      </td>

      {/* ACTIONS */}
      <td className="px-4 py-3 pr-4">
        <div className="flex items-center gap-2 opacity-0 group-hover:opacity-100 transition-opacity">
          <button
            type="button"
            onClick={() => setRejected(true)}
            className="text-[12px] font-medium text-ink-soft hover:text-red-600 transition-colors"
          >
            Reject
          </button>
          <button
            type="button"
            className="rounded-lg p-1 text-mist hover:bg-paper hover:text-ink transition-colors"
            aria-label="More options"
          >
            <MoreHorizontal className="size-4" />
          </button>
        </div>
      </td>
    </tr>
  );
}
