import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Terms - Scout",
  description: "Terms of use for Scout.",
};

export default function TermsPage() {
  return (
    <div className="min-h-dvh bg-white text-ink">
      <div className="mx-auto max-w-2xl px-6 py-16">
        <Link
          href="/"
          className="text-[13px] text-mist outline-none hover:text-ink focus-visible:ring-2 focus-visible:ring-leaf-500"
        >
          ← Back to sign in
        </Link>
        <h1 className="mt-8 font-[family-name:var(--font-instrument)] text-4xl tracking-tight">
          Terms
        </h1>
        <div className="mt-8 space-y-4 text-[15px] leading-relaxed text-ink/85">
          <p>
            Scout is provided as software for B2B outbound research and
            messaging. By using the product you agree to use it lawfully, only
            for accounts and data you are authorized to access, and in line with
            LinkedIn and other third-party platform terms.
          </p>
          <p>
            You are responsible for outreach content, targeting choices, and
            compliance with applicable anti-spam and privacy laws. AI-generated
            drafts are suggestions — review before send.
          </p>
          <p>
            We may update these terms as the product evolves. Continued use
            after changes means you accept the updated terms. This page is a
            product summary, not a substitute for a formal agreement if your
            org requires one.
          </p>
          <p className="text-mist">Last updated: July 2026</p>
        </div>
      </div>
    </div>
  );
}
