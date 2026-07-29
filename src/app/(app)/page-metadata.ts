import type { Metadata } from "next";

/**
 * Metadata helpers for the authenticated app.
 *
 * The dashboard is behind auth and never indexed, so it needs far less than the
 * public site: a tab title, a description, and a robots directive.
 */

/**
 * Public origin of this deployment, used for the agent-API examples the API
 * screen shows. NEXT_PUBLIC_ so it is inlined for the client components that
 * render those snippets.
 */
export const siteUrl = (
  process.env.NEXT_PUBLIC_SITE_URL || "http://localhost:3000"
).replace(/\/$/, "");

export const noIndexRobots: Metadata["robots"] = {
  index: false,
  follow: false,
  googleBot: {
    index: false,
    follow: false,
  },
};

export const indexRobots: Metadata["robots"] = {
  index: true,
  follow: true,
  googleBot: {
    index: true,
    follow: true,
    "max-video-preview": -1,
    "max-image-preview": "large",
    "max-snippet": -1,
  },
};

type PageMetadataOptions = {
  title: string;
  description: string;
  path?: string;
  canonicalPath?: string;
  noIndex?: boolean;
  keywords?: string[];
};

export function createPageMetadata({
  title,
  description,
  path = "/",
  canonicalPath = path,
  noIndex = false,
  keywords = [],
}: PageMetadataOptions): Metadata {
  return {
    title,
    description,
    ...(keywords.length ? { keywords } : {}),
    alternates: {
      canonical: canonicalPath,
    },
    openGraph: {
      title,
      description,
      url: path,
      siteName: "Scout",
      type: "website",
    },
    twitter: {
      card: "summary_large_image",
      title,
      description,
    },
    robots: noIndex ? noIndexRobots : indexRobots,
  };
}
