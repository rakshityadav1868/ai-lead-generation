import type { Metadata } from "next";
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

      {/* Right panel: CSS art (no large PNG in git — was gitignored / 36MB) */}
      <aside className="hidden p-3 lg:block lg:w-[52%] xl:w-[55%]" aria-hidden>
        <div
          className="relative h-full w-full overflow-hidden rounded-2xl"
          style={{
            background:
              "linear-gradient(165deg, #87CEEB 0%, #B8E0F0 28%, #E8F5E9 55%, #A8D5A2 72%, #6B9B5A 88%, #4A7C3F 100%)",
          }}
        >
          <div
            className="absolute inset-0 opacity-40"
            style={{
              backgroundImage:
                "radial-gradient(ellipse 80% 40% at 50% 100%, #2d5a27 0%, transparent 55%), radial-gradient(circle at 20% 70%, #c45c88 0%, transparent 8%), radial-gradient(circle at 35% 75%, #e8a0b8 0%, transparent 6%), radial-gradient(circle at 55% 72%, #f0c14a 0%, transparent 5%), radial-gradient(circle at 70% 78%, #c45c88 0%, transparent 7%), radial-gradient(circle at 85% 70%, #e8a0b8 0%, transparent 6%)",
            }}
          />
          <div className="absolute bottom-8 left-8 right-8">
            <p className="text-[13px] font-medium tracking-wide text-white/90 drop-shadow">
              Scout
            </p>
            <p className="mt-1 max-w-sm text-[22px] font-semibold leading-snug text-white drop-shadow-md">
              Warm leads. Safe outreach. Your AI SDR.
            </p>
          </div>
        </div>
      </aside>
    </div>
  );
}
