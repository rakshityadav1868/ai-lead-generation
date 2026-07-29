"use client";

import type { ReactNode } from "react";
import { useState, useTransition } from "react";
import { LinkedInMark, TelegramMark, WhopMark, XMark } from "@/app/brand-marks";
import { TextAreaField, TextField } from "@/app/ui/text-field";
import {
  contactEmail,
  contactLinkedInUrl,
  contactTelegramUrl,
  contactWhopUrl,
  contactXUrl,
  handleFromUrl,
  supportEmail,
} from "./contact-identity";

type ContactChannel = {
  id: string;
  label: string;
  description: string;
  href: string;
  /** Official brand mark where the channel has one, else a Material glyph. */
  icon: ReactNode;
  external: boolean;
};

/** Material Symbols fallback for channels with no brand mark of their own. */
function GlyphIcon({ name }: { name: string }) {
  return (
    <span className="material-symbols-outlined brand-mono text-[22px]" aria-hidden="true">
      {name}
    </span>
  );
}

/**
 * Channels the operator has configured. Nothing is hardcoded, so an install
 * that has only set a contact address shows just the email card.
 */
function hostedChannels(): ContactChannel[] {
  const contact = contactEmail();
  const linkedIn = contactLinkedInUrl();
  const x = contactXUrl();
  const telegram = contactTelegramUrl();
  const whop = contactWhopUrl();

  return [
    linkedIn && {
      id: "linkedin",
      label: "LinkedIn",
      description: "Message us on LinkedIn",
      href: linkedIn,
      icon: <LinkedInMark className="brand-mono text-[21px]" />,
      external: true,
    },
    x && {
      id: "twitter",
      label: "X (Twitter)",
      description: handleFromUrl(x),
      href: x,
      icon: <XMark className="brand-mono text-[18px]" />,
      external: true,
    },
    contact && {
      id: "email",
      label: "Email",
      description: contact,
      href: `mailto:${contact}`,
      icon: <GlyphIcon name="mail" />,
      external: false,
    },
    telegram && {
      id: "telegram",
      label: "Telegram",
      description: handleFromUrl(telegram),
      href: telegram,
      icon: <TelegramMark className="brand-mono text-[22px]" />,
      external: true,
    },
    whop && {
      id: "whop",
      label: "Whop support",
      description: "Chat via your Whop membership",
      href: whop,
      icon: <WhopMark className="brand-mono text-[12px]" />,
      external: true,
    },
  ].filter(Boolean) as ContactChannel[];
}

type ContactViewProps = {
  defaultEmail?: string;
  localMode?: boolean;
  submitAction: (formData: FormData) => Promise<{ ok: true }>;
};

export default function ContactView({
  defaultEmail = "",
  localMode = false,
  submitAction,
}: ContactViewProps) {
  const [title, setTitle] = useState("");
  const [query, setQuery] = useState("");
  const [error, setError] = useState("");
  const [sent, setSent] = useState(false);
  const [pending, startTransition] = useTransition();
  const support = supportEmail();
  const supportMailto = support ? `mailto:${support}` : "";
  const channels = hostedChannels();

  function handleSubmit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setError("");
    setSent(false);
    const formData = new FormData(event.currentTarget);
    startTransition(async () => {
      try {
        await submitAction(formData);
        setSent(true);
        setTitle("");
        setQuery("");
      } catch (err) {
        setError(err instanceof Error ? err.message : "Could not send your message.");
      }
    });
  }

  if (localMode) {
    return (
      <div className="flex h-full min-h-0 min-w-0 flex-col gap-3 md:ml-4 md:mr-0.5">
        <div className="app-x hidden shrink-0 items-center justify-between gap-3 pt-6 md:flex">
          <div className="min-w-0">
            <h1 className="text-2xl font-semibold leading-none tracking-tight text-[var(--md-sys-color-on-surface)] sm:text-3xl">
              Contact
            </h1>
          </div>
        </div>
        <div className="mt-2 min-h-0 flex-1 overflow-hidden md:mt-0">
          <div className="app-x h-full overflow-y-auto">
            <div className="max-w-5xl pb-8 pt-1 sm:pb-10 sm:pt-2 md:pb-3">
              <section className="m3-card m3-card-elevated rounded-2xl bg-[var(--md-sys-color-surface-container)] p-5 sm:p-6">
                <h2
                  style={{ fontFamily: "var(--font-varta)" }}
                  className="text-lg font-semibold text-[var(--md-sys-color-on-surface)]"
                >
                  Self-hosted support
                </h2>
                <p className="mt-2 text-sm leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
                  This instance is running in local mode. The hosted Scout contact form and team
                  channels are not available here. Use your own support process, or file an issue on
                  the public repository for product bugs.
                </p>
              </section>
            </div>
          </div>
        </div>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 min-w-0 flex-col gap-3 md:ml-4 md:mr-0.5">
      {/* Mobile header action — same slot as My Product "Save changes" */}
      {supportMailto ? (
        <a
          href={supportMailto}
          style={{ fontFamily: "var(--font-varta)" }}
          className="m3-mobile-header-action fixed right-2 z-[91] inline-flex h-10 cursor-pointer items-center justify-center rounded-full bg-[var(--md-sys-color-primary)] px-4 text-xs font-semibold text-[var(--md-sys-color-on-primary)] transition hover:brightness-[0.98] md:hidden"
        >
          <span className="translate-y-px">Feedback</span>
        </a>
      ) : null}

      {/* Header — same dimensions as My Product; Feedback opens email */}
      <div className="app-x hidden shrink-0 items-center justify-between gap-3 pt-6 md:flex">
        <div className="min-w-0">
          <h1 className="text-2xl font-semibold leading-none tracking-tight text-[var(--md-sys-color-on-surface)] sm:text-3xl">
            Contact
          </h1>
        </div>
        {supportMailto ? (
          <a
            href={supportMailto}
            className="m3-btn m3-btn-filled h-10 shrink-0 gap-1.5 px-4 text-sm"
          >
            <span className="material-symbols-outlined text-[18px]" aria-hidden="true">
              mail
            </span>
            Feedback
          </a>
        ) : null}
      </div>

      {/* Scrollable content — same width shell as My Product (max-w-5xl) */}
      <div className="mt-2 min-h-0 flex-1 overflow-hidden md:mt-0">
        <div className="app-x h-full overflow-y-auto">
          <div className="max-w-5xl pb-8 pt-1 sm:pb-10 sm:pt-2 md:pb-3">
            <div className="mb-8">
              <p className="text-sm leading-relaxed text-[var(--md-sys-color-on-surface-variant)]">
                Send a message, or reach out on any of the channels below.
              </p>
            </div>

            <section className="m3-card m3-card-elevated mb-10 rounded-2xl bg-[var(--md-sys-color-surface-container)] p-5 sm:p-6">
              <h2
                style={{ fontFamily: "var(--font-varta)" }}
                className="text-lg font-semibold text-[var(--md-sys-color-on-surface)]"
              >
                Send a message
              </h2>
              <p className="mt-1 text-sm text-[var(--md-sys-color-on-surface-variant)]">
                We&apos;ll get back to you at the email on your account.
              </p>

              <form onSubmit={handleSubmit} className="mt-6 flex flex-col gap-4">
                <input type="hidden" name="contactEmail" value={defaultEmail} />
                <TextField
                  name="title"
                  label="Title"
                  value={title}
                  onChange={(event) => setTitle(event.target.value)}
                  placeholder="Short subject"
                  required
                  maxLength={200}
                />
                <TextAreaField
                  name="query"
                  label="Your message"
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                  placeholder="What do you need help with?"
                  required
                  rows={5}
                  maxLength={5000}
                />

                {error ? (
                  <p className="rounded-lg bg-[var(--md-sys-color-error-container)] px-3 py-2 text-sm text-[var(--md-sys-color-on-error-container)]">
                    {error}
                  </p>
                ) : null}
                {sent ? (
                  <p className="rounded-lg bg-[var(--md-sys-color-primary-container)] px-3 py-2 text-sm text-[var(--md-sys-color-on-primary-container)]">
                    Message sent. We&apos;ll contact you soon.
                  </p>
                ) : null}

                <div className="flex justify-end pt-1">
                  <button
                    type="submit"
                    disabled={pending}
                    className="inline-flex h-12 min-w-[120px] items-center justify-center rounded-full bg-[var(--md-sys-color-primary)] px-6 text-sm font-semibold text-[var(--md-sys-color-on-primary)] transition-[filter,opacity] duration-150 hover:brightness-[0.96] disabled:cursor-not-allowed disabled:opacity-60"
                  >
                    {pending ? "Sending…" : "Send"}
                  </button>
                </div>
              </form>
            </section>

            <section className={channels.length ? undefined : "hidden"}>
              <h2
                style={{ fontFamily: "var(--font-varta)" }}
                className="text-lg font-semibold text-[var(--md-sys-color-on-surface)]"
              >
                Other ways to reach us
              </h2>
              <p className="mt-1 text-sm text-[var(--md-sys-color-on-surface-variant)]">
                Opens in a new tab where needed so you can message right away.
              </p>
              <ul className="mt-4 grid gap-3 sm:grid-cols-2">
                {channels.map((channel) => (
                  <li key={channel.id}>
                    <a
                      href={channel.href}
                      target={channel.external ? "_blank" : undefined}
                      rel={channel.external ? "noopener noreferrer" : undefined}
                      className="m3-card flex min-h-16 items-center gap-3 rounded-2xl bg-[var(--md-sys-color-surface-container)] px-4 py-3 transition-[background-color,box-shadow] duration-150 hover:bg-[var(--md-sys-color-surface-container-high)]"
                    >
                      {/* Neutral chip, not the pink primary container: these
                          are brand marks now, and each carries its own colour. */}
                      <span className="grid h-10 w-10 shrink-0 place-items-center rounded-full bg-[var(--md-sys-color-surface-container-high)]">
                        {channel.icon}
                      </span>
                      <span className="min-w-0 flex-1">
                        <span className="block text-sm font-semibold text-[var(--md-sys-color-on-surface)]">
                          {channel.label}
                        </span>
                        <span className="mt-0.5 block truncate text-xs text-[var(--md-sys-color-on-surface-variant)]">
                          {channel.description}
                        </span>
                      </span>
                      <span
                        className="material-symbols-outlined shrink-0 text-[var(--md-sys-color-on-surface-variant)]"
                        aria-hidden="true"
                      >
                        open_in_new
                      </span>
                    </a>
                  </li>
                ))}
              </ul>
            </section>
          </div>
        </div>
      </div>
    </div>
  );
}
