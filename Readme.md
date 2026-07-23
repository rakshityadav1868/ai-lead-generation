# Scout — AI outbound for B2B

> Working product name in the dashboard: **Scout**.

Scout understands your business, builds an ICP, finds warm people via **Unipile** (LinkedIn people search, profile enrichment, and live post-engagement signals), and helps you run **LinkedIn** outreach (invites + first messages). Discovery never touches raw LinkedIn cookies or a browser — Unipile owns the entire LinkedIn network layer; Scout only plans, filters, ranks, and scores.

---

## What it does today

| Stage | What happens |
|--------|----------------|
| **Onboarding** | Website → business profile → goals → ICP → launch agent |
| **Discovery** | Unipile-based people/post search → rank → enrichment funnel → LLM score (65 gate), capped per run (see below) |
| **Signals** | `profile_search`, `keyword_search`, `post_comment`, `post_reaction` — from Unipile search + post engagers |
| **Contacts** | Append-only; never wipe existing people on re-save / re-run |
| **Photos** | Free **unavatar.io** from LinkedIn slug (UI monogram if rate-limited) |
| **LinkedIn** | One connected account via Unipile, used for **both** discovery reads and invites / messages |
| **Safety** | Auto-invite **off** by default; dry-run **on**; ~10 invites / ~10 messages per rolling 24h |

**Manual outreach is supported and recommended for new LinkedIn accounts** (warmup first; enable auto-outreach later).

---

## Discovery pipeline (Unipile)

Discovery mirrors the Omentir model: Unipile does all LinkedIn communication; Scout orchestrates, filters, and scores. Per run:

1. **Plan** — LLM produces a people-search plan from the product + prospect definition (8–15 titles, 8–14 keywords, 6–12 post keywords), with a deterministic fallback (`internal/discovery/unipileengine/parity`).
2. **Source queue** — four source kinds (title / keyword / competitor URL / founder URL) with a persisted rotation cursor so the same query doesn't lead every run.
3. **Collect** — Unipile people search (location-scoped in-request), post search → engagers, and competitor/founder post comments + reactions; deep-paged and deduped against the agent's existing group.
4. **Rank** — title-fit match (function/domain tokens; seniority-only never cross-matches; leadership always allowed) + a priority score (signal weight + title bonus + multi-signal bonus).
5. **Funnel** (order protects the account) — location pre-check → enrichment cap → enrich (one live profile view) → drop anonymized "LinkedIn Member" → post-enrich location → LLM score (0–100 bands) → **65 gate** → save.

All hard limits live in one place (`internal/discovery/unipileengine/config.go`): 15-min run window; 6/12 title & 6/16 keyword searches; 25 profiles/title, 40/keyword; 4 posts/keyword; 5 posts/source URL; 25 comments + 25 reactions/post; 250-result / 5-page deep-paging; **75 enrichments/run (account-safety cap)**; 75 daily qualified cap; **65 qualified threshold**.

The legacy discovery sources — Clay, the raw-`li_at` Voyager poller, Apollo, Coresignal, and the Apify LinkedIn scrapers (HarvestAPI, hiring-jobs, post-engagement) — are no longer part of the discovery path. Discovery's LinkedIn sourcing is Unipile only. (The API-based `emailfinder` waterfall is kept for email enrichment — it is not a LinkedIn scraper.)

---

## Stack

| Layer | Tech |
|--------|------|
| API | Go `cmd/server` (jobs, Unipile discovery, outbound scheduler) |
| Dashboard | Next.js (`frontend/dashboard`) |
| Auth | Supabase |
| DB | PostgreSQL (`DATABASE_URL`) — migrations on server start |
| People data | **Unipile** LinkedIn API (`UNIPILE_DSN`, `UNIPILE_API_KEY`, optional `UNIPILE_ACCOUNT_ID`) |
| LLM | OpenRouter / Gemini / DeepSeek (`LLM_PROVIDER`, keys in `.env`) |
| Deploy | Docker + Railway — see `docs/railway-deploy.md` |

---

## Local run

```bash
# API (repo root)
cp .env.example .env   # fill DATABASE_URL, UNIPILE_DSN + UNIPILE_API_KEY, LLM keys
go run ./cmd/server -addr :8090

# Dashboard
cd frontend/dashboard
cp .env.local.example .env.local   # Supabase + GO_API_URL=http://localhost:8090
npm install && npm run dev         # :3001
```

Health: `GET http://localhost:8090/v1/health` → `{"status":"ok"}`.

---

## Docs map

| Doc | Topic |
|-----|--------|
| [docs/01-product.md](docs/01-product.md) | Product definition (current) |
| [docs/02-workflow.md](docs/02-workflow.md) | User + system workflow |
| [docs/03-architecture.md](docs/03-architecture.md) | System architecture |
| [docs/04-database.md](docs/04-database.md) | Postgres model (still valid + outbound tables) |
| [docs/05-api.md](docs/05-api.md) | HTTP API surface |
| [docs/07-discovery.md](docs/07-discovery.md) | Discovery (historical — Clay-era; current path is Unipile, see above) |
| [docs/13-outbound-automation.md](docs/13-outbound-automation.md) | Invites, caps, scheduler |
| [docs/railway-deploy.md](docs/railway-deploy.md) | Railway backend → frontend |
| [docs/new_arc.md](docs/new_arc.md) | Current arc (Unipile discovery + LI outbound) |
| [docs/batch-leads-50.md](docs/batch-leads-50.md) | Batch sizing / rotation |

Historical CLI engines (Business / Market / Research / Voyager watcher company crawl) and the Clay/Apollo/Coresignal provider packages still exist under `cmd/*` and `internal/*` but are **not** part of the live discovery path — discovery routes through Unipile only.

---

## Safety / product rules

1. **Discovery via Unipile only** — no raw LinkedIn cookies, browser, or scraping in the discovery path.
2. **Do not wipe contacts** on ICP save or discovery re-run.
3. **Auto-outreach off** until the LinkedIn account is warmed.
4. Never commit `.env`, cookies, or `li_at`.

---

## License / status

Private product codebase. Docs last aligned to product: **2026-07-23** (Unipile discovery migration).
