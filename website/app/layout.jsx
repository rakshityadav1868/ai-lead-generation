import "./globals.css";

export const metadata = {
  title: "Meridian — Weeks of prospecting, distilled into a shortlist",
  description:
    "Paste your website. Meridian learns what you sell, finds companies showing real buying signals, researches each one with evidence, and drafts outreach that waits for your approval.",
  metadataBase: new URL("https://meridian.example"),
  openGraph: {
    title: "Meridian — your next customers, already found",
    description:
      "Paste your website. Meridian finds companies ready to buy, researches them with evidence, and prepares outreach for your approval.",
    type: "website",
  },
};

export const viewport = {
  themeColor: "#FBFAF8",
  width: "device-width",
  initialScale: 1,
};

export default function RootLayout({ children }) {
  return (
    <html lang="en">
      <head>
        <link rel="preconnect" href="https://fonts.googleapis.com" />
        <link rel="preconnect" href="https://fonts.gstatic.com" crossOrigin="anonymous" />
        <link
          href="https://fonts.googleapis.com/css2?family=Inter:wght@400;500;600;700&family=Fraunces:ital,opsz,wght@1,9..144,400;1,9..144,500&display=swap"
          rel="stylesheet"
        />
      </head>
      <body>
        <div className="ambient" aria-hidden="true">
          <div className="grid-fade" />
          <div className="blob blob-1" />
          <div className="blob blob-2" />
          <div className="blob blob-3" />
        </div>
        {children}
      </body>
    </html>
  );
}
