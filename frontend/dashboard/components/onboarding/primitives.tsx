"use client";

// Shared building blocks for the onboarding wizard. Pure presentation — all
// data flows through server actions.

import { useState } from "react";
import { ArrowRight, Loader2, Plus, X } from "lucide-react";
import { cn } from "@/lib/cn";

export function StepCard({
  className,
  children,
}: {
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div
      className={cn(
        "rounded-2xl border border-ink/8 bg-white p-6 shadow-soft sm:p-8",
        className
      )}
    >
      {children}
    </div>
  );
}

export function StepHeading({
  eyebrow,
  title,
  lede,
}: {
  eyebrow: string;
  title: React.ReactNode;
  lede?: string;
}) {
  return (
    <header className="max-w-2xl">
      <p className="text-[12px] font-semibold tracking-[0.14em] text-leaf-700 uppercase">
        {eyebrow}
      </p>
      <h1 className="mt-2 font-display text-[30px] leading-[1.1] font-medium tracking-[-0.02em] text-ink sm:text-[36px]">
        {title}
      </h1>
      {lede ? (
        <p className="mt-3 text-[15px] leading-relaxed text-ink-soft">{lede}</p>
      ) : null}
    </header>
  );
}

export function FieldLabel({
  htmlFor,
  children,
}: {
  htmlFor?: string;
  children: React.ReactNode;
}) {
  return (
    <label
      htmlFor={htmlFor}
      className="mb-1.5 block text-[13px] font-medium text-ink"
    >
      {children}
    </label>
  );
}

export function TextField(props: React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      {...props}
      className={cn(
        "h-11 w-full rounded-xl border border-ink/10 bg-white px-3.5 text-[14px] text-ink",
        "placeholder:text-mist outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200",
        props.className
      )}
    />
  );
}

export function TextArea(props: React.TextareaHTMLAttributes<HTMLTextAreaElement>) {
  return (
    <textarea
      {...props}
      className={cn(
        "w-full rounded-xl border border-ink/10 bg-white px-3.5 py-2.5 text-[14px] leading-relaxed text-ink",
        "placeholder:text-mist outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200",
        props.className
      )}
    />
  );
}

// Editable list of tags with add/remove — used for industries, titles,
// keywords, exclusions across every step.
export function TagEditor({
  label,
  values,
  onChange,
  placeholder,
}: {
  label: string;
  values: string[];
  onChange: (next: string[]) => void;
  placeholder?: string;
}) {
  const [draft, setDraft] = useState("");

  const add = () => {
    const v = draft.trim();
    if (!v || values.includes(v)) return;
    onChange([...values, v]);
    setDraft("");
  };

  return (
    <div>
      <FieldLabel>{label}</FieldLabel>
      <div className="rounded-xl border border-ink/10 bg-white p-2">
        <div className="flex flex-wrap gap-1.5">
          {values.map((v) => (
            <span
              key={v}
              className="inline-flex items-center gap-1 rounded-lg bg-paper px-2.5 py-1 text-[13px] text-ink"
            >
              {v}
              <button
                type="button"
                onClick={() => onChange(values.filter((x) => x !== v))}
                aria-label={`Remove ${v}`}
                className="rounded text-mist outline-none hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
              >
                <X className="size-3.5" aria-hidden />
              </button>
            </span>
          ))}
          <div className="flex min-w-40 flex-1 items-center gap-1">
            <input
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter") {
                  e.preventDefault();
                  add();
                }
              }}
              placeholder={placeholder ?? "Add…"}
              className="h-8 min-w-0 flex-1 bg-transparent px-1.5 text-[13px] text-ink placeholder:text-mist outline-none"
            />
            <button
              type="button"
              onClick={add}
              aria-label={`Add to ${label}`}
              className="flex size-7 items-center justify-center rounded-lg text-mist outline-none hover:bg-paper hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
            >
              <Plus className="size-4" aria-hidden />
            </button>
          </div>
        </div>
      </div>
    </div>
  );
}

// Single-select pill group (goal, tone, priority).
export function ChoiceGroup({
  label,
  options,
  value,
  onChange,
}: {
  label: string;
  options: { id: string; label: string; hint?: string }[];
  value: string;
  onChange: (id: string) => void;
}) {
  return (
    <fieldset>
      <legend className="mb-1.5 block text-[13px] font-medium text-ink">
        {label}
      </legend>
      <div className="flex flex-wrap gap-2">
        {options.map((opt) => {
          const active = value === opt.id;
          return (
            <button
              key={opt.id}
              type="button"
              onClick={() => onChange(opt.id)}
              aria-pressed={active}
              title={opt.hint}
              className={cn(
                "rounded-xl border px-3.5 py-2 text-[13px] font-medium transition-colors outline-none focus-visible:ring-2 focus-visible:ring-leaf-500",
                active
                  ? "border-leaf-600 bg-leaf-600 text-white"
                  : "border-ink/10 bg-white text-ink-soft hover:border-ink/25 hover:text-ink"
              )}
            >
              {opt.label}
            </button>
          );
        })}
      </div>
    </fieldset>
  );
}

export function NextButton({
  label,
  pending,
  onClick,
  disabled,
  type = "button",
}: {
  label: string;
  pending?: boolean;
  onClick?: () => void;
  disabled?: boolean;
  type?: "button" | "submit";
}) {
  return (
    <button
      type={type}
      onClick={onClick}
      disabled={disabled || pending}
      className="group inline-flex h-11 items-center justify-center gap-2 rounded-xl bg-ink px-6 text-[14px] font-medium text-white transition-colors outline-none hover:bg-ink-soft focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2 disabled:opacity-60"
    >
      {pending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : null}
      {label}
      {!pending ? (
        <ArrowRight
          className="size-4 transition-transform group-hover:translate-x-0.5"
          aria-hidden
        />
      ) : null}
    </button>
  );
}

export function ErrorNote({ message }: { message: string }) {
  if (!message) return null;
  return (
    <p
      role="alert"
      className="rounded-xl border border-[#e7c5c2] bg-[#fdf2f1] px-4 py-3 text-[13px] leading-relaxed text-[#8f2e27]"
    >
      {message}
    </p>
  );
}
