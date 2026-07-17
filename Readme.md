# Scout — AI outbound for B2B

> Working product name in the dashboard: **Scout**.

Scout understands your business, builds an ICP, finds warm people from **Clay** (job change, hiring, ICP match), and helps you run **LinkedIn** outreach (invites + first messages). Discovery does **not** use the user’s LinkedIn account.

---

## What it does today

| Stage | What happens |
|--------|----------------|
| **Onboarding** | Website → business profile → goals → ICP → launch agent |
| **Discovery** | Clay Public API people search, ~**35+** new leads per batch, every **~14h** |
| **Signals** | `job_change` (≤150d), `hiring` (ICP titles + proof URL), `icp_match` (Matches your ICP) — rotating mix |
| **Contacts** | Append-only; never wipe existing people on re-save / re-run |
| **Photos** | Free **unavatar.io** from LinkedIn slug (UI monogram if rate-limited) |
| **LinkedIn** | Connect in Agent Settings (Unipile preferred). Used only for **invites / messages**, not discovery |
| **Safety** | Auto-invite **off** by default; dry-run **on**; ~10 invites / ~10 messages per rolling 24h |

**Manual outreach is supported and recommended for new LinkedIn accounts** (warmup first; enable auto-outreach later).

---

## Stack

| Layer | Tech |
|--------|------|
| API | Go `cmd/server` (jobs, Clay discovery, outbound scheduler) |
| Dashboard | Next.js (`frontend/dashboard`) |
| Auth | Supabase |
| DB | PostgreSQL (`DATABASE_URL`) — migrations on server start |
| People data | Clay Public API (`CLAY_API_KEY` / `CLAY_PUBLIC_API_KEY`) |
| LLM | OpenRouter / Gemini / DeepSeek (`LLM_PROVIDER`, keys in `.env`) |
| Deploy | Docker + Railway — see `docs/railway-deploy.md` |

---

## Local run

```bash
# API (repo root)
cp .env.example .env   # fill DATABASE_URL, Clay, LLM keys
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
| [docs/07-discovery.md](docs/07-discovery.md) | **Clay-only** discovery |
| [docs/13-outbound-automation.md](docs/13-outbound-automation.md) | Invites, caps, scheduler |
| [docs/railway-deploy.md](docs/railway-deploy.md) | Railway backend → frontend |
| [docs/new_arc.md](docs/new_arc.md) | Current arc (Clay + LI outbound) |
| [docs/batch-leads-50.md](docs/batch-leads-50.md) | Batch sizing / rotation |

Historical CLI engines (Business / Market / Research / Voyager watcher company crawl) still exist under `cmd/*` and `internal/*` but are **not** the live SaaS discovery path.

---

## Safety / product rules

1. **No LinkedIn for discovery** — Clay only.
2. **Do not wipe contacts** on ICP save or discovery re-run.
3. **Auto-outreach off** until the LinkedIn account is warmed.
4. Never commit `.env`, cookies, or `li_at`.

---

## License / status

Private product codebase. Docs last aligned to product: **2026-07-17**.
