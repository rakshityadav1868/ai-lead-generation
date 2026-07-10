"use client";

import { useState } from "react";
import { Linkedin, Mail } from "lucide-react";
import { agentById, contacts, type ContactStatus, type Contact, type Agent } from "@/lib/data";
import { Avatar, Card, FitBadge, StatusBadge } from "@/components/ui";
import { cn } from "@/lib/cn";

const FILTERS = [
  "All",
  "Qualified",
  "Contacted",
  "Replied",
  "Meeting Booked",
] as const;
type Filter = (typeof FILTERS)[number];

export function ContactsView({
  initialContacts,
  initialAgents,
}: {
  initialContacts?: Contact[];
  initialAgents?: Agent[];
}) {
  const [filter, setFilter] = useState<Filter>("All");

  const listContacts = initialContacts || contacts;
  const listAgents = initialAgents || [];

  const getAgentById = (id: string) => {
    return listAgents.find((a) => a.id === id) || agentById(id);
  };

  const list =
    filter === "All"
      ? listContacts
      : listContacts.filter((c) => c.status === (filter as ContactStatus));

  return (
    <div className="space-y-5">
      <div
        role="group"
        aria-label="Filter contacts by status"
        className="flex flex-wrap gap-2"
      >
        {FILTERS.map((f) => {
          const count =
            f === "All"
              ? listContacts.length
              : listContacts.filter((c) => c.status === f).length;
          return (
            <button
              key={f}
              type="button"
              aria-pressed={filter === f}
              onClick={() => setFilter(f)}
              className={cn(
                "inline-flex min-h-10 items-center gap-1.5 rounded-full border px-4 text-[13px] font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500",
                filter === f
                  ? "border-leaf-600 bg-leaf-600 text-white"
                  : "border-ink/10 bg-white text-ink-soft hover:border-ink/25",
              )}
            >
              {f}
              <span
                className={cn(
                  "text-[11px]",
                  filter === f ? "text-leaf-100" : "text-mist",
                )}
              >
                {count}
              </span>
            </button>
          );
        })}
      </div>

      {list.length === 0 ? (
        <Card className="flex min-h-40 items-center justify-center border-dashed p-6">
          <p className="text-[13px] text-mist">No contacts with this status yet.</p>
        </Card>
      ) : (
        <Card>
          <ul className="divide-y divide-ink/6">
            {list.map((c) => (
              <li key={c.id} className="px-4 py-4 sm:px-5">
                <div className="flex items-start gap-3">
                  <Avatar initials={c.initials} tint={c.tint} className="size-10" />
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <p className="text-[14px] font-semibold text-ink">{c.name}</p>
                      <FitBadge value={c.confidence} />
                      <StatusBadge status={c.status} />
                    </div>
                    <p className="mt-0.5 text-[13px] text-mist">
                      {c.role} · {c.company} · via{" "}
                      {getAgentById(c.agentId)?.name ?? "—"}
                    </p>
                    <p className="mt-2 max-w-2xl text-[13px] leading-relaxed text-ink-soft">
                      {c.why}
                    </p>
                    <div className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-[12px] text-mist">
                      <span className="inline-flex items-center gap-1.5">
                        <Mail className="size-3.5" /> {c.email}
                      </span>
                      <span className="inline-flex items-center gap-1.5">
                        <Linkedin className="size-3.5" />{" "}
                        {c.linkedin.replace("linkedin.com/in/", "")}
                      </span>
                      <span>Found {c.foundAt}</span>
                    </div>
                  </div>
                </div>
              </li>
            ))}
          </ul>
        </Card>
      )}
    </div>
  );
}
