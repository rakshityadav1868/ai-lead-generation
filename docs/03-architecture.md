# Architecture

**Last updated: 2026-07-17**

## High-level

```
┌─────────────────────────────────────────────────────────┐
│  Next.js dashboard (frontend/dashboard)                 │
│  Auth: Supabase · Data: Postgres · Jobs: calls Go API   │
└───────────────────────────┬─────────────────────────────┘
                            │ HTTP
                            ▼
┌─────────────────────────────────────────────────────────┐
│  Go API  cmd/server                                     │
│  · Onboarding jobs (business, strategy, ICP, plan)      │
│  · Launch + mixed discovery (Clay)                      │
│  · Scheduler (14h discovery, invite windows, accepts)   │
│  · Outbound flags / meter / Unipile connect             │
└───────────┬─────────────────────────────┬───────────────┘
            │                             │
            ▼                             ▼
     PostgreSQL                    Clay Public API
     people, campaigns,            people search
     linkedin_invites,             (credits / plan limits)
     agents, jobs, …
            │
            ▼
     Unipile (optional)
     LinkedIn connect / invite / message
```

## Responsibilities

| Component | Owns | Does not own |
|-----------|------|----------------|
| **Dashboard** | UX, auth, server actions, listing contacts | Clay HTTP, browser automation |
| **Go server** | Jobs, Clay find+ingest, outbound schedule | User password storage (Supabase) |
| **Clay** | People directory search | Sending LinkedIn messages |
| **Unipile** | LinkedIn session for outbound | Finding leads |
| **unavatar** | Profile image URL resolution | Auth |

## Discovery path (live)

**Clay only.** Filters built from campaign ICP (`internal/clay` export + `public_api` search). Results ingested via `store.IngestClayLead(s)`.

Legacy: Voyager watcher, local agent, chromedp company crawl — still in repo for research/CLI; **not** the default SaaS discovery source.

## Outbound path (live)

1. Rank warm contacts → `linkedin_invites` (`queued`)  
2. Window claims within rolling 24h budget  
3. Send via Unipile/browser provider  
4. Accept check → first message path with caps  

Defaults: `linkedin_auto_invite_enabled=false`, `linkedin_dry_run=true`.

## Data principles

- **Postgres is source of truth** for campaigns, people, invites, jobs.  
- **Append-only contacts** for discovery (no wipe on re-ICP).  
- **Dedupe** primarily on personal LinkedIn `/in/` URL.  

## Deploy topology

Typical Railway:

1. `scout-api` — Docker `cmd/server`, public `/v1/*`  
2. `scout-dashboard` — Docker Next.js  
3. Postgres — Supabase or Railway Postgres (`DATABASE_URL`)  

See [railway-deploy.md](railway-deploy.md).

## Security notes

- Never put end-user `li_at` in git or client bundles.  
- Prefer Unipile Hosted Auth so platform holds vendor keys.  
- Clay API key server-side only.  
