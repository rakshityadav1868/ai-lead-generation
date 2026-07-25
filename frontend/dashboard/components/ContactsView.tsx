"use client";

import { useEffect, useRef, useState, useTransition } from "react";
import { Linkedin, Search, Plus, MoreHorizontal, ExternalLink } from "lucide-react";
import { contacts, type Contact, type Agent } from "@/lib/data";
import { Avatar } from "@/components/ui";
import { cn } from "@/lib/cn";
import { correctRelation, hideContact, unhideContact } from "@/lib/api/classification";

// ── Fire score ──────────────────────────────────────────────────────────────
// Maps real fit confidence (0-100) to 1-3 fires.
// 1 fire  = confidence < 55   (cool — weak ICP / fill)
// 2 fires = confidence 55-79  (warm — solid fit)
// 3 fires = confidence >= 80  (hot — strong signal + senior ICP title)
function FireScore({
  confidence,
  reasons,
}: {
  confidence: number;
  reasons?: string[];
}) {
  const filled = confidence >= 80 ? 3 : confidence >= 55 ? 2 : 1;
  const score = Math.round(confidence);
  const evidence = (reasons ?? []).filter((r) => r.trim());
  // Scored leads state WHY. A number with no reasoning is the thing that makes
  // a score untrustworthy, so the evidence rides along wherever the score does.
  const title = evidence.length
    ? `Fit score ${score} / 100\n\n${evidence.map((r) => `• ${r}`).join("\n")}`
    : `Fit score ${score} / 100`;

  return (
    <span className="inline-flex flex-col gap-0.5">
      <span
        className="inline-flex items-center gap-1"
        aria-label={
          evidence.length
            ? `Priority: ${filled} of 3 · score ${score}. ${evidence.join(". ")}`
            : `Priority: ${filled} of 3 · score ${score}`
        }
        title={title}
      >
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
        <span className="text-[11px] tabular-nums text-ink-soft">{score}</span>
      </span>
      {evidence.length ? (
        <span
          className="max-w-[15rem] text-[11px] leading-snug text-mist line-clamp-2"
          title={evidence.map((r) => `• ${r}`).join("\n")}
        >
          {evidence[0]}
        </span>
      ) : null}
    </span>
  );
}

// ── Formatted date ──────────────────────────────────────────────────────────
function fmtDate(iso: string): string {
  if (!iso) return "-";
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
const FILTERS = [
  "All contacts",
  "Hidden",
  "Qualified",
  "Contacted",
  "Replied",
  "Meeting Booked",
] as const;
type Filter = (typeof FILTERS)[number];

const filterToStatus: Record<Filter, string | null> = {
  "All contacts": null,
  Hidden: null,
  Qualified: "Qualified",
  Contacted: "Contacted",
  Replied: "Replied",
  "Meeting Booked": "Meeting Booked",
};

function hideBannerLines(all: Contact[]): { total: number; lines: string[] } {
  const hidden = all.filter((c) => c.isHidden);
  const byRule = new Map<string, number>();
  for (const c of hidden) {
    const key = c.hideRule || c.hideReason || "filtered";
    byRule.set(key, (byRule.get(key) || 0) + 1);
  }
  const lines = Array.from(byRule.entries())
    .sort((a, b) => b[1] - a[1])
    .map(([rule, n]) => {
      const label =
        rule === "sells_to_type"
          ? "sell outside your buyer type"
          : rule === "sells_to_industry"
            ? "sell outside your target verticals"
            : rule === "buyer_market_size"
              ? "small addressable market — likely named-account sales"
              : rule === "sales_motion"
                ? "excluded sales motion"
                : rule === "user_hide"
                  ? "manually hidden"
                  : rule;
      return `${n}  ${label}`;
    });
  return { total: hidden.length, lines };
}

export function ContactsView({
  initialContacts,
  initialAgents,
  listening = false,
  latestNewId,
}: {
  initialContacts?: Contact[];
  initialAgents?: Agent[];
  /** Agent is actively listening - empty state is calm, not "stuck". */
  listening?: boolean;
  /** Most recently arrived contact id - highlights 1-by-1 stream. */
  latestNewId?: string | null;
}) {
  const [filter, setFilter] = useState<Filter>("All contacts");
  const [search, setSearch] = useState("");
  const [flashIds, setFlashIds] = useState<Set<string>>(new Set());
  const seenRef = useRef<Set<string>>(new Set());

  const all = initialContacts ?? contacts;
  const banner = hideBannerLines(all);
  const visibleAll = all.filter((c) => !c.isHidden);
  const hiddenAll = all.filter((c) => c.isHidden);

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

  const pool = filter === "Hidden" ? hiddenAll : visibleAll;
  const list = pool.filter((c) => {
    if (filter !== "Hidden" && filter !== "All contacts") {
      const want = filterToStatus[filter];
      if (want && c.status !== want) return false;
    }
    const q = search.toLowerCase();
    return (
      !q ||
      c.name.toLowerCase().includes(q) ||
      c.company.toLowerCase().includes(q) ||
      c.role.toLowerCase().includes(q)
    );
  });

  return (
    <div className="space-y-4">
      {banner.total > 0 && filter !== "Hidden" ? (
        <div className="rounded-2xl border border-amber-200/80 bg-amber-50/80 px-4 py-3 text-[13px] text-ink">
          <p className="font-semibold text-ink">
            {banner.total} lead{banner.total === 1 ? "" : "s"} hidden
          </p>
          <ul className="mt-1 space-y-0.5 text-[12px] text-ink-soft">
            {banner.lines.slice(0, 6).map((line) => (
              <li key={line}>· {line}</li>
            ))}
          </ul>
          <button
            type="button"
            onClick={() => setFilter("Hidden")}
            className="mt-2 text-[12px] font-medium text-leaf-700 underline-offset-2 hover:underline"
          >
            Review hidden leads
          </button>
        </div>
      ) : null}

      {/* ── Top bar ── */}
      <div className="flex flex-wrap items-center gap-3">
        {/* Search */}
        <div className="relative flex-1 min-w-[200px] max-w-xs">
          <Search className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 size-3.5 text-mist" />
          <input
            type="search"
            placeholder="Search by name, company, job…"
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
              {f === "Hidden" ? `Hidden (${hiddenAll.length})` : f}
            </option>
          ))}
        </select>

        {/* Lead count */}
        <span className="text-[13px] text-ink-soft">
          {filter === "Hidden"
            ? `${list.length} hidden`
            : list.length === visibleAll.length
              ? `${visibleAll.length} leads`
              : `${list.length} of ${visibleAll.length} leads`}
        </span>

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
        <div className="flex min-h-40 flex-col items-center justify-center gap-3 rounded-2xl border border-dashed border-ink/10 p-6 text-center">
          {listening ? (
            <>
              {/* Small white status chip while discovery is running */}
              <div
                className="relative overflow-hidden rounded-xl border border-ink/8 bg-white px-4 py-2.5 shadow-soft"
                role="status"
                aria-live="polite"
              >
                <div className="finding-leads-shimmer pointer-events-none absolute inset-0" aria-hidden />
                <div className="relative flex items-center gap-2.5">
                  <span className="relative flex size-2 shrink-0">
                    <span className="pulse-dot absolute inline-flex size-full rounded-full bg-leaf-400 opacity-60" />
                    <span className="relative inline-flex size-2 rounded-full bg-leaf-500" />
                  </span>
                  <span className="text-[12px] font-medium tracking-tight text-ink">
                    Finding leads…
                  </span>
                </div>
              </div>
              <p className="text-[13px] font-medium text-ink">Listening for the first match</p>
              <p className="max-w-sm text-[12px] leading-relaxed text-mist">
                Your agent is active. Profiles appear here as soon as we spot intent - one at a time.
              </p>
            </>
          ) : (
            <p className="text-[13px] text-mist">No contacts found.</p>
          )}
        </div>
      ) : (
        <div className="overflow-x-auto rounded-2xl border border-ink/8 bg-white">
          <table className="w-full min-w-[720px] border-collapse text-[13px]">
            <thead>
              <tr className="border-b border-ink/8">
                {[
                  "CONTACT",
                  "SIGNAL / WHY",
                  "BUYER FIT",
                  "SCORE",
                  "OUTREACH STEP",
                  "CREATED",
                  "SOURCE",
                  "",
                ].map((h) => (
                  <th
                    key={h || "actions"}
                    className="px-4 py-3 text-left text-[11px] font-semibold tracking-[0.08em] text-mist first:pl-5 last:pr-4"
                  >
                    {h}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody className="divide-y divide-ink/6">
              {list.map((c) => (
                <ContactRow
                  key={c.id}
                  contact={c}
                  isNew={flashIds.has(c.id)}
                  showUnhide={filter === "Hidden"}
                />
              ))}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}

// ── Row component ────────────────────────────────────────────────────────────
function ContactRow({
  contact: c,
  isNew,
  showUnhide,
}: {
  contact: Contact;
  isNew?: boolean;
  showUnhide?: boolean;
}) {
  const [rejected, setRejected] = useState(false);
  const [pending, startTransition] = useTransition();
  if (rejected) return null;

  const conf = c.classification?.confidence;
  const missingAbout = /missing company about/i.test(c.classification?.reason || "");
  // Prefer prose reason (with market size) — already normalized in helper.
  let buyerLabel = c.classification?.reason || "";
  if (!buyerLabel && !missingAbout && c.classification?.sellsToType) {
    const parts = [
      `Sells ${c.classification.sellsToType}`,
      c.classification.industries?.slice(0, 2).join(", "),
      c.classification.buyerMarketSize && c.classification.buyerMarketSize !== "unknown"
        ? `market ${c.classification.buyerMarketSize}`
        : "",
    ].filter(Boolean);
    buyerLabel = parts.join(" · ");
  }
  if (missingAbout && !buyerLabel) {
    buyerLabel = "Not classified — need company About";
  }
  if (
    buyerLabel &&
    typeof conf === "number" &&
    conf > 0 &&
    conf < 0.5 &&
    !missingAbout &&
    !/· review$/i.test(buyerLabel)
  ) {
    buyerLabel = `${buyerLabel} · review`;
  }
  // Only show relation badges when meaningful (not normal / unknown).
  const showRelation =
    c.relation === "competitor" ||
    c.relation === "partner" ||
    c.relation === "different_market";

  return (
    <tr
      className={cn(
        "group transition-colors",
        isNew ? "bg-leaf-50/90 animate-[contactIn_0.45s_ease-out]" : "hover:bg-paper/60",
        c.isHidden && "opacity-80",
      )}
    >
      {/* CONTACT */}
      <td className="px-4 py-3 pl-5">
        <div className="flex items-center gap-3 min-w-[180px] max-w-[220px]">
          <Avatar
            initials={c.initials}
            tint={c.tint}
            photoUrl={c.photoUrl}
            name={c.name}
            linkedinUrl={c.linkedinUrl}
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

      {/* SIGNAL / WHY - "LinkedIn post" is a live link to the post when proofUrl exists */}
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

      {/* BUYER FIT (classification) + relation badges */}
      <td className="px-4 py-3 max-w-[220px]">
        {c.isHidden && c.hideReason ? (
          <p className="text-[11px] font-medium text-amber-800 leading-snug" title={c.hideReason}>
            Hidden: {c.hideReason}
          </p>
        ) : (
          <div className="space-y-1">
            {showRelation && c.relation === "competitor" ? (
              <span className="inline-flex rounded-md bg-red-50 px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-red-700">
                Competitor
              </span>
            ) : null}
            {showRelation && c.relation === "partner" ? (
              <span className="inline-flex rounded-md bg-leaf-50 px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-leaf-800">
                Partner
              </span>
            ) : null}
            {showRelation && c.relation === "different_market" ? (
              <span className="inline-flex rounded-md bg-amber-50 px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-amber-800">
                Adjacent
              </span>
            ) : null}
            {buyerLabel ? (
              <p
                className={cn(
                  "text-[11px] leading-snug line-clamp-3",
                  c.relation === "competitor" ? "text-red-800 font-medium" : "text-ink-soft",
                )}
                title={buyerLabel}
              >
                {buyerLabel}
              </p>
            ) : (
              <span className="text-[11px] text-mist">—</span>
            )}
            {c.classification?.productCategory &&
            c.classification.productCategory !== "other" ? (
              <p className="text-[10px] text-mist">
                {c.classification.productCategory.replace(/_/g, " ")}
              </p>
            ) : null}
          </div>
        )}
      </td>

      {/* SCORE (fire) */}
      <td className="px-4 py-3">
        <FireScore confidence={c.confidence} reasons={c.scoreReasons} />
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
            : "-"}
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
          {showUnhide || c.isHidden ? (
            <button
              type="button"
              disabled={pending}
              onClick={() => {
                startTransition(async () => {
                  try {
                    await unhideContact(c.id, c.campaignId);
                    setRejected(true); // drop from hidden list until refresh
                  } catch {
                    /* ignore */
                  }
                });
              }}
              className="text-[12px] font-medium text-leaf-700 hover:text-leaf-800 transition-colors"
            >
              {pending ? "…" : "Unhide"}
            </button>
          ) : (
            <>
              {c.relation === "competitor" ? (
                <button
                  type="button"
                  disabled={pending}
                  title="Not a competitor for me"
                  onClick={() => {
                    startTransition(async () => {
                      try {
                        await correctRelation(c.id, "not_competitor", c.campaignId);
                      } catch {
                        /* ignore */
                      }
                    });
                  }}
                  className="text-[11px] font-medium text-ink-soft hover:text-ink"
                >
                  Not competitor
                </button>
              ) : (
                <button
                  type="button"
                  disabled={pending}
                  title="Mark as competitor"
                  onClick={() => {
                    startTransition(async () => {
                      try {
                        await correctRelation(c.id, "competitor", c.campaignId);
                      } catch {
                        /* ignore */
                      }
                    });
                  }}
                  className="text-[11px] font-medium text-ink-soft hover:text-red-700"
                >
                  Competitor
                </button>
              )}
              <button
                type="button"
                disabled={pending}
                onClick={() => {
                  startTransition(async () => {
                    try {
                      await hideContact(c.id, "manually hidden by user", c.campaignId);
                      setRejected(true);
                    } catch {
                      setRejected(true);
                    }
                  });
                }}
                className="text-[12px] font-medium text-ink-soft hover:text-red-600 transition-colors"
              >
                Reject
              </button>
            </>
          )}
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
