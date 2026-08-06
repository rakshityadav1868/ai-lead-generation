import "server-only";

import {
  extractMatchingLinkedInProfileUrl,
  linkedInLookupQueries,
  linkedInPeopleSearchUrl,
  normalizeLinkedInProfileUrl,
  profileUrlMatchesPersonName,
  type PreviewLeadIdentity,
} from "@/lib/linkedin-preview-url";

export type ResolvableLead = PreviewLeadIdentity & {
  linkedInUrl?: string;
};

/**
 * Find a real public linkedin.com/in URL for a person by searching the open web
 * (DuckDuckGo HTML). Does not invent vanity slugs — only returns URLs that
 * appeared in search HTML and match the person's name tokens.
 */
export async function resolveLinkedInProfileViaDuckDuckGo(
  lead: PreviewLeadIdentity,
  timeoutMs = 8_000,
): Promise<string> {
  const name = String(lead.name || "").trim();
  if (!name) return "";

  const queries = linkedInLookupQueries(lead);
  for (const query of queries) {
    const html = await fetchDuckDuckGoHtml(query, timeoutMs);
    if (!html) continue;
    const match = extractMatchingLinkedInProfileUrl(html, name);
    if (match) return match;
  }
  return "";
}

async function fetchDuckDuckGoHtml(query: string, timeoutMs: number): Promise<string> {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    // html.duckduckgo.com returns a simple result list without a JS bundle.
    const url = `https://html.duckduckgo.com/html/?q=${encodeURIComponent(query)}`;
    const response = await fetch(url, {
      method: "GET",
      signal: controller.signal,
      headers: {
        "user-agent":
          "Mozilla/5.0 (compatible; ScoutLeadPreview/1.0; +https://scout.app)",
        accept: "text/html,application/xhtml+xml",
      },
      redirect: "follow",
    });
    if (!response.ok) return "";
    const text = await response.text();
    // Cap size so a weird response cannot blow memory.
    return text.slice(0, 400_000);
  } catch {
    return "";
  } finally {
    clearTimeout(timer);
  }
}

/**
 * Resolve profile URLs for a list of preview leads in parallel.
 * Keeps any already-valid name-matching profile URL; upgrades search links
 * when DuckDuckGo finds a real /in/ page; otherwise keeps people-search.
 */
export async function resolvePreviewLeadLinkedInUrls<T extends ResolvableLead>(
  leads: T[],
  options: { remainingMs?: number; concurrency?: number } = {},
): Promise<T[]> {
  if (!leads.length) return leads;
  const remainingMs = options.remainingMs ?? 60_000;
  if (remainingMs < 4_000) {
    // Not enough time — still ensure every lead has a non-empty useful href.
    return leads.map((lead) => ensureLinkedInHref(lead));
  }

  const perLeadTimeout = Math.min(
    10_000,
    Math.max(3_000, Math.floor(remainingMs / Math.max(leads.length, 1))),
  );

  const resolved = await Promise.all(
    leads.map(async (lead) => {
      if (profileUrlMatchesPersonName(lead.linkedInUrl || "", lead.name || "")) {
        return {
          ...lead,
          linkedInUrl: normalizeLinkedInProfileUrl(lead.linkedInUrl) || lead.linkedInUrl,
        };
      }

      const found = await resolveLinkedInProfileViaDuckDuckGo(lead, perLeadTimeout);
      if (found) {
        return { ...lead, linkedInUrl: found };
      }
      return ensureLinkedInHref(lead);
    }),
  );

  return resolved;
}

function ensureLinkedInHref<T extends ResolvableLead>(lead: T): T {
  if (profileUrlMatchesPersonName(lead.linkedInUrl || "", lead.name || "")) {
    return {
      ...lead,
      linkedInUrl: normalizeLinkedInProfileUrl(lead.linkedInUrl) || lead.linkedInUrl,
    };
  }
  return { ...lead, linkedInUrl: linkedInPeopleSearchUrl(lead) };
}
