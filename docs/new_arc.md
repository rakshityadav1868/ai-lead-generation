# New Arc: Always-On LinkedIn Intent Signals

This document describes the **locked** intent-signals architecture shipped on
the `intent-signals-discovery` branch. It replaces live per-request LinkedIn
vendor scrapes with a **Watcher + Signal Store** model.

## Goals

- Find high-intent B2B leads from LinkedIn activity without paying per-record
  vendors (Coresignal/Apify) for every fetch.
- Surface leads **fast after launch** (minutes, not a mid-wizard preview job).
- Protect LinkedIn accounts with hard, per-account safety ceilings.
- Keep the existing provider orchestrator / merge pipeline intact — only the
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
HTTP. The discovery `voyager` provider is a **Signal Store reader** — a
successful read never requires a live LinkedIn request.

## Account model

| Slot | Who | Where cookie lives | UI |
|------|-----|--------------------|----|
| 1 | End user | Onboarding LinkedIn step → `onboarding_states.linkedin_li_at` (or user session store) | Visible; exactly **one** account |
| 2–4 | Owner backups | `.env`: `LINKEDIN_BACKUP_LI_AT_1`, `_2`, `_3` | Invisible; never tied to a tenant |

All accounts are treated identically by the scheduler. Each has its **own**
pacing, daily budget, burst window, and health state. Work is assigned
round-robin across healthy accounts only.

Also accepted: `LINKEDIN_LI_AT` as a process-level primary cookie when no
per-user cookie is loaded (ops / single-tenant dev).

## Per-account safety (defaults, config-overridable)

These numbers are conservative ceilings from public ban postmortems — **not**
documented LinkedIn quotas. Override via env / struct config in production.

| Control | Default |
|---------|---------|
| Daily read ceiling | **90** Voyager calls / account / rolling 24h (range 80–100) |
| Inter-call gap | **8–15 seconds**, log-normal-ish sampling (not uniform) |
| Concurrency | **1** in-flight call per account |
| Burst cap | **≤10** calls in any **10-minute** window |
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

Display / feed order (highest first):

1. **Priority 1 — `competitor_engagement`**  
   From the **competitor company link you provide**: load their **posts**, then
   people who **comment / show interest** on those posts.  
   **Not** employees of the competitor. Warm leads are promoted to **Contacts**
   with an explicit signal label.
2. **Priority 2 — `hiring`, `job_change`, `pain_post`**  
   ICP-matched hiring/job-change plus authors of public pain-keyword posts.
3. **Priority 3 — `funding` / news**  
   From the existing free `news` provider (not LinkedIn Voyager).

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
| **linkedin** | User connects **exactly one** LinkedIn account (session cookie / li_at). Backups stay env-only. Advances to launch — **no preview discovery**. |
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
