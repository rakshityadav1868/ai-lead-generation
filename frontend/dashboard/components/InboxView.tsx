"use client";

import { useState } from "react";
import { Linkedin, Mail, Send } from "lucide-react";
import { contactById, conversations, contacts, type Conversation, type Contact } from "@/lib/data";
import { Avatar, Card } from "@/components/ui";
import { cn } from "@/lib/cn";

export function InboxView({
  initialConversations,
  initialContacts,
}: {
  initialConversations?: Conversation[];
  initialContacts?: Contact[];
}) {
  const listConversations = initialConversations || conversations;
  const listContacts = initialContacts || contacts;

  const getContactById = (id: string) => {
    return listContacts.find((c: Contact) => c.id === id);
  };

  const [activeId, setActiveId] = useState(listConversations[0]?.id);
  const active = listConversations.find((c) => c.id === activeId);
  const activeContact = active ? getContactById(active.contactId) : null;

  return (
    <Card className="grid min-h-[480px] overflow-hidden md:grid-cols-[300px_1fr]">
      {/* Conversation list */}
      <div className="min-w-0 border-b border-ink/6 md:border-r md:border-b-0">
        <ul className="divide-y divide-ink/6">
          {listConversations.map((conv) => {
            const person = getContactById(conv.contactId);
            if (!person) return null;
            const isActive = conv.id === activeId;
            return (
              <li key={conv.id}>
                <button
                  type="button"
                  onClick={() => setActiveId(conv.id)}
                  aria-current={isActive}
                  className={cn(
                    "flex w-full items-start gap-3 px-4 py-3.5 text-left transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-inset",
                    isActive ? "bg-leaf-50/60" : "hover:bg-cream",
                  )}
                >
                  <Avatar initials={person.initials} tint={person.tint} />
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center justify-between gap-2">
                      <p
                        className={cn(
                          "truncate text-[13px] text-ink",
                          conv.unread ? "font-semibold" : "font-medium",
                        )}
                      >
                        {person.name}
                      </p>
                      <span className="shrink-0 text-[11px] text-mist">
                        {conv.time}
                      </span>
                    </div>
                    <p className="mt-0.5 flex items-center gap-1.5 text-[12px] text-mist">
                      {conv.channel === "Email" ? (
                        <Mail className="size-3 shrink-0" />
                      ) : (
                        <Linkedin className="size-3 shrink-0" />
                      )}
                      <span className="truncate">{conv.preview}</span>
                    </p>
                  </div>
                  {conv.unread && (
                    <span
                      className="mt-1.5 size-2 shrink-0 rounded-full bg-leaf-500"
                      aria-label="Unread"
                    />
                  )}
                </button>
              </li>
            );
          })}
        </ul>
      </div>

      {/* Thread */}
      {!activeContact || !active ? (
        <div className="flex flex-1 flex-col items-center justify-center p-8 text-center text-mist text-[14px]">
          No active conversation.
        </div>
      ) : (
        <div className="flex min-w-0 flex-col">
          <div className="flex items-center gap-3 border-b border-ink/6 px-5 py-4">
            <Avatar initials={activeContact.initials} tint={activeContact.tint} />
            <div className="min-w-0">
              <p className="text-[14px] font-semibold text-ink">
                {activeContact.name}
              </p>
              <p className="text-[12px] text-mist">
                {activeContact.role} · {activeContact.company} · {active.channel}
              </p>
            </div>
          </div>

          <div className="flex-1 space-y-4 overflow-y-auto p-5">
            {active.messages.map((m, i) => (
              <div
                key={i}
                className={cn(
                  "max-w-[85%] sm:max-w-[70%]",
                  m.from === "scout" ? "ml-auto" : "",
                )}
              >
                <div
                  className={cn(
                    "rounded-2xl px-4 py-3 text-[13px] leading-relaxed",
                    m.from === "scout"
                      ? "rounded-br-md bg-leaf-600 text-white"
                      : "rounded-bl-md bg-paper text-ink",
                  )}
                >
                  {m.text}
                </div>
                <p
                  className={cn(
                    "mt-1 text-[11px] text-mist",
                    m.from === "scout" && "text-right",
                  )}
                >
                  {m.from === "scout" ? "Scout · " : ""}
                  {m.time}
                </p>
              </div>
            ))}
          </div>

          <form
            className="flex items-center gap-2 border-t border-ink/6 p-4"
            onSubmit={(e) => e.preventDefault()}
          >
            <label htmlFor="inbox-reply" className="sr-only">
              Reply to {activeContact.name}
            </label>
            <input
              id="inbox-reply"
              type="text"
              placeholder={`Reply to ${activeContact.name.split(" ")[0]}…`}
              className="min-h-11 flex-1 rounded-full border border-ink/10 bg-cream/60 px-4 text-[13px] text-ink outline-none placeholder:text-mist focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
            />
            <button
              type="submit"
              aria-label="Send reply"
              className="flex size-11 shrink-0 items-center justify-center rounded-full bg-leaf-600 text-white transition-colors outline-none hover:bg-leaf-700 focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2"
            >
              <Send className="size-4" strokeWidth={2.2} />
            </button>
          </form>
        </div>
      )}
    </Card>
  );
}
