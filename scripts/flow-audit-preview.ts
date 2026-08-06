/**
 * Flow-audit harness: analyze a website once, cache the ICP, then run the
 * onboarding lead preview against it.
 *
 * Every model response is written to .goal-task/flow-audit/cache/ so gate and
 * prompt tuning can replay real output instead of re-spending OpenRouter
 * credit. Pass --fresh to force a new call.
 *
 *   bun scripts/flow-audit-preview.ts gtm.usekairo.in            # cached ICP
 *   bun scripts/flow-audit-preview.ts gtm.usekairo.in --fresh    # re-analyze
 *   bun scripts/flow-audit-preview.ts gtm.usekairo.in --icp-only # skip preview
 */
import { mkdirSync, existsSync, readFileSync, writeFileSync } from "node:fs";
import { analyzeWebsiteOrSearch, findPreviewLeads } from "../src/lib/server/llm";

const args = process.argv.slice(2);
const website = args.find((a) => !a.startsWith("--")) || "gtm.usekairo.in";
const fresh = args.includes("--fresh");
const icpOnly = args.includes("--icp-only");
const mode = args.includes("--search") ? ("search" as const) : ("fast" as const);

const cacheDir = new URL("../.goal-task/flow-audit/cache/", import.meta.url).pathname;
mkdirSync(cacheDir, { recursive: true });
const slug = website.replace(/[^a-z0-9]+/gi, "-").toLowerCase();
const icpPath = `${cacheDir}icp-${slug}.json`;

async function loadIcp() {
  if (!fresh && existsSync(icpPath)) {
    console.log(`[cache] reusing ICP ${icpPath}`);
    return JSON.parse(readFileSync(icpPath, "utf8"));
  }
  console.log(`[spend] analyzing ${website} …`);
  const at = Date.now();
  const analysis = await analyzeWebsiteOrSearch(website);
  console.log(`[spend] analysis done in ${Date.now() - at}ms`);
  writeFileSync(icpPath, JSON.stringify(analysis, null, 2));
  return analysis;
}

const icp = await loadIcp();

console.log("\n===== ICP =====");
console.log("productOverview:", String(icp.productOverview || "").slice(0, 400));
for (const key of [
  "useCases",
  "targetBuyers",
  "buyerTitles",
  "industries",
  "companySizes",
  "keywords",
  "competitors",
  "exclusions",
  "endMarkets",
  "needTriggers",
  "preferredLocations",
]) {
  const value = (icp as Record<string, unknown>)[key];
  console.log(`${key}:`, JSON.stringify(value));
}

if (icpOnly) process.exit(0);

console.log(`\n===== PREVIEW (${mode}) =====`);
const at = Date.now();
try {
  const result = await findPreviewLeads(
    {
      websiteUrl: website,
      productOverview: icp.productOverview || "",
      useCases: icp.useCases || [],
      targetBuyers: icp.targetBuyers || [],
      buyerTitles: icp.buyerTitles || [],
      industries: icp.industries || [],
      companySizes: icp.companySizes || [],
      painPoints: icp.painPoints || [],
      keywords: icp.keywords || [],
      competitors: icp.competitors || [],
      exclusions: icp.exclusions || [],
      needTriggers: icp.needTriggers || [],
      endMarkets: icp.endMarkets || [],
    },
    // Generous budgets: this harness diagnoses gate behaviour, and a model
    // timeout wastes the call without telling us anything about the gates.
    { mode, budgetMs: mode === "fast" ? 240_000 : 300_000 },
  );
  console.log(`source=${result.source} leads=${result.leads.length} ms=${Date.now() - at}`);
  writeFileSync(
    `${cacheDir}preview-${slug}-${mode}.json`,
    JSON.stringify(result, null, 2),
  );
  for (const lead of result.leads) {
    console.log(
      `\n- ${lead.name} — ${lead.title} @ ${lead.company || "(independent)"} [${lead.location}] fit=${lead.fitScore}`,
    );
    console.log(`  why: ${lead.reason}`);
    console.log(`  li:  ${lead.linkedInUrl}`);
  }
} catch (error) {
  console.error(`PREVIEW FAILED after ${Date.now() - at}ms:`, (error as Error).message);
  process.exit(1);
}
