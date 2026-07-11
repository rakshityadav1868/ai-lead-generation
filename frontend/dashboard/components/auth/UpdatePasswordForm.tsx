"use client";

import { useActionState } from "react";
import { Loader2 } from "lucide-react";
import { updatePassword } from "@/lib/auth/actions";

export function UpdatePasswordForm() {
  const [state, action, pending] = useActionState(updatePassword, null);

  return (
    <form action={action} className="mt-6 space-y-4">
      <div>
        <label htmlFor="new-password" className="sr-only">
          New password
        </label>
        <input
          id="new-password"
          name="password"
          type="password"
          required
          minLength={8}
          autoComplete="new-password"
          placeholder="New password (min. 8 characters)"
          className="h-12 w-full rounded-xl border border-ink/10 bg-white px-4 text-[14px] text-ink placeholder:text-mist outline-none focus-visible:border-leaf-500 focus-visible:ring-2 focus-visible:ring-leaf-200"
        />
      </div>
      {state?.error ? (
        <p role="alert" className="text-[13px] text-[#b3261e]">
          {state.error}
        </p>
      ) : null}
      <button
        type="submit"
        disabled={pending}
        className="flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-ink text-[14px] font-medium text-white transition-colors outline-none hover:bg-ink-soft focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2 disabled:opacity-60"
      >
        {pending ? <Loader2 className="size-4 animate-spin" aria-hidden /> : null}
        Save password
      </button>
    </form>
  );
}
