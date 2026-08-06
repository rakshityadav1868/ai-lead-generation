import { describe, expect, test } from "bun:test";
import {
  extractAllLinkedInProfileUrls,
  extractLinkedInProfileUrl,
  extractMatchingLinkedInProfileUrl,
  linkedInLookupQueries,
  linkedInPeopleSearchUrl,
  linkedInProfileOrSearchUrl,
  normalizeLinkedInProfileUrl,
  profileUrlMatchesPersonName,
} from "../src/lib/linkedin-preview-url";

describe("normalizeLinkedInProfileUrl", () => {
  test("normalizes /in/ vanity URLs", () => {
    expect(normalizeLinkedInProfileUrl("https://www.linkedin.com/in/Carlos-Serje/")).toBe(
      "https://www.linkedin.com/in/carlos-serje",
    );
    expect(normalizeLinkedInProfileUrl("linkedin.com/in/nandkishor-patil")).toBe(
      "https://www.linkedin.com/in/nandkishor-patil",
    );
  });

  test("unwraps DuckDuckGo uddg redirect targets", () => {
    const wrapped =
      "https://duckduckgo.com/l/?uddg=https%3A%2F%2Fwww.linkedin.com%2Fin%2Femily-wang-airtable";
    expect(normalizeLinkedInProfileUrl(wrapped)).toBe(
      "https://www.linkedin.com/in/emily-wang-airtable",
    );
  });

  test("rejects search and company URLs", () => {
    expect(
      normalizeLinkedInProfileUrl(
        "https://www.linkedin.com/search/results/people/?keywords=Carlos",
      ),
    ).toBe("");
    expect(normalizeLinkedInProfileUrl("https://www.linkedin.com/company/velostics")).toBe("");
  });
});

describe("profileUrlMatchesPersonName", () => {
  test("accepts slug that contains name tokens", () => {
    expect(
      profileUrlMatchesPersonName(
        "https://www.linkedin.com/in/carlos-serje-12345",
        "Carlos Serje",
      ),
    ).toBe(true);
    expect(
      profileUrlMatchesPersonName(
        "https://www.linkedin.com/in/emily-wang-sales",
        "Emily Wang",
      ),
    ).toBe(true);
  });

  test("rejects slug that does not match the person", () => {
    expect(
      profileUrlMatchesPersonName("https://www.linkedin.com/in/john-doe-99", "Carlos Serje"),
    ).toBe(false);
  });
});

describe("linkedInProfileOrSearchUrl", () => {
  test("keeps a matching profile URL", () => {
    const url = linkedInProfileOrSearchUrl("https://www.linkedin.com/in/carlos-serje", {
      name: "Carlos Serje",
      title: "Senior BDR",
      company: "Velostics",
    });
    expect(url).toBe("https://www.linkedin.com/in/carlos-serje");
  });

  test("falls back to people search with name title company for hallucinated slugs", () => {
    const url = linkedInProfileOrSearchUrl("https://www.linkedin.com/in/totally-wrong-slug", {
      name: "Carlos Serje",
      title: "Senior BDR & Account Manager",
      company: "Velostics",
    });
    expect(url).toContain("search/results/people");
    const keywords = decodeURIComponent(url.split("keywords=")[1]?.split("&")[0] || "");
    expect(keywords).toContain("Carlos Serje");
    expect(keywords).toContain("Velostics");
    expect(keywords).toContain("Senior BDR");
  });
});

describe("extractMatchingLinkedInProfileUrl", () => {
  test("picks the URL whose slug matches the name", () => {
    const html = `
      <a href="https://www.linkedin.com/in/john-doe-99">x</a>
      <a href="https://duckduckgo.com/l/?uddg=https%3A%2F%2Fwww.linkedin.com%2Fin%2Fcarlos-serje-bdr">y</a>
    `;
    expect(extractMatchingLinkedInProfileUrl(html, "Carlos Serje")).toBe(
      "https://www.linkedin.com/in/carlos-serje-bdr",
    );
  });

  test("extractAll finds encoded and bare paths", () => {
    const urls = extractAllLinkedInProfileUrls(
      'see linkedin.com/in/colin-chapman-gtm and https://www.linkedin.com/in/Other-Person/',
    );
    expect(urls).toContain("https://www.linkedin.com/in/colin-chapman-gtm");
    expect(urls).toContain("https://www.linkedin.com/in/other-person");
  });
});

describe("linkedInLookupQueries", () => {
  test("builds site:linkedin.com/in queries", () => {
    const q = linkedInLookupQueries({
      name: "Emily Wang",
      title: "VP of Sales",
      company: "Airtable",
    });
    expect(q.some((item) => item.includes("Emily Wang") && item.includes("Airtable"))).toBe(true);
    expect(q.some((item) => item.includes("site:linkedin.com/in"))).toBe(true);
  });
});

describe("extractLinkedInProfileUrl", () => {
  test("extracts first /in/ URL from text", () => {
    const text =
      "Found https://www.linkedin.com/in/colin-chapman-gtm and also https://linkedin.com/company/foo";
    expect(extractLinkedInProfileUrl(text)).toBe("https://www.linkedin.com/in/colin-chapman-gtm");
  });
});
