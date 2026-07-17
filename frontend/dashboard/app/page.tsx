import type { Metadata } from "next";
import Image from "next/image";
import { redirect } from "next/navigation";
import { getSessionUser } from "@/lib/auth/user";
import { isSupabaseConfigured } from "@/lib/supabase/config";
import { LoginPanel } from "@/components/auth/LoginPanel";

export const metadata: Metadata = {
  title: "Sign in - Scout",
  description: "Sign in to your Scout workspace.",
};

// Session state lives in cookies - never prerender this page.
export const dynamic = "force-dynamic";

export default async function LoginPage() {
  const user = await getSessionUser();
  if (user) redirect("/dashboard");

  return (
    <div className="flex min-h-dvh bg-white">
      {/* Left - sign-in panel */}
      <LoginPanel configured={isSupabaseConfigured()} />

      {/* Right - same meadow hero (compressed for deploy; original was 36MB + gitignored) */}
      <aside className="hidden p-3 lg:block lg:w-[52%] xl:w-[55%]">
        <div className="relative h-full w-full overflow-hidden rounded-2xl bg-paper">
          <Image
            src="/login-hero.jpg"
            alt="Rolling meadow of wildflowers under a blue summer sky"
            fill
            priority
            sizes="55vw"
            className="object-cover"
          />
        </div>
      </aside>
    </div>
  );
}
