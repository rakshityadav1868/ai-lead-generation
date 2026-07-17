import { redirect } from "next/navigation";
import { Sparkles } from "lucide-react";
import { getSessionUser } from "@/lib/auth/user";
import { UpdatePasswordForm } from "@/components/auth/UpdatePasswordForm";

export const metadata = { title: "Set a new password - Scout" };

// Session state lives in cookies - never prerender this page.
export const dynamic = "force-dynamic";

export default async function UpdatePasswordPage() {
  // The reset-email link lands on /auth/callback which creates a session
  // before redirecting here. No session means the link expired.
  const user = await getSessionUser();
  if (!user) redirect("/auth/error");

  return (
    <div className="flex min-h-dvh items-center justify-center bg-cream px-6">
      <div className="w-full max-w-sm rounded-2xl border border-ink/8 bg-white p-8 shadow-soft">
        <span className="flex size-10 items-center justify-center rounded-xl bg-leaf-700 text-white">
          <Sparkles className="size-4.5" strokeWidth={2.2} aria-hidden />
        </span>
        <h1 className="mt-6 font-display text-[22px] font-semibold tracking-tight text-ink">
          Set a new password
        </h1>
        <p className="mt-1.5 text-[14px] text-ink-soft">
          for <span className="font-medium text-ink">{user.email}</span>
        </p>
        <UpdatePasswordForm />
      </div>
    </div>
  );
}
