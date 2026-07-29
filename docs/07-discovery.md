# Discovery (Clay-only)

**Last updated: 2026-07-18**

## Scope

Discovery finds **people** who match the campaign ICP and have a buying-relevant signal — but **company quality is decided first**.

**Company-first / account-first (product default):**

1. ICP includes **need_triggers** plus **observable_proxies** (Clay-searchable stand-ins)  
2. Clay **FIND COMPANIES** by proxies + industry + size + region (multi-search for volume)  
3. Company **description/About from Clay only** (FIND COMPANIES enrichment fields) — no website scrape, no Chrome, no DuckDuckGo, no LinkedIn reads  
4. **Company-fit gate** (industry + size + region + exclusions + proxy/need match on Clay About)  
5. Classify + category-strict competitor flag (same `product_category` only — flag not hide)  
6. Clay **FIND PEOPLE** only at qualified accounts (decision-maker titles + job-change ≤150d)  
7. Fail-closed person gate (Clay About + need_trigger + title + recency) — empty Clay About = unverified (flag, not auto-pass)  

Volume target: **40–50 kept leads/run** from a wider *qualified account* pull, not a looser gate.  
Legacy people-first: `CLAY_COMPANY_FIRST=0`. Soft people-first fallback is **off** (`CLAY_PEOPLE_FIRST_FALLBACK=1` only if companies API unavailable).  
**LinkedIn is outbound-only** (invites/messages) — never used to read/scrape company data.

It does **not**:

- Use the user’s LinkedIn login  
- Crawl LinkedIn Voyager for search (not product default)  
- Wipe existing Contacts on re-run  
- Require Clay UI “tables” for basic search (uses Public API)

## Input

From Postgres campaign + ICP (via `clay.Export`):

- Job titles / seniority  
- Industries, regions, company size / employee band  
- Job-change window (product default **≤150 days** for `job_change`)  
- Max leads per run (env `CLAY_MAX_LEADS`, free plan search caps apply)

## Signal kinds

| Kind | Meaning | Notes |
|------|---------|--------|
| `job_change` | Recent role start | Date window ≤150d (configurable) |
| `hiring` | Company hiring ICP roles | Prefer real job/post **proof URL**; ICP people at company |
| `icp_match` | Matches your ICP | Title/ICP fit without requiring job-change window |

**Competitor engagement** is not part of the default product mix.

## Mix and rotation

Each run targets roughly **≥35 unique** people (headroom to ~50 depending on plan).

Company-first caps (final product rules):
- **Exactly ONE person per company** (highest ICP `decision_maker_roles` title, else next)
- Keep target: **40–50** leads/run (never softens the gate to hit the number)
- **Micro-batches of 20–30 companies** (not one giant 300–400 pull):
  1. FIND COMPANIES (~25)
  2. Qualify + FIND PEOPLE (1/co)
  3. Gate + ingest → Contacts UI updates
  4. Next batch of 20–30 (until keep target or company ceiling)
- Total company ceiling still 1000 (`CLAY_COMPANY_MAX`); batch size via `CLAY_COMPANY_BATCH` (20–30)
- Log every run: `companies_pulled`, `companies_qualified`, `competitors_flagged`, `people_pulled`, `about_success_pct`, `kept_after_gate`
- About sources: clay / cache / none (Clay-only; none = unverified fail-closed)

## Implementation map

| Package / file | Role |
|----------------|------|
| `internal/clay/export.go` | ICP → export request |
| `internal/clay/company_first.go` | **Companies → company-fit → people at co** |
| `internal/clay/public_api.go` | Clay search + lead mapping |
| `internal/clay/hiring.go` | Hiring-specific search |
| `internal/clay/client.go` | Env client (API key / file / webhook) |
| `internal/store/clay_ingest.go` | Ingest → warm people |
| `cmd/server/launch_job.go` | Launch-time Clay pull |
| `cmd/server/outbound_discovery_job.go` | Mixed 14h batches |
| `cmd/server/scheduler.go` | When to run next batch |

## Photos

Clay people search **does not** return profile images on the free search fields.

Product default: set `photo_url` to  
`https://unavatar.io/linkedin/{public-id}`  
when mapping / ingesting. UI falls back to monogram if unavatar rate-limits.

Optional later: `CLAY_PHOTO_ROUTINE_ID` credit enrichment (not required).

## Credits / limits

- Clay free/trial: low results-per-search and monthly caps — see Clay billing.  
- Env: `CLAY_MAX_PER_SEARCH` (default 50), `CLAY_MAX_LEADS`.  
- `CLAY_COMPANY_FIRST` (default on), `CLAY_COMPANY_MAX`, `CLAY_PEOPLE_PER_COMPANY`.  
- Company-first **saves people credits**: bad cos are dropped before people search.  
- No inventing fake people when API fails.

## Ops checklist

1. `CLAY_API_KEY` or `CLAY_PUBLIC_API_KEY` valid (`GET /public/v0/me`)  
2. ICP has usable titles + geography  
3. After launch, Contacts non-empty within job runtime  
4. Re-run does not delete old people  

## Related

- [batch-leads-50.md](batch-leads-50.md)  
- [new_arc.md](new_arc.md)  
- [13-outbound-automation.md](13-outbound-automation.md)  
