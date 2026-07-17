import Link from "next/link";
import { Sparkles, RotateCcw } from "lucide-react";

export const metadata = { title: "Sign-in problem - Scout" };

export default async function AuthErrorPage({
  searchParams,
}: {
  searchParams: Promise<{ reason?: string }>;
}) {
  const { reason } = await searchParams;
  const notConfigured = reason === "not-configured";

  return (
    <div className="flex min-h-dvh items-center justify-center bg-cream px-6">
      <div className="w-full max-w-sm rounded-2xl border border-ink/8 bg-white p-8 text-center shadow-soft">
        <span className="mx-auto flex size-10 items-center justify-center rounded-xl bg-leaf-700 text-white">
          <Sparkles className="size-4.5" strokeWidth={2.2} aria-hidden />
        </span>
        <h1 className="mt-6 font-display text-[22px] font-semibold tracking-tight text-ink">
          We couldn&rsquo;t sign you in
        </h1>
        <p className="mt-2 text-[14px] leading-relaxed text-ink-soft">
          {notConfigured
            ? "Authentication isn't configured on this deployment yet. Add the Supabase environment variables and restart the app."
            : "The sign-in attempt was cancelled or the link expired. This happens sometimes - trying again usually fixes it."}
        </p>
        <Link
          href="/"
          className="mt-6 inline-flex min-h-11 items-center gap-2 rounded-full bg-ink px-6 text-[14px] font-medium text-white transition-colors outline-none hover:bg-ink-soft focus-visible:ring-2 focus-visible:ring-leaf-500 focus-visible:ring-offset-2"
        >
          <RotateCcw className="size-4" aria-hidden />
          Try again
        </Link>
      </div>
    </div>
  );
}
