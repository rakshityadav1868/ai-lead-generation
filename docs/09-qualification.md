# Qualification

**Last updated: 2026-07-17**

## Live product

### Company-fit gate (Clay discovery)

Clay leads must pass a **company-fit AND person-signal** gate before warm-lead ingest (`internal/clay.QualifyLead`). Person title + job-change window alone is not enough.

| Layer | Checks |
|-------|--------|
| **Company fit** | `industry_match` ∧ `size_match` ∧ `region_match` ∧ `not_excluded` |
| **Person fit** | `title_match` ∧ `signal_recency_match` (≤150d for `job_change`) |
| **Final** | Both true → `QUALIFIED`; else `SKIPPED: …` with reasons |

Criteria come from the campaign ICP (via `clay.Export` / `CriteriaFromExport`): industries, employee band / sizes, regions, exclusions, competitors, target titles, job-change window.

- When company enrichment is present (industry, headcount, HQ country), mismatches are **hard fails** (e.g. UK shipping container co with matching VP Sales title is dropped).
- When size/HQ are missing (common on free Clay people search), those dimensions soft-pass (search filters assumed); industry still falls back to name/title `CompanyICPFit`.
- Applied in `mapClayPersonRecord`, `fetchClayLeads`, launch ingest, and `POST /v1/clay/run`.

Seed validation: `TestCompanyFitGate_Seed10` (5 pass / 5 fail).

### Contacts fire score

Warm people are ranked with **heuristic fire / confidence scores** at ingest (`store.ScoreWarmLead` / confidence on `people`), driven by signal kind, title seniority, and proof.

Contacts list shows fire score (1–3) from confidence.

## Historical

`internal/qualify` and `docs` historically described an independent Qualification Engine over researched companies (P1/P2/P3, disqualify rules). That CLI path may still exist; it is **not** the primary SaaS Contacts qualification UX.

## Related

- [07-discovery.md](07-discovery.md)  
- [01-product.md](01-product.md)  
