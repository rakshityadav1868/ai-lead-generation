import { createPageMetadata } from "../site-metadata";

export const metadata = createPageMetadata({
  title: "SSO Callback - Scout",
  description: "Complete secure sign-in to Scout.",
  path: "/sso-callback",
  noIndex: true,
});

export default function SsoCallbackLayout({
  children,
}: {
  children: React.ReactNode;
}) {
  return children;
}
