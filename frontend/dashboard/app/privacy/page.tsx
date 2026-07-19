import type { Metadata } from "next";
import Link from "next/link";

export const metadata: Metadata = {
  title: "Privacy - Scout",
  description: "How Scout handles your data.",
};

export default function PrivacyPage() {
  return (
    <LegalShell title="Privacy">
      <p>
        Scout helps you run outbound discovery and outreach. We collect the
        account details you provide (email, workspace info), connected LinkedIn
        or agent credentials you authorize, and product usage needed to operate
        the service.
      </p>
      <p>
        Lead and company data you import or that agents discover is stored so
        you can review, qualify, and message prospects. We do not sell your
        data. We use subprocessors (hosting, database, auth, model providers)
        only to run Scout.
      </p>
      <p>
        You can request deletion of your workspace data by contacting us.
        Session cookies are used for sign-in. This page is a product summary,
        not legal advice — replace with counsel-reviewed policy before public
        launch if required.
      </p>
      <p className="text-mist">Last updated: July 2026</p>
    </LegalShell>
  );
}

function LegalShell({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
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
          {title}
        </h1>
        <div className="mt-8 space-y-4 text-[15px] leading-relaxed text-ink/85">
          {children}
        </div>
      </div>
    </div>
  );
}
