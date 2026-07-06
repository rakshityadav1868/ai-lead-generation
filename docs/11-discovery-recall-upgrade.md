# Discovery Engine — Recall & Throughput Upgrade

**Date:** 2026-07-06
**Scope:** Extends the existing Discovery Engine (no architecture redesign) to
raise recall toward 300–2,000 candidate companies before Research, enrich the
Planner ICP and query volume, and make company-detail extraction genuinely
concurrent. The pipeline is unchanged:

```
Business Graph → Market Graph → Planner → ICP → Query Expansion →
Search Coverage → LinkedIn Discovery → Merge → Adaptive → Qualification → Incremental
```

All existing capabilities are preserved: adaptive discovery, incremental
discovery, search-coverage budgeting, checkpointing/resume, discovery memory,
merge/dedup, planner memory, qualification, graph lineage, evidence and
provenance.

---

## 1. Recall unlock (the biggest lever)

The global page budget (`Config.MaximumPages`, `-max-pages`) is the primary
recall control: `SearchBudgetManager.AllocateBudget` returns 0 once
`pagesCrawled >= maxPages`, so **every query after the budget is exhausted is
skipped**. The legacy default was `5` — capping an entire discovery pass at
~50 URLs regardless of how many queries the planner produced.

New recall-first defaults (`internal/discovery/config.go`, mirrored as CLI
flag defaults):

| Setting | Old | New | Effect |
|---|---|---|---|
| `MaximumPages` (global page budget) | 5 | 600 | ~50 → many hundreds of candidate pages |
| `MaxCompanies` | 100 | 2000 | recall-first ceiling; Research filters |
| `MaxTotalCompanyQueries` / `MaxTotalPostQueries` | 50 | 60 | headroom for richer expansion |
| `MaximumQueries` (cumulative) | 100 | 250 | more adaptive iterations of work |
| `MaxAdaptiveIterations` | 3 | 4 | deeper adaptive coverage |
| `MinimumNewCompanies` | 10 | 15 | keep iterating while yield is high |
| `MaximumRuntime` | 10 min | 20 min | room for the larger budget |
| `MaximumPagesPerQuery` / `MinimumPagesPerQuery` | 10 / 1 | 12 / 2 | deeper per-query crawl |

Discovery is recall-first by design: the Research Engine performs rejection, so
Discovery optimizes for intelligent retrieval, never precision.

## 2. Browser parallelism & autoscaling (`internal/discovery/pool`)

A new pure, unit-tested package computes tab allocation across the four roles
(company/post search + company/post collection) from configured bounds and
pending work. It replaces the old hardcoded `WorkerCount/4` split.

Exposed config knobs (all with CLI flags):

| Config field | Flag | Default | Meaning |
|---|---|---|---|
| `MinBrowserTabs` | `-min-tabs` | 6 | floor on concurrent tabs when there is work |
| `MaxBrowserTabs` | `-max-tabs` | 24 | autoscaling ceiling (raise toward 64–100 for aggressive recall) |
| `MaxConcurrentRequests` | `-max-concurrent-requests` | 100 | hard cap on total tabs (rate-limit guard, always wins) |
| `SearchTabShare` | `-search-tab-share` | 0.4 | fraction of tabs for search; rest collect |
| `TabsPerQuery` | `-tabs-per-query` | 0.5 | autoscaling slope vs pending queries |
| `URLQueueSize` | — | 5000 | buffered capacity of the collection queues |

Policy: total tabs autoscale with pending work between Min/Max (never above the
hard ceiling); collection is favored over search (it is the throughput
bottleneck); company collection is favored over post collection; a role with no
work gets zero tabs (so small runs and tests stay light). The allocation is
deterministic and covered by `internal/discovery/pool/pool_test.go`.

Defaults are a deliberate, safe step up from the legacy ~10 tabs. Operators
who accept higher LinkedIn detection risk can push `-max-tabs` /
`-max-concurrent-requests` toward the 64–100 range.

## 3. True concurrent collection (correctness + throughput fix)

**Bug found and fixed.** In `executeSearchAndCollect`, the per-page callback
marked every discovered URL as globally seen; the post-search push then
re-checked the same URLs, saw only "duplicates", and pushed nothing to the
collector queue. The concurrent collectors were starved and collection
silently fell back to a **sequential** path (Stage 4&5) — the exact
single-threaded detail-extraction bottleneck the requirements call out.

The fix streams results from the page callback through a single
dedup-and-enqueue point (`streamCompany` / `streamPost`): each URL is recorded
for checkpointing, and globally-new URLs are pushed to the collector queue
immediately, so collectors drain concurrently while search continues. The
resume path now uses the same concurrent collector pool
(`collectURLsConcurrently`) instead of a sequential loop. A regression guard
(`TestEngine_Run` asserting `CompaniesCollected > 0` and candidate nodes in the
graph) locks this in.

## 4. Richer Planner ICP + query volume

- `ICPProfile` (new, in `internal/discovery/linkedin/types`) is a comprehensive
  structured ICP: segmentation, firmographics, geography, technographics
  (tech stack, cloud, CRM, marketing/support/analytics platforms, CMS, payment,
  integrations, dev tools, open-source), signals & triggers (hiring, expansion,
  funding, leadership, tech adoption, buying triggers, pain, behavioral, search
  intent), competitive (competitors, competitor customers, alternatives,
  migration patterns), compliance & maturity, buying committee & people, and
  GTM context. It is attached to `PlannerStrategy.ICPProfile` — **additive**;
  the existing `CustomerUnderstanding` and `DiscoveryDimensions` fields are
  unchanged, so every downstream consumer keeps working. `DiscoveryDimensions`
  also gains optional fields (sub-industries, hiring keywords, buying triggers,
  migration patterns, communities, use cases, regions, certifications).
- The planner prompt now instructs recall-first breadth: **25–40 company and
  25–40 post queries** across many orthogonal categories, plus filling the rich
  `icp_profile` — while preserving the rejection philosophy ("omit a dimension
  you cannot infer; unknown over hallucination"). Output token budget raised
  8k → 16k. The mock-keyed opening phrase is preserved so existing tests hold.

## 5. Query expansion enrichment

The expansion prompt now enumerates the full dimension space (synonyms,
industry/technology/platform/CRM/regional variants, competitor and product
names, role and company-size and funding-stage variations, hiring/pain/
trigger/migration variants, compliance, integrations, communities, open-source)
while keeping the existing semantic-dedup, diversity-concentration guard, and
confidence/priority ranking. Output budget raised 8k → 16k.

## Tests

- `internal/discovery/pool` — allocation bounds, hard-ceiling precedence,
  zero-work roles, collection bias, determinism, and the collection-only sizer.
- `internal/discovery` — `config_test.go` locks the recall-first defaults and
  the config→pool projection; `TestEngine_Run` now asserts concurrent
  collection actually produces pages (starvation regression guard). Existing
  adaptive/incremental engine tests continue to pass.
- `internal/discovery/planner` — rich ICP parsing, query-group flattening, and
  a prompt-breadth guard.

## Preserved / intentionally unchanged

The Browser interface remains one browser process with many isolated tabs
(each `NewTab` is an independent page context). Truly separate browser
*processes* were not introduced — the tab model already delivers concurrent
pages, and multiple LinkedIn browser processes from one account increase ban
risk without a throughput benefit at these tab counts. The autoscaling knobs
above are the supported way to scale concurrency.
