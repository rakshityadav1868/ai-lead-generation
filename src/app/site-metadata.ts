import type { Metadata } from "next";

/**
 * Canonical public origin. Every metadata surface reads it from here so the
 * site says one thing, and a deployment only has to set NEXT_PUBLIC_SITE_URL
 * (or APP_BASE_URL) once.
 */
export const siteUrl = (
  process.env.NEXT_PUBLIC_SITE_URL ||
  process.env.NEXT_PUBLIC_APP_URL ||
  process.env.APP_BASE_URL ||
  "http://localhost:3000"
).replace(/\/$/, "");

export const brandName = "Scout";

export const brandTagline = "Convert LinkedIn users into your customers";

export const defaultTitle = `${brandName} - ${brandTagline}`;

export const defaultDescription =
  "Scout converts LinkedIn users into your customers: it finds potential customers, personalizes LinkedIn outreach, and turns interested replies into booked demos.";

export const defaultKeywords = [
  "AI sales outreach",
  "LinkedIn outreach",
  "LinkedIn lead generation",
  "AI sales agents",
  "AI SDR",
  "autonomous sales agent",
  "B2B sales automation",
  "outbound sales software",
  "personalized outbound",
  "sales prospecting software",
];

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
  image?: {
    url: string;
    width: number;
    height: number;
    alt: string;
  };
};

function uniqueValues(values: string[]) {
  return Array.from(new Set(values.filter(Boolean)));
}

export function createPageMetadata({
  title,
  description,
  path = "/",
  canonicalPath = path,
  noIndex = false,
  keywords = [],
  image,
}: PageMetadataOptions): Metadata {
  const url = `${siteUrl}${path}`;
  const canonicalUrl = `${siteUrl}${canonicalPath}`;
  const images = image ? [image] : undefined;

  return {
    metadataBase: new URL(siteUrl),
    title,
    description,
    keywords: uniqueValues([...defaultKeywords, ...keywords]),
    authors: [{ name: brandName }],
    creator: brandName,
    publisher: brandName,
    alternates: {
      canonical: canonicalUrl,
      languages: {
        "en-US": canonicalUrl,
      },
    },
    openGraph: {
      title,
      description,
      url,
      siteName: brandName,
      type: "website",
      ...(images ? { images } : {}),
    },
    twitter: {
      card: "summary_large_image",
      title,
      description,
      ...(image ? { images: [image.url] } : {}),
    },
    robots: noIndex ? noIndexRobots : indexRobots,
  };
}

export const organizationJsonLd = {
  "@context": "https://schema.org",
  "@type": "Organization",
  "@id": `${siteUrl}/#organization`,
  name: brandName,
  slogan: brandTagline,
  description: defaultDescription,
  url: siteUrl,
  knowsAbout: [
    "AI sales outreach",
    "LinkedIn lead generation",
    "B2B outbound sales",
    "AI SDR software",
    "sales prospecting",
  ],
};

export const websiteJsonLd = {
  "@context": "https://schema.org",
  "@type": "WebSite",
  "@id": `${siteUrl}/#website`,
  name: brandName,
  url: siteUrl,
  description: defaultDescription,
  inLanguage: "en-US",
  publisher: {
    "@id": `${siteUrl}/#organization`,
  },
};

export const softwareApplicationJsonLd = {
  "@context": "https://schema.org",
  "@type": "SoftwareApplication",
  "@id": `${siteUrl}/#software`,
  name: brandName,
  applicationCategory: "BusinessApplication",
  operatingSystem: "Web",
  url: siteUrl,
  description: defaultDescription,
  inLanguage: "en-US",
  audience: {
    "@type": "Audience",
    audienceType: "B2B founders, SDRs, solo operators, and small sales teams",
  },
  featureList: [
    "AI-assisted LinkedIn outreach",
    "Buyer discovery",
    "Lead organization",
    "Campaign copy generation",
    "Reply tracking",
    "Unified sales inbox",
  ],
  creator: {
    "@id": `${siteUrl}/#organization`,
  },
};

export function createBreadcrumbJsonLd(
  items: Array<{ name: string; url: string }>
) {
  return {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: items.map((item, index) => ({
      "@type": "ListItem",
      position: index + 1,
      name: item.name,
      item: item.url,
    })),
  };
}

export function createFAQJsonLd(
  items: ReadonlyArray<{ question: string; answer: string }>
) {
  return {
    "@context": "https://schema.org",
    "@type": "FAQPage",
    mainEntity: items.map((item) => ({
      "@type": "Question",
      name: item.question,
      acceptedAnswer: {
        "@type": "Answer",
        text: item.answer,
      },
    })),
  };
}
