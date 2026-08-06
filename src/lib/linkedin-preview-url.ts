/**
 * LinkedIn URL helpers for onboarding preview leads.
 *
 * Models invent vanity /in/ slugs. We only keep a profile URL when it is a real
 * linkedin.com/in|pub path AND the slug plausibly matches the person's name.
 * Otherwise we fall back to people-search (or an async web resolve step fills
 * in a verified profile URL server-side).
 *
 * Pure module (no server-only) so unit tests and server code share it.
 */

export type PreviewLeadIdentity = {
  name?: string;
  title?: string;
  company?: string;
};

/** Name parts long enough to appear in a LinkedIn vanity slug. */
export function nameTokensForLinkedInSlug(name: string): string[] {
  return String(name || "")
    .toLowerCase()
    .normalize("NFD")
    .replace(/\p{M}/gu, "")
    .split(/[^a-z0-9]+/)
    .filter((token) => token.length >= 3);
}

/**
 * Normalize to https://www.linkedin.com/in/{slug} or /pub/... when possible.
 * Returns "" when the value is not a LinkedIn profile URL.
 */
export function normalizeLinkedInProfileUrl(value?: string): string {
  if (!value?.trim()) return "";
  try {
    let raw = value.trim();
    // DuckDuckGo and Google wrap destinations in redirect params.
    const uddg = raw.match(/[?&]uddg=([^&]+)/i);
    if (uddg?.[1]) {
      try {
        raw = decodeURIComponent(uddg[1]);
      } catch {
        /* keep raw */
      }
    }
    const url = new URL(/^https?:\/\//i.test(raw) ? raw : `https://${raw}`);
    const hostname = url.hostname.toLowerCase();
    if (hostname !== "linkedin.com" && !hostname.endsWith(".linkedin.com")) return "";

    const parts = url.pathname.split("/").filter(Boolean);
    const profileIndex = parts.findIndex(
      (part) => part.toLowerCase() === "in" || part.toLowerCase() === "pub",
    );
    if (profileIndex < 0) return "";
    const profileType = parts[profileIndex].toLowerCase();
    const identifier =
      profileType === "pub"
        ? parts.slice(profileIndex + 1).join("/")
        : parts[profileIndex + 1] || "";
    if (!identifier || identifier.length < 2) return "";
    // Drop junk paths models invent ("/in/company/foo", "/in/pub/...")
    if (/^(company|school|jobs|feed|search|sales|talent|posts|recent-activity)/i.test(identifier)) {
      return "";
    }
    // Strip trailing locale or query junk from slug
    const slug = identifier
      .split("?")[0]
      .replace(/\/$/, "")
      .toLowerCase();
    if (!slug || slug.length < 2) return "";
    return `https://www.linkedin.com/${profileType}/${slug}`;
  } catch {
    return "";
  }
}

export function isLinkedInProfileUrl(value?: string): boolean {
  return Boolean(normalizeLinkedInProfileUrl(value));
}

/**
 * True when the profile slug shares at least one name token with the person.
 * Rejects obvious namesakes-mismatches and pure-hallucinated slugs like
 * "john-doe-12345" for "Carlos Serje".
 */
export function profileUrlMatchesPersonName(url: string, name: string): boolean {
  const normalized = normalizeLinkedInProfileUrl(url);
  if (!normalized) return false;
  const tokens = nameTokensForLinkedInSlug(name);
  if (!tokens.length) return true;
  try {
    const path = new URL(normalized).pathname.toLowerCase();
    const slug = path.replace(/^\/(in|pub)\//, "").replace(/[^a-z0-9]+/g, "");
    return tokens.some((token) => slug.includes(token));
  } catch {
    return false;
  }
}

/**
 * LinkedIn people search when we cannot verify a profile URL.
 * Uses a simple keywords query LinkedIn's web UI reliably honors when logged in.
 */
export function linkedInPeopleSearchUrl(lead: PreviewLeadIdentity): string {
  const name = String(lead.name || "").trim();
  const company = String(lead.company || "").trim();
  const title = String(lead.title || "").trim();
  // Space-separated tokens (no fancy quotes) — LinkedIn's people search box
  // treats this the same as typing the query manually.
  const keywords = [name, title, company].filter(Boolean).join(" ").trim() || "linkedin";
  return `https://www.linkedin.com/search/results/people/?keywords=${encodeURIComponent(keywords)}`;
}

/**
 * Prefer a verified profile URL; otherwise people search.
 * Model-supplied URLs are only kept when format + name slug checks pass.
 */
export function linkedInProfileOrSearchUrl(
  value: string,
  lead: PreviewLeadIdentity,
): string {
  const profile = normalizeLinkedInProfileUrl(value);
  if (profile && profileUrlMatchesPersonName(profile, lead.name || "")) {
    return profile;
  }
  return linkedInPeopleSearchUrl(lead);
}

/** Pull every plausible profile URL out of free text / HTML / model JSON. */
export function extractAllLinkedInProfileUrls(text: string): string[] {
  if (!text) return [];
  const found: string[] = [];
  const seen = new Set<string>();

  // Direct URLs and URL-encoded ones (DuckDuckGo uddg=)
  const patterns = [
    /https?:\/\/(?:[a-z]+\.)?linkedin\.com\/(?:in|pub)\/[a-zA-Z0-9_%.-]+(?:\/[a-zA-Z0-9_%.-]+)*/gi,
    /linkedin\.com\/in\/[a-zA-Z0-9_-]{2,}/gi,
  ];

  for (const pattern of patterns) {
    const matches = text.match(pattern) || [];
    for (const match of matches) {
      const candidate = match.startsWith("http") ? match : `https://www.${match}`;
      const normalized = normalizeLinkedInProfileUrl(
        // Decode once if percent-encoded
        candidate.includes("%") ? safeDecode(candidate) : candidate,
      );
      if (normalized && !seen.has(normalized)) {
        seen.add(normalized);
        found.push(normalized);
      }
    }
  }

  // uddg=https%3A%2F%2Fwww.linkedin.com%2Fin%2F...
  const uddgMatches = text.matchAll(/uddg=([^&"'\s]+)/gi);
  for (const m of uddgMatches) {
    const normalized = normalizeLinkedInProfileUrl(safeDecode(m[1] || ""));
    if (normalized && !seen.has(normalized)) {
      seen.add(normalized);
      found.push(normalized);
    }
  }

  return found;
}

/** Pull the first plausible profile URL out of free text / model JSON. */
export function extractLinkedInProfileUrl(text: string): string {
  return extractAllLinkedInProfileUrls(text)[0] || "";
}

/** Best profile URL in text that matches this person's name. */
export function extractMatchingLinkedInProfileUrl(text: string, name: string): string {
  for (const url of extractAllLinkedInProfileUrls(text)) {
    if (profileUrlMatchesPersonName(url, name)) return url;
  }
  return "";
}

function safeDecode(value: string) {
  try {
    return decodeURIComponent(value);
  } catch {
    return value;
  }
}

/** Search queries that surface a public LinkedIn profile on the open web. */
export function linkedInLookupQueries(lead: PreviewLeadIdentity): string[] {
  const name = String(lead.name || "").trim();
  const company = String(lead.company || "").trim();
  const title = String(lead.title || "").trim();
  if (!name) return [];
  const queries = [
    company ? `"${name}" "${company}" site:linkedin.com/in` : "",
    company ? `"${name}" ${company} linkedin` : "",
    title ? `"${name}" "${title}" site:linkedin.com/in` : "",
    `"${name}" site:linkedin.com/in`,
  ].filter(Boolean);
  return Array.from(new Set(queries));
}
