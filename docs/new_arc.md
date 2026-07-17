# New Arc: Always-On LinkedIn Intent Signals

This document describes the **locked** intent-signals architecture shipped on
the `intent-signals-discovery` branch. It replaces live per-request LinkedIn
vendor scrapes with a **Watcher + Signal Store** model.

## Goals

- Find high-intent B2B leads from LinkedIn activity without paying per-record
  vendors (Coresignal/Apify) for every fetch.
- Surface leads **fast after launch** (minutes, not a mid-wizard preview job).
- Protect LinkedIn accounts with hard, per-account safety ceilings.
- Keep the existing provider orchestrator / merge pipeline intact - only the
  LinkedIn-signal source changes.

## Architecture overview

```
Onboarding (no discovery step)
  business → goals → icp → plan → linkedin → launch
                                              │
                                              ▼
                                    watcher_jobs (Postgres)
                                              │
                         ┌────────────────────┴────────────────────┐
                         ▼                                         ▼
              Voyager Watcher (cmd/voyagerwatcher)          Agent page feed
              4-account pool, paced HTTP                    reads linkedin_signals
                         │                                  ordered by priority
                         ▼
              linkedin_signals (Signal Store)
              icp_match set at write-time
                         │
                         ▼
              voyager.Provider.Fetch()  ← DB read only
              (FindLinkedInSignals / SearchPeople / FindHiringSignals)
                         │
                         ▼
              orchestrator merge → people / companies
```

**Key split:** the Watcher is the only process that may call LinkedIn Voyager
HTTP. The discovery `voyager` provider is a **Signal Store reader** - a
successful read never requires a live LinkedIn request.

## Account model (user-cookie isolation)

| Slot | Who | Where cookie lives | UI |
|------|-----|--------------------|----|
| 1..N | End user (per tenant) | Onboarding LinkedIn → `onboarding_states.linkedin_li_at` | Visible; **one session per user** |
| Optional | Owner backups | `.env` `LINKEDIN_BACKUP_LI_AT_1..3` | **Opt-in only** (`VOYAGER_USE_ENV_COOKIES=1`); not multi-tenant capacity |

**Isolation rule:** a `watcher_job` for campaign C runs **only** on C's owner
`li_at`. User A never scrapes on user B's cookie. Same user with multiple
campaigns shares one Account object (shared daily HTTP budget).

Scale = more connected users × slow safe rate - never raise per-account rate
to hit batch targets faster.

Also accepted: `LINKEDIN_LI_AT` as process-level primary when no onboarding
cookies exist (ops / single-tenant dev).

## Per-account safety (defaults, config-overridable)

These numbers are conservative ceilings from public ban postmortems - **not**
documented LinkedIn quotas. **Every Voyager HTTP GET** (not each job) consumes
budget and respects inter-call gap (`HTTPClient.GetJSON` + bootstrap).

| Control | Default |
|---------|---------|
| Daily HTTP GET ceiling | **80** / account / rolling 24h |
| Inter-GET gap | **45-90 seconds**, log-uniform sampling |
| Concurrency | **1** in-flight call per account |
| Burst cap | **≤8** GETs in any **10-minute** window |
| Sticky session | Bootstrap `JSESSIONID`/CSRF once per day; reuse |
| Hard-stop | On **429**, redirect to `/checkpoint` / `/login` / `/uas/login`, or CAPTCHA: zero remaining daily budget, pull account from rotation until next day |

On hard-stop the Watcher does **not** retry that account “after a short
backoff.” Treat 429 as evidence the ceiling was too high.

Headers on every Voyager call (when HTTP is enabled):

- `x-restli-protocol-version: 2.0.0`
- `csrf-token` = JSESSIONID without surrounding quotes
- realistic `User-Agent` / `Referer`

## Signal Store

### `linkedin_signals`

Written the instant a finding is accepted. Columns (conceptually):

| Column | Purpose |
|--------|---------|
| `id` | UUID |
| `campaign_id` | Tenant/campaign scope |
| `signal_kind` | See kinds below |
| `person_linkedin_url`, `person_name`, `person_title` | Person identity |
| `company_domain`, `company_name` | Firmographics when known |
| `source_url`, `text_snippet` | Evidence |
| `icp_match` | Set **at write-time** by rule-based filter |
| `observed_at`, `created_at` | Freshness |

Only rows with `icp_match = true` are returned by the reader and shown in the
Agent feed.

### `watcher_jobs`

Work items registered at **launch** (and when ICP/competitors/keywords change):

| Column | Purpose |
|--------|---------|
| `campaign_id` | Owner campaign |
| `job_kind` | `competitor_posts` \| `pain_keywords` \| `hiring` \| `job_change` |
| `target_url` / `target_keyword` | What to poll |
| `status` | `pending` \| `active` \| `paused` \| `done` |
| `last_polled_at` | Scheduler cursor |
| `payload` | Optional JSON (titles, sizes, etc. for ICP match) |

## Signal kinds and priority

Display / claim order (highest first):

1. **Priority 1 - `job_change` (strategic window, default ≤150 days)**  
   ICP buyers who **recently joined** / current role start within
   `VOYAGER_JOB_CHANGE_MAX_DAYS` (default 150). Watcher **claims these jobs first**.
   Proof: profile experience date and/or “excited to join” posts.
2. **Priority 2 - `hiring`**  
   Real **hiring posts** by ICP buyers (openable post proof).
3. **Priority 3 - `competitor_engagement`**  
   Commenters on competitor company posts (not competitor staff).
4. **Priority 4 - `pain_post`**  
   Authors of public problem posts matching ICP.
5. **Priority 5 - `funding`**  
   Funding language posts.

Mapped into provider `SignalKind` values (`post`, `hiring`, `job_change`,
`funding`, …) when the reader materializes `provider.Person` / `provider.Company`.

## Filtering model

| Stage | Behavior |
|-------|----------|
| **Write-time (blocking for storage quality)** | Cheap rule match: title/seniority keywords, optional industry/size tokens already on the finding. Sets `icp_match`. No LLM, no external API. |
| **First display** | Show all `icp_match = true` rows immediately. |
| **Async quality badge (optional)** | After display, existing `internal/discovery/qualification` may attach Verified / Low confidence. **Never** blocks first paint. |
| **Email enrichment** | `emailfinder` may run later; **never** gates display. |

## Onboarding flow

**New steps** (`frontend/dashboard/lib/onboarding/state.ts`):

```
business → goals → icp → plan → linkedin → launch → done
```

| Step | Behavior |
|------|----------|
| **business** | Website only (no competitor field here). |
| **goals** | Unchanged. |
| **icp** | Collects competitor LinkedIn company page URLs → `campaigns.competitor_urls` / plan `CompetitorURLs`. Pain keywords as today. |
| **plan** | Unchanged planner; advances to LinkedIn (not discovery). |
| **linkedin** | User connects **exactly one** LinkedIn account (session cookie / li_at). Backups stay env-only. Advances to launch - **no preview discovery**. |
| **launch** | Registers `watcher_jobs` from ICP competitors + keywords; marks campaign active; kicks Watcher first pass (or leaves jobs pending for the always-on process); redirects to Agent / dashboard. |

**Removed:** mid-wizard `discovery` step (preview + full lead run for eyeballing).

## Agent page

- Live feed of stored signals ordered by priority (poll every few seconds, or
  Supabase realtime if already wired).
- Empty/“Scanning…” state immediately after launch until the first
  `icp_match` rows appear.
- Async quality badge may update in place without re-fetching LinkedIn.

## Package map

| Path | Role |
|------|------|
| `docs/new_arc.md` | This document |
| `internal/store/migrations/009_linkedin_signals.sql` | Tables |
| `internal/store/signals.go` | Postgres repository |
| `internal/discovery/signalstore/` | Types, in-memory store, priority, ICP rules |
| `internal/discovery/provider/voyager/` | Account pool + safety + **store reader** provider |
| `internal/discovery/watcher/` | Claim jobs → poll (injectable HTTP) → write signals |
| `cmd/voyagerwatcher/` | Long-running binary entrypoint |
| `internal/discovery/providerbridge/assemble.go` | Registers voyager reader when a signal store is available |
| `frontend/dashboard/.../onboarding/*` | Steps without discovery; competitor on ICP; launch registers jobs |

## Build / ops notes

1. Apply migrations (`go run ./cmd/migrate` with `DATABASE_URL`).
2. Set backup cookies in env (`LINKEDIN_BACKUP_LI_AT_1..3`); user cookie via onboarding (`onboarding_states.linkedin_li_at`). `cmd/voyagerwatcher` loads **both** into the account pool.
3. Run `voyagerwatcher` as a 24/7 process. With cookies and without `VOYAGER_DRY_RUN`, it uses the **Voyager HTTP poller** (hard-stop on 429/checkpoint). With `-dry` / `VOYAGER_DRY_RUN=1` / no cookies, DryPoller.
4. `cmd/server` calls `providerbridge.SetSignalRepository(store.SignalStoreAdapter{S: st})` on boot so discovery `voyager.Fetch` reads Postgres signals (not live LinkedIn).

## Out of scope (this arc)

- Live E2E tests against real LinkedIn (requires real `li_at`; tune endpoints in prod).
- Guaranteeing accounts never get banned.
- Deleting all Apify/Coresignal code (may remain registered when keys present).
- Making email enrichment or LLM qualification gate first display.

## Endpoint stability

Voyager paths/field names are best-effort reverse engineering. Isolate them in
client modules so drift is a local edit. Tests must not depend on live LinkedIn
success responses.
