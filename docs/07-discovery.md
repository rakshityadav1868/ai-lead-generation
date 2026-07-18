# Discovery (Clay-only)

**Last updated: 2026-07-18**

## Scope

Discovery finds **people** who match the campaign ICP and have a buying-relevant signal — but **company quality is decided first**.

**Company-first (product default):**

1. Search **companies** by ICP (size, geo, software/tech industries) — rows include **description**  
2. **Company-fit gate** (industry + description software-buyer check + size + exclusions)  
3. Search **people only at surviving companies** (ICP titles + job-change window)  
4. Contacts UI still lists **people**; rejected companies never spend people-search credits  

Legacy people-first: set `CLAY_COMPANY_FIRST=0` (fallback also if companies API returns 0).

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

Company-first caps:
- Company pull ≈ **people target** (want 35 leads → search ~35 companies, hard cap **50**) — not 2×
- Stream: fit each co → one top-title person → **stop when `limit` people filled**
- `CLAY_COMPANY_MAX` (default 50), `CLAY_PEOPLE_PER_COMPANY` (default **1**)
- Title priority: ICP titles in order (e.g. CMO first; if missing, next title)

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
