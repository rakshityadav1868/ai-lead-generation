import type { Metadata } from "next";
import { Inter, Instrument_Serif, Instrument_Sans } from "next/font/google";
import { Sidebar } from "@/components/Sidebar";
import { getSidebarPulse } from "@/lib/api/dashboard";
import { getConversations } from "@/lib/api/inbox";
import "./globals.css";

const inter = Inter({
  subsets: ["latin"],
  variable: "--font-inter",
});

const instrument = Instrument_Serif({
  subsets: ["latin"],
  weight: "400",
  style: ["normal", "italic"],
  variable: "--font-instrument",
});

const instrumentSans = Instrument_Sans({
  subsets: ["latin"],
  style: ["normal", "italic"],
  variable: "--font-instrument-sans",
});

export const metadata: Metadata = {
  title: "Scout — Dashboard",
  description:
    "Supervise your autonomous AI sales agents: discovery, qualification, and outreach in one calm workspace.",
};

export default async function RootLayout({
  children,
}: Readonly<{ children: React.ReactNode }>) {
  const pulse = await getSidebarPulse();
  const conversations = await getConversations();
  const unreadCount = conversations.filter((c) => c.unread).length;

  return (
    <html
      lang="en"
      className={`${inter.variable} ${instrument.variable} ${instrumentSans.variable}`}
      suppressHydrationWarning
    >
      <body suppressHydrationWarning>
        <Sidebar pulse={pulse} unreadCount={unreadCount} />
        <main className="min-h-screen px-4 pt-20 pb-16 sm:px-6 lg:ml-60 lg:px-10 lg:pt-10">
          <div className="mx-auto w-full max-w-6xl">{children}</div>
        </main>
      </body>
    </html>
  );
}
